// Package macro loads, validates, parameterizes, and runs user-defined
// sequences of bravectl commands.
package macro

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"sort"
	"strings"
)

// ErrNotFound is returned when no macro definition file can be located.
var ErrNotFound = errors.New("macro file not found")

var (
	nameRe        = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]*$`)
	paramNameRe   = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	placeholderRe = regexp.MustCompile(`\{\{([A-Za-z_][A-Za-z0-9_]*)\}\}`)
)

// allowedCommands is the explicit allowlist of built-in commands usable in a
// macro step. macro itself is excluded to prevent recursion.
var allowedCommands = map[string]bool{
	"status":  true,
	"tabs":    true,
	"open":    true,
	"go":      true,
	"eval":    true,
	"text":    true,
	"html":    true,
	"shot":    true,
	"console": true,
	"focus":   true,
	"close":   true,
	"version": true,
}

// File is the on-disk macro definition format.
type File struct {
	Version int              `json:"version"`
	Macros  map[string]Macro `json:"macros"`
}

// Macro is one named sequence of bravectl commands.
type Macro struct {
	Description string `json:"description,omitempty"`
	Steps       []Step `json:"steps"`
}

// Step is one command invocation. Args[0] is the bravectl subcommand.
type Step struct {
	Args            []string `json:"args"`
	ContinueOnError bool     `json:"continue_on_error,omitempty"`
}

// Load reads and validates a macro definition file.
func Load(path string) (*File, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var f File
	if err := dec.Decode(&f); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return nil, fmt.Errorf("parse %s: trailing data", path)
	}
	if err := Validate(&f); err != nil {
		return nil, err
	}
	return &f, nil
}

// Validate checks the schema and command allowlist without executing anything.
func Validate(f *File) error {
	if f.Version != 1 {
		return fmt.Errorf("unsupported macro file version %d (want 1)", f.Version)
	}
	if f.Macros == nil {
		return errors.New("missing macros object")
	}
	names := make([]string, 0, len(f.Macros))
	for name := range f.Macros {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		if !nameRe.MatchString(name) {
			return fmt.Errorf("invalid macro name %q", name)
		}
		m := f.Macros[name]
		if len(m.Steps) == 0 {
			return fmt.Errorf("macro %q has no steps", name)
		}
		for i, step := range m.Steps {
			if len(step.Args) == 0 {
				return fmt.Errorf("macro %q step %d has no args", name, i+1)
			}
			if !allowedCommands[step.Args[0]] {
				return fmt.Errorf("macro %q step %d uses unsupported command %q", name, i+1, step.Args[0])
			}
		}
	}
	return nil
}

// Placeholders returns the sorted unique parameter names referenced by m.
func (m Macro) Placeholders() []string {
	set := make(map[string]bool)
	for _, step := range m.Steps {
		for _, arg := range step.Args {
			for _, match := range placeholderRe.FindAllStringSubmatch(arg, -1) {
				set[match[1]] = true
			}
		}
	}
	out := make([]string, 0, len(set))
	for name := range set {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

// ParseParams parses repeated key=value arguments, rejecting malformed keys
// and duplicates.
func ParseParams(values []string) (map[string]string, error) {
	params := make(map[string]string, len(values))
	for _, raw := range values {
		key, value, ok := strings.Cut(raw, "=")
		if !ok {
			return nil, fmt.Errorf("invalid --param %q: expected key=value", raw)
		}
		if !paramNameRe.MatchString(key) {
			return nil, fmt.Errorf("invalid parameter name %q", key)
		}
		if _, exists := params[key]; exists {
			return nil, fmt.Errorf("duplicate parameter %q", key)
		}
		params[key] = value
	}
	return params, nil
}

// Resolve validates parameters against the macro placeholders and returns the
// substituted argv for each step. Substitution is textual inside argv tokens;
// no shell interpretation is performed.
func Resolve(m Macro, paramValues []string) ([][]string, error) {
	params, err := ParseParams(paramValues)
	if err != nil {
		return nil, err
	}
	required := m.Placeholders()
	requiredSet := make(map[string]bool, len(required))
	for _, name := range required {
		requiredSet[name] = true
		if _, ok := params[name]; !ok {
			return nil, fmt.Errorf("missing required parameter %q", name)
		}
	}
	var extras []string
	for name := range params {
		if !requiredSet[name] {
			extras = append(extras, name)
		}
	}
	if len(extras) > 0 {
		sort.Strings(extras)
		return nil, fmt.Errorf("unused parameter(s): %s", strings.Join(extras, ", "))
	}
	resolved := make([][]string, len(m.Steps))
	for i, step := range m.Steps {
		args := make([]string, len(step.Args))
		for j, arg := range step.Args {
			args[j] = placeholderRe.ReplaceAllStringFunc(arg, func(token string) string {
				name := placeholderRe.FindStringSubmatch(token)[1]
				return params[name]
			})
		}
		resolved[i] = args
	}
	return resolved, nil
}
