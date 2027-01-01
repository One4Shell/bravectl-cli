package output

import (
	"encoding/json"
	"fmt"
	"os"
)

// Err is the structured error payload emitted on stderr on failure.
type Err struct {
	Code       string `json:"code"`
	Message    string `json:"message"`
	HTTPStatus int    `json:"http_status,omitempty"`
	Details    any    `json:"details,omitempty"`
}

type failure struct {
	OK    bool `json:"ok"`
	Error Err  `json:"error"`
}

// WriteJSON emits v to stdout as exactly one JSON document followed by a
// newline. It is the only way data leaves a command.
func WriteJSON(v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(os.Stdout, string(b))
	return err
}

// Fail writes the machine-readable failure to stderr and exits with status
// 1. stdout is left untouched.
func Fail(err Err) {
	FailStatus(1, err)
}

// FailStatus writes the machine-readable failure to stderr and exits with the
// given process status. stdout is left untouched.
func FailStatus(status int, err Err) {
	if err.Code == "" {
		err.Code = "internal"
	}
	_ = json.NewEncoder(os.Stderr).Encode(failure{OK: false, Error: err})
	os.Exit(status)
}
