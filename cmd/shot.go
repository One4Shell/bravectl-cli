package cmd

import (
	"encoding/base64"
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/bravectl/bravectl/internal/output"
)

func init() {
	rootCmd.AddCommand(newShotCmd())
}

func newShotCmd() *cobra.Command {
	var outPath string
	var full, jpeg bool
	cmd := &cobra.Command{
		Use:   "shot [target]",
		Short: "Save a screenshot of a page",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			cl := newClient()
			t, err := resolveTarget(cl, targetSpec(args))
			if err != nil {
				die(resolveErr("shot", err))
			}
			conn := dialTarget(t)
			defer conn.Close()

			format := "png"
			params := map[string]any{"format": format}
			if jpeg {
				format = "jpeg"
				params["format"] = format
				params["quality"] = 80
			}
			if full {
				params["captureBeyondViewport"] = true
			}
			var shot struct {
				Data string `json:"data"`
			}
			if err := conn.Call("Page.captureScreenshot", params, &shot); err != nil {
				die(output.Err{Code: "api_error", Message: fmt.Sprintf("Page.captureScreenshot: %v", err)})
			}
			raw, err := base64.StdEncoding.DecodeString(shot.Data)
			if err != nil {
				die(output.Err{Code: "internal", Message: fmt.Sprintf("decode screenshot payload: %v", err)})
			}
			if err := os.WriteFile(outPath, raw, 0o644); err != nil {
				die(output.Err{Code: "internal", Message: fmt.Sprintf("write %s: %v", outPath, err)})
			}
			return output.WriteJSON(struct {
				File  string `json:"file"`
				Bytes int    `json:"bytes"`
			}{outPath, len(raw)})
		},
	}
	cmd.Flags().StringVar(&outPath, "out", "shot.png", "output image file")
	cmd.Flags().BoolVar(&full, "full", false, "capture the whole scrollable page")
	cmd.Flags().BoolVar(&jpeg, "jpeg", false, "jpeg format, quality 80 (smaller file)")
	return cmd
}
