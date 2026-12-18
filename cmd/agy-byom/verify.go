package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"time"

	"agy-byom/internal/antigravity"
	"agy-byom/internal/config"
)

// pickerStatus is the outcome of listing models through one agy environment.
type pickerStatus int

const (
	pickerOK      pickerStatus = iota // every enabled model is listed
	pickerPartial                     // some are listed, some are not found by name
	pickerEmpty                       // agy lists no BYOM model at all
	pickerIdle                        // no BYOM model is enabled, so nothing is expected
	pickerError                       // agy could not be run
)

func (s pickerStatus) String() string {
	switch s {
	case pickerOK:
		return "ok"
	case pickerPartial:
		return "partial"
	case pickerEmpty:
		return "empty"
	case pickerIdle:
		return "idle"
	default:
		return "error"
	}
}

func (s pickerStatus) MarshalText() ([]byte, error) { return []byte(s.String()), nil }

type agyModelRow struct {
	ID    string
	Label string
}

type pickerResult struct {
	Status   pickerStatus `json:"status"`
	Expected int          `json:"expected"`
	Seen     int          `json:"seen"`
	Missing  []string     `json:"missing,omitempty"`
	Error    string       `json:"error,omitempty"`
}

// pickerReport compares what `agy models` lists through the gateway
// environment (what `agy-byom agy` and the desktop hook provide) with what it
// lists in the caller's own shell (what a plain `agy` gets).
type pickerReport struct {
	Agy        string       `json:"agy,omitempty"`
	AgyVersion string       `json:"agyVersion,omitempty"`
	Skipped    bool         `json:"skipped,omitempty"`
	SkipReason string       `json:"skipReason,omitempty"`
	Gateway    pickerResult `json:"viaGatewayEnv"`
	AsTyped    pickerResult `json:"asTypedInThisShell"`
}

// Failed reports whether agy cannot show the user's BYOM models even with the
// full gateway environment, i.e. the problem is not just the caller's shell.
func (r pickerReport) Failed() bool {
	if r.Skipped {
		return false
	}
	return r.Gateway.Status == pickerEmpty || r.Gateway.Status == pickerError
}

// PlainAgyGap reports that agy works through the gateway but a plain `agy`
// typed in this shell would not see the BYOM models.
func (r pickerReport) PlainAgyGap() bool {
	if r.Skipped || r.Gateway.Status != pickerOK {
		return false
	}
	return r.AsTyped.Status == pickerEmpty || r.AsTyped.Status == pickerError
}

// Hint names the most likely next step, or "" when nothing needs attention.
func (r pickerReport) Hint() string {
	if r.Skipped {
		return ""
	}
	switch r.Gateway.Status {
	case pickerError:
		return "agy could not be run: " + r.Gateway.Error
	case pickerEmpty:
		return "agy lists no BYOM model even with the gateway environment. Run `agy-byom sync-antigravity`, make sure the gateway is running, and check `agy-byom doctor` for pending keys. If agy was updated recently, update agy-byom too (`agy-byom update`)."
	case pickerPartial:
		return "agy lists the gateway's models but not these enabled ones: " + strings.Join(r.Gateway.Missing, ", ") + ". They may carry a different label, or sync is pending (`agy-byom sync-antigravity`)."
	}
	if (r.AsTyped.Status == pickerEmpty || r.AsTyped.Status == pickerError) && r.Gateway.Status == pickerOK {
		return `agy works through the gateway, but plain ` + "`agy`" + ` in this shell does not receive the gateway environment. Start it with ` + "`agy-byom agy`" + `, or export CLOUD_CODE_URL, GOOGLE_GEMINI_BASE_URL, AICODE_ENDPOINT_URL and GOOGLE_API_KEY="agy-byom-local" (see docs/FAQ.md).`
	}
	return ""
}

