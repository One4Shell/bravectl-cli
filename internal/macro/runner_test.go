package macro

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"
)

type fakeRunner struct {
	calls    [][]string
	outcomes []RunOutcome
}

func (f *fakeRunner) Run(args []string) RunOutcome {
	f.calls = append(f.calls, append([]string(nil), args...))
	out := f.outcomes[0]
	f.outcomes = f.outcomes[1:]
	return out
}

func TestRunWithSuccessAggregateAndGlobalFlags(t *testing.T) {
	m := Macro{Steps: []Step{{Args: []string{"open", "https://x/"}}, {Args: []string{"text"}}}}
	resolved := [][]string{{"open", "https://x/"}, {"text"}}
	fr := &fakeRunner{outcomes: []RunOutcome{
		{Stdout: []byte(`{"id":"A"}`)},
		{Stdout: []byte(`{"text":"hello"}` + "\n")},
	}}
	cfg := ExecConfig{APIURL: "http://127.0.0.1:9333", Timeout: 12 * time.Second, MaxChars: 5}
	res := RunWith("m", m, resolved, cfg, fr)
	if !res.OK || res.Macro != "m" || len(res.Steps) != 2 {
		t.Fatalf("unexpected result: %+v", res)
	}
	if string(res.Result) != `{"text":"hello"}` {
		t.Fatalf("result = %s", res.Result)
	}
	wantArgs := []string{"--api-url", "http://127.0.0.1:9333", "--timeout", "12s", "--max-chars", "5", "open", "https://x/"}
	if !reflect.DeepEqual(fr.calls[0], wantArgs) {
		t.Fatalf("first call = %#v, want %#v", fr.calls[0], wantArgs)
	}
}

func TestRunWithStopAndPreserveStructuredError(t *testing.T) {
	m := Macro{Steps: []Step{
		{Args: []string{"open", "https://x/"}},
		{Args: []string{"eval", "bad"}},
		{Args: []string{"text"}},
	}}
	resolved := [][]string{{"open", "https://x/"}, {"eval", "bad"}, {"text"}}
	fr := &fakeRunner{outcomes: []RunOutcome{
		{Stdout: []byte(`{"id":"A"}`)},
		{Stderr: []byte(`{"ok":false,"error":{"code":"eval_error","message":"boom","details":{"expression":"bad"}}}` + "\n"), ExitCode: 1, Err: errors.New("exit status 1")},
	}}
	res := RunWith("m", m, resolved, ExecConfig{Timeout: time.Second}, fr)
	if res.OK || len(res.Steps) != 2 || len(fr.calls) != 2 {
		t.Fatalf("unexpected stop result: %+v calls=%d", res, len(fr.calls))
	}
	step := res.Steps[1]
	if step.OK || step.Error == nil || step.Error.Code != "eval_error" || step.Error.Message != "boom" || step.Error.ExitCode != 1 {
		t.Fatalf("unexpected step error: %+v", step)
	}
	if string(res.Result) != `{"id":"A"}` {
		t.Fatalf("result = %s, want last successful output", res.Result)
	}
}

func TestRunWithContinueOnError(t *testing.T) {
	m := Macro{Steps: []Step{
		{Args: []string{"open", "https://x/"}, ContinueOnError: true},
		{Args: []string{"text"}},
	}}
	resolved := [][]string{{"open", "https://x/"}, {"text"}}
	fr := &fakeRunner{outcomes: []RunOutcome{
		{Stdout: []byte(`{"id":"A"}`)},
		{Stderr: []byte("plain failure\n"), ExitCode: 2, Err: errors.New("exit status 2")},
	}}
	res := RunWith("m", m, resolved, ExecConfig{Timeout: time.Second}, fr)
	if res.OK || len(res.Steps) != 2 || len(fr.calls) != 2 {
		t.Fatalf("unexpected continue result: %+v calls=%d", res, len(fr.calls))
	}
	if res.Steps[1].Error == nil || res.Steps[1].Error.Code != "step_failed" || res.Steps[1].Error.ExitCode != 2 {
		t.Fatalf("unexpected error: %+v", res.Steps[1].Error)
	}
	if !strings.Contains(res.Steps[1].Error.Message, "plain failure") {
		t.Fatalf("message = %q", res.Steps[1].Error.Message)
	}
	if string(res.Result) != `{"id":"A"}` {
		t.Fatalf("result = %s", res.Result)
	}
}

func TestRunWithInvalidStdout(t *testing.T) {
	m := Macro{Steps: []Step{{Args: []string{"text"}}}}
	fr := &fakeRunner{outcomes: []RunOutcome{{Stdout: []byte("not-json")}}}
	res := RunWith("m", m, [][]string{{"text"}}, ExecConfig{Timeout: time.Second}, fr)
	if res.OK || len(res.Steps) != 1 || res.Steps[0].Error == nil || res.Steps[0].Error.Code != "step_failed" {
		t.Fatalf("unexpected result: %+v", res)
	}
	if _, err := json.Marshal(res); err != nil {
		t.Fatalf("aggregate is not JSON: %v", err)
	}
}
