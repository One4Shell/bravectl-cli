package output

import (
	"encoding/json"
	"fmt"
	"os"
)

// Pagination carries cursor state for collection envelopes.
type Pagination struct {
	HasMore    bool   `json:"has_more"`
	NextCursor string `json:"next_cursor,omitempty"`
}

// Envelope wraps a collection result so machine consumers can rely on a
// stable, self-describing shape (see the cli-forge-skill output contract).
type Envelope struct {
	Items         any         `json:"items"`
	SchemaVersion int         `json:"schema_version,omitempty"`
	Pagination    *Pagination `json:"pagination,omitempty"`
}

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

// Fail writes the machine-readable failure to stderr (used in --json mode)
// and exits with status 1. stdout is left untouched.
func Fail(err Err) {
	if err.Code == "" {
		err.Code = "internal"
	}
	_ = json.NewEncoder(os.Stderr).Encode(failure{OK: false, Error: err})
	os.Exit(1)
}

// FailText exits 1 after printing a human-readable error line to stderr.
func FailText(code, message string) {
	if code == "" {
		code = "internal"
	}
	fmt.Fprintf(os.Stderr, "error[%s]: %s\n", code, message)
	os.Exit(1)
}