// parseAgyModels reads `agy models` output: one tab-separated "id<TAB>label"
// per model. Lines without a tab (progress text) are ignored.
func parseAgyModels(out string) []agyModelRow {
	var rows []agyModelRow
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimRight(line, "\r")
		id, label, ok := strings.Cut(line, "\t")
		id = strings.TrimSpace(id)
		if !ok || id == "" {
			continue
		}
		rows = append(rows, agyModelRow{ID: id, Label: strings.TrimSpace(label)})
	}
	return rows
}

// pickerKey folds a model ID or alias into the form agy lists it in:
// lower case, with anything outside [a-z0-9.] collapsed into single dashes.
func pickerKey(s string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(strings.TrimPrefix(strings.TrimSpace(s), "models/")) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '.' {
			b.WriteRune(r)
			dash = false
			continue
		}
		if !dash && b.Len() > 0 {
			b.WriteByte('-')
			dash = true
		}
	}
	return strings.TrimSuffix(b.String(), "-")
}

// expectedPickerModels follows the same visibility and Fast rules as the catalog.
func expectedPickerModels(cfg config.Config) []string {
	var out []string
	seen := map[string]bool{}
	for _, m := range cfg.PickerModels() {
		name := m.Alias
		if name == "" {
			name = m.ID
		}
		key := pickerKey(name)
		if key != "" && !seen[key] {
			seen[key] = true
			out = append(out, key)
		}
	}
	return out
}

// Match one identity per row. A literal ID like sample-high wins before
// interpreting a trailing effort; -fast is part of the identity, not an effort.
func matchPickerRow(id string, expected map[string]bool) string {
	key := pickerKey(id)
	if _, ok := expected[key]; ok {
		return key
	}
	if i := strings.LastIndexByte(key, '-'); i > 0 && config.IsSubagentEffortSupported(key[i+1:]) {
		if _, ok := expected[key[:i]]; ok {
			return key[:i]
		}
	}
	return ""
}

// evaluatePicker decides how well agy's model list covers the enabled models.
func evaluatePicker(cfg config.Config, rows []agyModelRow) pickerResult {
	expected := expectedPickerModels(cfg)
	res := pickerResult{Expected: len(expected)}
	found := make(map[string]bool, len(expected))
	for _, key := range expected {
		found[key] = false
	}
	for _, r := range rows {
		id, ok := strings.CutPrefix(r.ID, "byom/")
		if !ok {
			continue
		}
		res.Seen++
		key := matchPickerRow(id, found)
		// Catalog collisions can introduce a provider/model path.
		if _, model, qualified := strings.Cut(id, "/"); key == "" && qualified {
			key = matchPickerRow(model, found)
		}
		if key != "" {
			found[key] = true
		}
	}
	for _, key := range expected {
		if !found[key] {
			res.Missing = append(res.Missing, key)
		}
	}
	switch {
	case len(expected) == 0:
		res.Status = pickerIdle
	case res.Seen == 0:
		res.Status = pickerEmpty
		res.Missing = nil // everything is missing; the status already says so
	case len(res.Missing) > 0:
		res.Status = pickerPartial
	default:
		res.Status = pickerOK
	}
	return res
}

// defaultPickerDeps supplies the real agy lookup and runner. Tests replace it
// so doctor and verify never execute the developer's own agy binary.
var defaultPickerDeps = func() pickerDeps { return pickerDeps{} }

type pickerDeps struct {
	lookPath func(string) (string, error)
	run      func(ctx context.Context, bin string, args []string, env []string) (string, error)
	environ  func() []string
}

func (d pickerDeps) withDefaults() pickerDeps {
	if d.lookPath == nil {
		d.lookPath = lookPathAgy
	}
	if d.environ == nil {
		d.environ = os.Environ
	}
	if d.run == nil {
		d.run = func(ctx context.Context, bin string, args []string, env []string) (string, error) {
			cmd := exec.CommandContext(ctx, bin, args...)
			cmd.Env = env
			var stderr bytes.Buffer
			cmd.Stderr = &stderr
			out, err := cmd.Output()
			if err != nil {
				msg := strings.TrimSpace(stderr.String())
				if msg == "" {
					msg = err.Error()
				}
				return string(out), fmt.Errorf("%s", firstLine(msg))
			}
			return string(out), nil
		}
	}
	return d
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return strings.TrimSpace(s[:i])
	}
	return strings.TrimSpace(s)
}

