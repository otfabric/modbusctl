// SPDX-License-Identifier: MIT

package capture

import (
	"github.com/otfabric/modbusctl/internal/capfile"
	"github.com/otfabric/modbusctl/internal/cli"
	"github.com/otfabric/modbusctl/internal/config"
	"github.com/otfabric/modbusctl/internal/errs"
	"github.com/otfabric/modbusctl/internal/format"
	"github.com/otfabric/modbusctl/internal/validate"
	"github.com/spf13/cobra"
)

var freqCmd = &cobra.Command{
	Use:   "frequencies",
	Short: "Heuristically detect frequency values in capture file",
	Example: `
  # Scan for potential frequency values in a capture file and print to stdout
  modbusctl capture frequencies --input file.mbcap

  # Write detected frequencies to a file
  modbusctl capture frequencies --input file.mbcap --output freq.txt

  # A capture beyond the memory budget (16777216 samples, 1GiB): raise it, or turn it off with none
  modbusctl capture frequencies --input year.mbcap --max-samples 50000000 --max-bytes 4GiB

  # Use environment variables
  MODBUSCTL_INPUT=file.mbcap MODBUSCTL_OUTPUT=freq.txt modbusctl capture frequencies
`,
}

func init() {
	cfg := config.StringsConfig{
		InputFile:  "",
		OutputFile: "",
	}
	config.DeferLoadFromEnv(&cfg)
	config.RegisterFlags(freqCmd, &cfg)
	cli.MustMarkFlagRequired(freqCmd, "input")
	CaptureCmd.AddCommand(freqCmd)

	freqCmd.RunE = func(cmd *cobra.Command, args []string) error {
		if err := validate.CheckStringsConfig(cfg); err != nil {
			return errs.WrapValidation(err)
		}
		w, finish, err := cli.OpenStdoutOrFile(cfg.OutputFile, cfg.InputFile)
		if err != nil {
			return cli.OutputOpenError(err)
		}
		// A write to --output that failed is an output error (exit 10), whatever the export says.
		return finish(capfile.WrapError(format.ExportHeuristicFrequency(w, cfg.InputFile, cfg.CaptureSelection, cfg.CaptureBudget)))
	}
}
