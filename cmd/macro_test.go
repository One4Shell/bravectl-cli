package cmd

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/bravectl/bravectl/internal/macro"
)

func writeMacroFile(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "macros.json")
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func resetMacrosFlag(t *testing.T) {
	t.Helper()
	f := rootCmd.PersistentFlags().Lookup("macros")
	_ = f.Value.Set("")
	f.Changed = false
	macrosFlag = ""
	t.Cleanup(func() {
		_ = f.Value.Set("")
		f.Changed = false
		macrosFlag = ""
	})
}

func TestMacroListShowValidate(t *testing.T) {
	resetMacrosFlag(t)
	path := writeMacroFile(t, `{
		"version": 1,
		"macros": {
			"zeta": {"steps": [{"args": ["status"]}]},
			"alpha": {
				"description": "A search",
				"steps": [{"args": ["open", "https://x/{{query}}"]}, {"args": ["text"]}]
			}
		}
	}`)

	var list struct {
		Macros []struct {
			Name        string   `json:"name"`
			Description string   `json:"description"`
			Params      []string `json:"params"`
		} `json:"macros"`
	}
	if err := json.Unmarshal([]byte(runCmd(t, "macro", "list", "--macros", path)), &list); err != nil {
		t.Fatal(err)
	}
	if len(list.Macros) != 2 || list.Macros[0].Name != "alpha" || list.Macros[1].Name != "zeta" {
		t.Fatalf("unexpected list: %+v", list)
	}
	if !reflect.DeepEqual(list.Macros[0].Params, []string{"query"}) || list.Macros[0].Description != "A search" {
		t.Fatalf("unexpected alpha entry: %+v", list.Macros[0])
	}

	var show struct {
		Name   string       `json:"name"`
		Params []string     `json:"params"`
		Steps  []macro.Step `json:"steps"`
		Path   string       `json:"path"`
	}
	if err := json.Unmarshal([]byte(runCmd(t, "macro", "show", "alpha", "--macros", path)), &show); err != nil {
		t.Fatal(err)
	}
	if show.Name != "alpha" || show.Path != path || !reflect.DeepEqual(show.Params, []string{"query"}) || len(show.Steps) != 2 {
		t.Fatalf("unexpected show: %+v", show)
	}

	var val struct {
		OK     bool   `json:"ok"`
		Path   string `json:"path"`
		Macros int    `json:"macros"`
	}
	if err := json.Unmarshal([]byte(runCmd(t, "macro", "validate", "--macros", path)), &val); err != nil {
		t.Fatal(err)
	}
	if !val.OK || val.Path != path || val.Macros != 2 {
		t.Fatalf("unexpected validate: %+v", val)
	}
}

func TestMacroRunResolvesAndAggregates(t *testing.T) {
	resetMacrosFlag(t)
	path := writeMacroFile(t, `{
		"version": 1,
		"macros": {
			"search": {
				"steps": [
					{"args": ["open", "https://example.com/?q={{query}}"]},
					{"args": ["text"]}
				]
			}
		}
	}`)

	oldRun := runMacro
	t.Cleanup(func() { runMacro = oldRun })
	var gotName string
	var gotSteps [][]string
	runMacro = func(name string, m macro.Macro, steps [][]string) macro.Result {
		gotName = name
		gotSteps = steps
		return macro.Result{
			Macro:  name,
			OK:     true,
			Steps:  []macro.StepResult{{Index: 1, Command: "open", OK: true, Output: json.RawMessage(`{"id":"A"}`)}},
			Result: json.RawMessage(`{"id":"A"}`),
		}
	}

	out := runCmd(t, "macro", "run", "search", "-p", "query=a b&c", "--macros", path)
	var res macro.Result
	if err := json.Unmarshal([]byte(out), &res); err != nil {
		t.Fatal(err)
	}
	if gotName != "search" || !res.OK || res.Macro != "search" || string(res.Result) != `{"id":"A"}` {
		t.Fatalf("unexpected run: %s name=%q", out, gotName)
	}
	want := [][]string{{"open", "https://example.com/?q=a b&c"}, {"text"}}
	if !reflect.DeepEqual(gotSteps, want) {
		t.Fatalf("resolved steps = %#v, want %#v", gotSteps, want)
	}
}