const pickerProbeTimeout = 25 * time.Second

// probeAgyPicker runs `agy models` twice, concurrently: with the gateway
// environment and with the caller's own environment. It reads state only and
// never starts an agent turn, so it costs no tokens.
func probeAgyPicker(ctx context.Context, cfg config.Config, base, bundlePath string, deps pickerDeps) pickerReport {
	deps = deps.withDefaults()
	bin, err := deps.lookPath("agy")
	if err != nil {
		return pickerReport{Skipped: true, SkipReason: "`agy` CLI not found in PATH or ~/.gemini/bin (App-only install)"}
	}
	rep := pickerReport{Agy: bin}
	ctx, cancel := context.WithTimeout(ctx, pickerProbeTimeout)
	defer cancel()

	if out, err := deps.run(ctx, bin, []string{"--version"}, deps.environ()); err == nil {
		rep.AgyVersion = firstLine(out)
	}

	list := func(env []string) pickerResult {
		out, err := deps.run(ctx, bin, []string{"models"}, env)
		if err != nil {
			return pickerResult{Status: pickerError, Expected: len(expectedPickerModels(cfg)), Error: err.Error()}
		}
		return evaluatePicker(cfg, parseAgyModels(out))
	}
	gatewayEnv := append(deps.environ(), agyChildEnv(base, bundlePath)...)
	var wg sync.WaitGroup
	wg.Add(2)
	go func() { defer wg.Done(); rep.Gateway = list(gatewayEnv) }()
	go func() { defer wg.Done(); rep.AsTyped = list(deps.environ()) }()
	wg.Wait()
	return rep
}

// existingCertBundle returns the local CA bundle path only if it already
// exists; verifying must not create files.
func existingCertBundle(vaultPath string) string {
	p := doctorTrustStoreBundlePath(vaultPath)
	if st, err := os.Stat(p); err == nil && !st.IsDir() {
		return p
	}
	return ""
}

func pickerResultLine(label string, r pickerResult) string {
	switch r.Status {
	case pickerOK:
		return fmt.Sprintf("  ✓ %s: %d BYOM entries listed, all %d enabled models found", label, r.Seen, r.Expected)
	case pickerPartial:
		return fmt.Sprintf("  ! %s: %d BYOM entries listed, %d of %d enabled models not found by name", label, r.Seen, len(r.Missing), r.Expected)
	case pickerEmpty:
		return fmt.Sprintf("  ✗ %s: no BYOM models listed (%d enabled)", label, r.Expected)
	case pickerIdle:
		return fmt.Sprintf("  - %s: no BYOM model is enabled, nothing to list", label)
	default:
		return fmt.Sprintf("  ✗ %s: agy failed: %s", label, r.Error)
	}
}

func printPickerReport(w io.Writer, r pickerReport) {
	if r.Skipped {
		fmt.Fprintf(w, "[Picker (agy CLI)] - skipped: %s\n", r.SkipReason)
		return
	}
	ver := r.AgyVersion
	if ver == "" {
		ver = r.Agy
	}
	fmt.Fprintf(w, "[Picker (agy CLI)] %s\n", ver)
	fmt.Fprintln(w, pickerResultLine("through the gateway environment", r.Gateway))
	fmt.Fprintln(w, pickerResultLine("as typed in this shell        ", r.AsTyped))
	if h := r.Hint(); h != "" {
		fmt.Fprintf(w, "  → %s\n", h)
	}
}

