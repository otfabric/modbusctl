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

var stringsCmd = &cobra.Command{
	Use:   "strings",
	Short: "Extract ASCII strings from capture file",
	Example: `
  # Extract strings from a capture file and print to stdout
  modbusctl capture strings --input file.mbcap

  # Extract strings and write output to a file
  modbusctl capture strings --input file.mbcap --output strings.txt

  # A capture beyond the memory budget (16777216 samples, 1GiB): raise it, or turn it off with none
  modbusctl capture strings --input year.mbcap --max-bytes 4GiB

  # Use environment variables instead of CLI arguments
  MODBUSCTL_INPUT=file.mbcap MODBUSCTL_OUTPUT=strings.txt modbusctl capture strings
`,
}

func init() {
	cfg := config.StringsConfig{
		InputFile:  "",
		OutputFile: "",
	}
	config.DeferLoadFromEnv(&cfg)
	config.RegisterFlags(stringsCmd, &cfg)
	cli.MustMarkFlagRequired(stringsCmd, "input")
	CaptureCmd.AddCommand(stringsCmd)

	stringsCmd.RunE = func(cmd *cobra.Command, args []string) error {
		if err := validate.CheckStringsConfig(cfg); err != nil {
			return errs.WrapValidation(err)
		}
		w, finish, err := cli.OpenStdoutOrFile(cfg.OutputFile, cfg.InputFile)
		if err != nil {
			return cli.OutputOpenError(err)
		}
		// A write to --output that failed is an output error (exit 10), whatever the export says.
		return finish(capfile.WrapError(format.ExportStrings(w, cfg)))
	}
}