func TestMacroCLIHelper(t *testing.T) {
	if os.Getenv("BRAVECTL_TEST_MACRO_HELPER") != "1" {
		return
	}
	idx := -1
	for i, arg := range os.Args {
		if arg == "--" {
			idx = i
			break
		}
	}
	if idx < 0 {
		os.Exit(3)
	}
	rootCmd.SetArgs(os.Args[idx+1:])
	if err := rootCmd.Execute(); err != nil {
		_, _ = os.Stderr.WriteString(err.Error() + "\n")
		os.Exit(2)
	}
	os.Exit(0)
}

func runMacroCLI(t *testing.T, args ...string) (stdout, stderr string, exitCode int) {
	t.Helper()
	cmdArgs := append([]string{"-test.run=^TestMacroCLIHelper$", "--"}, args...)
	cmd := exec.Command(os.Args[0], cmdArgs...)
	cmd.Env = append(os.Environ(), "BRAVECTL_TEST_MACRO_HELPER=1")
	var outBuf, errBuf strings.Builder
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf
	err := cmd.Run()
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			exitCode = ee.ExitCode()
		} else {
			t.Fatalf("run helper: %v", err)
		}
	}
	return outBuf.String(), errBuf.String(), exitCode
}

func TestMacroRunFailureExitCodesStructured(t *testing.T) {
	path := writeMacroFile(t, `{
		"version": 1,
		"macros": {
			"search": {"steps": [{"args": ["open", "https://x/{{query}}"]}]}
		}
	}`)

	stdout, stderr, code := runMacroCLI(t, "macro", "run", "search", "--macros", path)
	if code != 2 || stdout != "" {
		t.Fatalf("missing param: code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	var payload struct {
		OK    bool `json:"ok"`
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal([]byte(stderr), &payload); err != nil || payload.Error.Code != "usage" {
		t.Fatalf("missing param stderr=%q err=%v", stderr, err)
	}

	stdout, stderr, code = runMacroCLI(t, "macro", "run", "nope", "--macros", path)
	if code != 1 || stdout != "" {
		t.Fatalf("unknown macro: code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	if err := json.Unmarshal([]byte(stderr), &payload); err != nil || payload.Error.Code != "not_found" {
		t.Fatalf("unknown macro stderr=%q err=%v", stderr, err)
	}

	badPath := writeMacroFile(t, `{"version":1,"macros":{"m":{"steps":[{"args":["macro","run","x"]}]}}}`)
	stdout, stderr, code = runMacroCLI(t, "macro", "validate", "--macros", badPath)
	if code != 1 || stdout != "" {
		t.Fatalf("invalid config: code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	if err := json.Unmarshal([]byte(stderr), &payload); err != nil || payload.Error.Code != "config" {
		t.Fatalf("invalid config stderr=%q err=%v", stderr, err)
	}
}

func TestMacroRunOverallFailureOutputsAggregateAndStderr(t *testing.T) {
	path := writeMacroFile(t, `{"version":1,"macros":{"m":{"steps":[{"args":["text"]}]}}}`)
	// In the helper process os.Executable is the test binary, not bravectl, so
	// the child step fails. That still exercises the aggregate-on-failure path.
	stdout, stderr, code := runMacroCLI(t, "macro", "run", "m", "--macros", path)
	if code != 1 {
		t.Fatalf("code = %d stdout=%q stderr=%q", code, stdout, stderr)
	}
	var aggregate macro.Result
	if err := json.Unmarshal([]byte(stdout), &aggregate); err != nil {
		t.Fatalf("stdout not aggregate JSON: %q err=%v", stdout, err)
	}
	if aggregate.OK || len(aggregate.Steps) != 1 || aggregate.Steps[0].Error == nil {
		t.Fatalf("unexpected aggregate: %+v", aggregate)
	}
	var payload struct {
		Error struct {
			Code    string `json:"code"`
			Details struct {
				FailedSteps []struct {
					Code string `json:"code"`
				} `json:"failed_steps"`
			} `json:"details"`
		} `json:"error"`
	}
	if err := json.Unmarshal([]byte(stderr), &payload); err != nil || payload.Error.Code != "macro_failed" ||
		len(payload.Error.Details.FailedSteps) != 1 || payload.Error.Details.FailedSteps[0].Code != "step_failed" {
		t.Fatalf("stderr = %q err=%v", stderr, err)
	}
}
