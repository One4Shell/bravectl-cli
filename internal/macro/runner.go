package macro

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"time"
)

// ExecConfig carries the effective global bravectl flags forwarded to each
// step subprocess.
type ExecConfig struct {
	Timeout  time.Duration
	APIURL   string
	MaxChars int
}

// StepError is the structured error stored on a failed step.
type StepError struct {
	Code       string `json:"code"`
	Message    string `json:"message"`
	HTTPStatus int    `json:"http_status,omitempty"`
	ExitCode   int    `json:"exit_code,omitempty"`
	Details    any    `json:"details,omitempty"`
}

// StepResult is the outcome of one executed macro step.
type StepResult struct {
	Index   int             `json:"index"`
	Command string          `json:"command"`
	OK      bool            `json:"ok"`
	Output  json.RawMessage `json:"output,omitempty"`
	Error   *StepError      `json:"error,omitempty"`
}

// Result is the single aggregate JSON document printed by `macro run`.
type Result struct {
	Macro  string          `json:"macro"`
	OK     bool            `json:"ok"`
	Steps  []StepResult    `json:"steps"`
	Result json.RawMessage `json:"result,omitempty"`
}

// RunOutcome is what a command executor reports for one subprocess.
type RunOutcome struct {
	Stdout   []byte
	Stderr   []byte
	ExitCode int
	Err      error
}

// Runner executes the fully assembled argv for a step.
type Runner interface {
	Run(args []string) RunOutcome
}

// OSRunner runs the current bravectl executable as a subprocess.
type OSRunner struct {
	Executable string
}

// Run executes args without a shell and captures stdout/stderr.
func (r OSRunner) Run(args []string) RunOutcome {
	cmd := exec.Command(r.Executable, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	out := RunOutcome{Stdout: stdout.Bytes(), Stderr: stderr.Bytes(), Err: err}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		out.ExitCode = exitErr.ExitCode()
	}
	return out
}

// Run executes resolved steps against the current bravectl executable.
func Run(name string, m Macro, resolved [][]string, cfg ExecConfig) Result {
	exe, err := os.Executable()
	if err != nil {
		return Result{
			Macro: name,
			OK:    false,
			Steps: []StepResult{{
				Index:   1,
				Command: stepCommand(resolved),
				OK:      false,
				Error:   &StepError{Code: "internal", Message: fmt.Sprintf("locate bravectl executable: %v", err)},
			}},
		}
	}
	return RunWith(name, m, resolved, cfg, OSRunner{Executable: exe})
}

// RunWith executes resolved steps using runner. It is the test seam for Run.
func RunWith(name string, m Macro, resolved [][]string, cfg ExecConfig, runner Runner) Result {
	res := Result{Macro: name, OK: true, Steps: make([]StepResult, 0, len(resolved))}
	for i, stepArgs := range resolved {
		args := append(globalArgs(cfg), stepArgs...)
		outcome := runner.Run(args)
		sr := StepResult{Index: i + 1, Command: stepCommand([][]string{stepArgs})}
		ok, output, stepErr := evaluate(outcome)
		sr.OK = ok
		if ok {
			sr.Output = output
			res.Result = output
		} else {
			sr.Error = stepErr
			res.OK = false
		}
		res.Steps = append(res.Steps, sr)
		if !ok && !m.Steps[i].ContinueOnError {
			break
		}
	}
	return res
}

func globalArgs(cfg ExecConfig) []string {
	return []string{
		"--api-url", cfg.APIURL,
		"--timeout", cfg.Timeout.String(),
		"--max-chars", strconv.Itoa(cfg.MaxChars),
	}
}

func stepCommand(steps [][]string) string {
	if len(steps) == 0 || len(steps[0]) == 0 {
		return ""
	}
	return steps[0][0]
}

func evaluate(out RunOutcome) (bool, json.RawMessage, *StepError) {
	stdout := bytes.TrimSpace(out.Stdout)
	stderr := bytes.TrimSpace(out.Stderr)
	if out.Err == nil && out.ExitCode == 0 {
		if len(stdout) == 0 || !json.Valid(stdout) {
			return false, nil, &StepError{
				Code:    "step_failed",
				Message: fmt.Sprintf("step produced invalid JSON on stdout (%d bytes)", len(stdout)),
			}
		}
		return true, json.RawMessage(append([]byte(nil), stdout...)), nil
	}
	if e, ok := parseStderrError(stderr); ok {
		e.ExitCode = out.ExitCode
		return false, nil, e
	}
	msg := fmt.Sprintf("step exited with code %d", out.ExitCode)
	if out.Err != nil && out.ExitCode == 0 {
		msg = fmt.Sprintf("run step: %v", out.Err)
	}
	if len(stderr) > 0 {
		msg += ": " + string(stderr)
	}
	return false, nil, &StepError{Code: "step_failed", Message: msg, ExitCode: out.ExitCode}
}

func parseStderrError(stderr []byte) (*StepError, bool) {
	if len(stderr) == 0 {
		return nil, false
	}
	var payload struct {
		OK    bool `json:"ok"`
		Error struct {
			Code       string `json:"code"`
			Message    string `json:"message"`
			HTTPStatus int    `json:"http_status"`
			Details    any    `json:"details"`
		} `json:"error"`
	}
	if err := json.Unmarshal(stderr, &payload); err != nil || payload.Error.Code == "" {
		return nil, false
	}
	return &StepError{
		Code:       payload.Error.Code,
		Message:    payload.Error.Message,
		HTTPStatus: payload.Error.HTTPStatus,
		Details:    payload.Error.Details,
	}, true
}
