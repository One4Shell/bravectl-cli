package macro

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestDiscoverPrecedence(t *testing.T) {
	root := t.TempDir()
	repo := filepath.Join(root, "repo")
	sub := filepath.Join(repo, "a", "b")
	home := filepath.Join(root, "home")
	userFile := filepath.Join(root, "xdg", "bravectl", "macros.json")
	projectFile := filepath.Join(repo, projectFileName)
	writeFile(t, projectFile, `{"version":1,"macros":{}}`)
	writeFile(t, userFile, `{"version":1,"macros":{}}`)
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(repo, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}

	got, err := discover("", sub, home, filepath.Join(root, "xdg"))
	if err != nil || got != projectFile {
		t.Fatalf("project discover = %q, %v", got, err)
	}

	// Stop at the git root: a file above it is not a project file.
	outer := filepath.Join(root, projectFileName)
	writeFile(t, outer, `{"version":1,"macros":{}}`)
	emptyRepo := filepath.Join(root, "other")
	emptySub := filepath.Join(emptyRepo, "sub")
	if err := os.MkdirAll(filepath.Join(emptyRepo, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(emptySub, 0o755); err != nil {
		t.Fatal(err)
	}
	got, err = discover("", emptySub, home, filepath.Join(root, "xdg"))
	if err != nil || got != userFile {
		t.Fatalf("user discover = %q, %v", got, err)
	}

	// Explicit path wins, and a missing explicit path does not fall back.
	got, err = discover(projectFile, sub, home, filepath.Join(root, "xdg"))
	if err != nil || got != projectFile {
		t.Fatalf("explicit discover = %q, %v", got, err)
	}
	_, err = discover(filepath.Join(root, "missing.json"), sub, home, filepath.Join(root, "xdg"))
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing explicit err = %v, want ErrNotFound", err)
	}
}

func TestLoadValidation(t *testing.T) {
	valid := `{"version":1,"macros":{"m":{"description":"d","steps":[{"args":["open","https://x/{{path}}"]}]}}}`
	path := filepath.Join(t.TempDir(), "macros.json")
	writeFile(t, path, valid)
	def, err := Load(path)
	if err != nil {
		t.Fatalf("Load valid: %v", err)
	}
	if got := def.Macros["m"].Placeholders(); !reflect.DeepEqual(got, []string{"path"}) {
		t.Fatalf("placeholders = %v", got)
	}

	cases := []struct {
		name string
		body string
		want string
	}{
		{"bad version", `{"version":2,"macros":{}}`, "version"},
		{"missing macros", `{"version":1}`, "macros"},
		{"unknown field", `{"version":1,"macros":{},"extra":true}`, "unknown field"},
		{"unknown step field", `{"version":1,"macros":{"m":{"steps":[{"args":["status"],"bad":1}]}}}`, "unknown field"},
		{"bad name", `{"version":1,"macros":{"bad name":{"steps":[{"args":["status"]}]}}}`, "invalid macro name"},
		{"no steps", `{"version":1,"macros":{"m":{"steps":[]}}}`, "no steps"},
		{"no args", `{"version":1,"macros":{"m":{"steps":[{"args":[]}]}}}`, "no args"},
		{"nested macro", `{"version":1,"macros":{"m":{"steps":[{"args":["macro","run","x"]}]}}}`, "unsupported command"},
		{"trailing data", valid + ` {}`, "trailing data"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := filepath.Join(t.TempDir(), "macros.json")
			writeFile(t, p, tc.body)
			if _, err := Load(p); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Load err = %v, want containing %q", err, tc.want)
			}
		})
	}
}

func TestResolve(t *testing.T) {
	m := Macro{Steps: []Step{
		{Args: []string{"open", "https://example.com/{{path}}?q={{query}}"}},
		{Args: []string{"eval", "{{expr}}"}},
		{Args: []string{"text", "{literal} {{ spaced }}"}},
	}}
	got, err := Resolve(m, []string{"path=a b&c", "expr=1+1", "query=x"})
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	want := [][]string{
		{"open", "https://example.com/a b&c?q=x"},
		{"eval", "1+1"},
		{"text", "{literal} {{ spaced }}"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("resolved = %#v, want %#v", got, want)
	}

	for _, params := range [][]string{
		{"path=x", "expr=y"},                          // missing query
		{"path=x", "expr=y", "query=z", "extra=1"},    // unused
		{"path=x", "expr=y", "query=z", "path=again"}, // duplicate
		{"path=x", "expr=y", "query=z", "bad-name=v"}, // invalid name
		{"path=x", "expr=y", "query=z", "noequals"},   // malformed
	} {
		if _, err := Resolve(m, params); err == nil {
			t.Fatalf("Resolve(%v) succeeded, want error", params)
		}
	}
}

func TestResolveRepeatedPlaceholderAndEmptyValue(t *testing.T) {
	m := Macro{Steps: []Step{{Args: []string{"go", "{{url}}"}}, {Args: []string{"eval", "{{url}}"}}}}
	got, err := Resolve(m, []string{"url="})
	if err != nil {
		t.Fatal(err)
	}
	want := [][]string{{"go", ""}, {"eval", ""}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("resolved = %#v, want %#v", got, want)
	}
}
