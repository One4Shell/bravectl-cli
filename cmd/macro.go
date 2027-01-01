package cmd

import (
	"errors"
	"fmt"
	"os"
	"sort"

	"github.com/spf13/cobra"

	"github.com/bravectl/bravectl/internal/macro"
	"github.com/bravectl/bravectl/internal/output"
)

func init() {
	rootCmd.AddCommand(newMacroCmd())
}

func newMacroCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "macro",
		Short: "List, inspect, validate, and run user-defined command macros",
	}
	cmd.AddCommand(newMacroRunCmd(), newMacroListCmd(), newMacroShowCmd(), newMacroValidateCmd())
	return cmd
}

func loadMacroFile(allowMissing bool) (*macro.File, string) {
	path, err := macro.Discover(cfg.MacrosPath)
	if err != nil {
		if errors.Is(err, macro.ErrNotFound) {
			if allowMissing && cfg.MacrosPath == "" {
				return nil, ""
			}
			die(output.Err{Code: "not_found", Message: err.Error()})
		}
		die(output.Err{Code: "config", Message: fmt.Sprintf("resolve macro file: %v", err)})
	}
	def, err := macro.Load(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			die(output.Err{Code: "not_found", Message: fmt.Sprintf("macro file not found: %s", path)})
		}
		die(output.Err{Code: "config", Message: err.Error()})
	}
	return def, path
}

func newMacroListCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List available macros",
		Args:  cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			def, _ := loadMacroFile(true)
			type item struct {
				Name        string   `json:"name"`
				Description string   `json:"description,omitempty"`
				Params      []string `json:"params"`
			}
			items := make([]item, 0)
			if def != nil {
				names := make([]string, 0, len(def.Macros))
				for name := range def.Macros {
					names = append(names, name)
				}
				sort.Strings(names)
				for _, name := range names {
					m := def.Macros[name]
					items = append(items, item{Name: name, Description: m.Description, Params: m.Placeholders()})
				}
			}
			return output.WriteJSON(struct {
				Macros []item `json:"macros"`
			}{items})
		},
	}
}

func newMacroShowCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "show NAME",
		Short: "Show one macro definition",
		Args:  cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			def, path := loadMacroFile(false)
			m, ok := def.Macros[args[0]]
			if !ok {
				die(output.Err{Code: "not_found", Message: fmt.Sprintf("no macro named %q", args[0])})
			}
			return output.WriteJSON(struct {
				Name        string       `json:"name"`
				Description string       `json:"description,omitempty"`
				Params      []string     `json:"params"`
				Steps       []macro.Step `json:"steps"`
				Path        string       `json:"path"`
			}{args[0], m.Description, m.Placeholders(), m.Steps, path})
		},
	}
}

func newMacroValidateCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "validate",
		Short: "Validate the resolved macro definition file",
		Args:  cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			def, path := loadMacroFile(false)
			return output.WriteJSON(struct {
				OK     bool   `json:"ok"`
				Path   string `json:"path"`
				Macros int    `json:"macros"`
			}{true, path, len(def.Macros)})
		},
	}
}

// runMacro is a package-level seam so command tests can inject a fake runner.
var runMacro = func(name string, m macro.Macro, steps [][]string) macro.Result {
	return macro.Run(name, m, steps, macro.ExecConfig{
		Timeout:  cfg.Timeout,
		APIURL:   cfg.APIURL,
		MaxChars: cfg.MaxChars,
	})
}

func newMacroRunCmd() *cobra.Command {
	var paramArgs []string
	cmd := &cobra.Command{
		Use:   "run NAME",
		Short: "Run a named macro",
		Args:  cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			def, _ := loadMacroFile(false)
			name := args[0]
			m, ok := def.Macros[name]
			if !ok {
				die(output.Err{Code: "not_found", Message: fmt.Sprintf("no macro named %q", name)})
			}
			resolved, err := macro.Resolve(m, paramArgs)
			if err != nil {
				output.FailStatus(2, output.Err{Code: "usage", Message: err.Error()})
			}
			res := runMacro(name, m, resolved)
			if err := output.WriteJSON(res); err != nil {
				return err
			}
			if !res.OK {
				type failedStep struct {
					Index   int    `json:"index"`
					Command string `json:"command"`
					Code    string `json:"code"`
					Message string `json:"message"`
				}
				failed := make([]failedStep, 0)
				for _, step := range res.Steps {
					if step.OK || step.Error == nil {
						continue
					}
					failed = append(failed, failedStep{
						Index:   step.Index,
						Command: step.Command,
						Code:    step.Error.Code,
						Message: step.Error.Message,
					})
				}
				message := fmt.Sprintf("macro %q failed at step %d", name, failed[0].Index)
				if len(failed) > 1 {
					message = fmt.Sprintf("macro %q failed at %d steps", name, len(failed))
				}
				output.Fail(output.Err{
					Code:    "macro_failed",
					Message: message,
					Details: map[string]any{"macro": name, "failed_steps": failed},
				})
			}
			return nil
		},
	}
	cmd.Flags().StringArrayVarP(&paramArgs, "param", "p", nil, "macro parameter as key=value (repeatable)")
	return cmd
}