func cmdVerify(args []string) error {
	fs := flag.NewFlagSet("verify", flag.ExitOnError)
	cfgPath := fs.String("config", "", "Path to config.json vault")
	jsonOut := fs.Bool("json", false, "Emit machine-readable JSON")
	_ = fs.Parse(args)

	store, err := config.NewStore(*cfgPath)
	if err != nil {
		return err
	}
	cfg := store.Get()
	base := antigravity.EndpointBase(cfg)
	st := antigravity.GetSyncStatus(cfg)

	gatewayOnline := false
	client := &http.Client{Timeout: 3 * time.Second}
	if resp, err := client.Get(base + "/healthz"); err == nil {
		resp.Body.Close()
		gatewayOnline = resp.StatusCode == http.StatusOK
	}

	var rep pickerReport
	if gatewayOnline {
		rep = probeAgyPicker(context.Background(), cfg, base, existingCertBundle(store.Path()), defaultPickerDeps())
	} else {
		rep = pickerReport{Skipped: true, SkipReason: "gateway is offline"}
	}
	pending := len(st.PendingKeys) + len(st.Hub.PendingKeys)
	var app appReport
	if gatewayOnline {
		app = evaluateApp(appInputFn(base, len(expectedPickerModels(cfg))), time.Now())
	}
	ok := gatewayOnline && !rep.Failed() && !app.Failed && pending == 0

	if *jsonOut {
		out := map[string]any{
			"ok":            ok,
			"gatewayOnline": gatewayOnline,
			"endpoint":      base,
			"pendingKeys":   pending,
			"desktopHook":   st.DesktopHook.Installed,
			"userEnv":       st.DesktopHook.UserEnv,
			"picker":        rep,
			"app":           app,
			"hint":          rep.Hint(),
		}
		b, _ := json.MarshalIndent(out, "", "  ")
		fmt.Println(string(b))
	} else {
		fmt.Println("agy-byom verify — will my models show up?")
		fmt.Println("=========================================")
		if gatewayOnline {
			fmt.Printf("[Gateway]          ✓ Running at %s\n", base)
		} else {
			fmt.Printf("[Gateway]          ✗ Offline at %s (start with `agy-byom serve` or `agy-byom install`)\n", base)
		}
		if pending == 0 {
			fmt.Printf("[Settings]         ✓ in sync (%d App/CLI keys, %d Hub keys)\n", len(st.SyncedKeys), len(st.Hub.SyncedKeys))
		} else {
			fmt.Printf("[Settings]         ✗ %d model(s) pending: run `agy-byom sync-antigravity`\n", pending)
		}
		if st.DesktopHook.Installed {
			fmt.Printf("[Desktop hook]     ✓ %s\n", st.DesktopHook.EnvFile)
		} else {
			fmt.Println("[Desktop hook]     - not installed (App/IDE need `agy-byom install`)")
		}
		if runtime.GOOS == "windows" {
			if st.DesktopHook.UserEnv {
				fmt.Println("[User environment] ✓ CLOUD_CODE_URL points at the gateway, so Antigravity started from the Start menu uses it")
			} else {
				fmt.Println("[User environment] ✗ CLOUD_CODE_URL is not set to the gateway: Antigravity started from the Start menu skips it (run `agy-byom sync-antigravity`)")
			}
		}
		if gatewayOnline {
			printAppReport(os.Stdout, app, time.Now())
		}
		printPickerReport(os.Stdout, rep)
		fmt.Println("The App's picker itself cannot be read from outside; the lines above are the chain that fills it. If they all pass and it is still empty, quit Antigravity completely and reopen it.")
		appUnconfirmed := gatewayOnline && (app.Status == appUnknown || app.Status == appNoRequest)
		switch {
		case ok && appUnconfirmed:
			fmt.Println("\nNothing failed, but the Antigravity App could not be confirmed yet (see above).")
		case ok && rep.PlainAgyGap():
			fmt.Println("\nThe gateway side is healthy. Only plain `agy` in this shell is not wired to it (see the hint above).")
		case ok:
			fmt.Println("\nAll checks passed.")
		}
	}
	if !ok {
		if !*jsonOut {
			fmt.Println("\nTry `agy-byom fix` to repair what is safe to repair. If it still fails, `agy-byom report` prepares a redacted report you can send (nothing is sent automatically).")
		}
		return errSilent
	}
	return nil
}
