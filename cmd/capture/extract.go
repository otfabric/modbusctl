// SPDX-License-Identifier: MIT

package capture

import (
	"github.com/otfabric/modbusctl/internal/analysis"
	"github.com/otfabric/modbusctl/internal/capfile"
	"github.com/otfabric/modbusctl/internal/cli"
	"github.com/otfabric/modbusctl/internal/config"
	"github.com/otfabric/modbusctl/internal/errs"
	"github.com/otfabric/modbusctl/internal/validate"
	"github.com/spf13/cobra"
)

var extractCmd = &cobra.Command{
	Use:   "extract",
	Short: "Extract address blocks from capture file to JSON",
	Example: `
  # Extract address blocks from a capture file and output to stdout
  modbusctl capture extract --input input.mbcap --output register-ranges.json

  # A capture beyond the memory budget (16777216 samples, 1GiB): raise it, or turn it off with none
  modbusctl capture extract --input year.mbcap --max-samples none --max-bytes none

  # Use environment variables instead of CLI arguments
  MODBUSCTL_INPUT=input.mbcap MODBUSCTL_OUTPUT=register-ranges.json modbusctl capture extract
`,
}

func init() {
	cfg := config.ExtractConfig{
		InputFile:  "",
		OutputFile: "",
	}
	config.DeferLoadFromEnv(&cfg)
	config.RegisterFlags(extractCmd, &cfg)
	cli.MustMarkFlagRequired(extractCmd, "input")
	CaptureCmd.AddCommand(extractCmd)

	extractCmd.RunE = func(cmd *cobra.Command, args []string) error {
		if err := validate.CheckExtractConfig(cfg); err != nil {
			return errs.WrapValidation(err)
		}
		w, finish, err := cli.OpenStdoutOrFile(cfg.OutputFile, cfg.InputFile)
		if err != nil {
			return cli.OutputOpenError(err)
		}
		// A write to --output that failed is an output error (exit 10), whatever the export says.
		return finish(capfile.WrapError(analysis.ExportAddressBlocks(w, cfg.InputFile, cfg.CaptureSelection, cfg.CaptureBudget)))
	}
}
