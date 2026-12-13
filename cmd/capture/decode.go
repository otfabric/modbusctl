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

var decodeCmd = &cobra.Command{
	Use:   "decode",
	Short: "Decode the registers of a capture with a device profile",
	Example: `
  # Decode the registers of a capture with a device profile, to a file
  modbusctl capture decode --input data.mbcap --profile device_profile.json --output output.csv

  # Decode one target and function of a capture holding several
  modbusctl capture decode --input data.mbcap --profile device_profile.json --output output.json

  # A capture beyond the memory budget (16777216 samples, 1GiB): raise it, or turn it off with none
  modbusctl capture decode --input year.mbcap --profile device_profile.json --max-samples 50000000 --max-bytes 4GiB

  # Use environment variables instead of CLI arguments
  MODBUSCTL_INPUT=data.mbcap MODBUSCTL_PROFILE=device_profile.json MODBUSCTL_OUTPUT=output.csv modbusctl capture decode
`,
}

func init() {
	cfg := config.DeviceProfileDecodeConfig{
		InputFile:     "",
		DeviceProfile: "",
		OutputFile:    "",
	}
	config.DeferLoadFromEnv(&cfg)
	config.RegisterFlags(decodeCmd, &cfg)
	CaptureCmd.AddCommand(decodeCmd)

	decodeCmd.RunE = func(cmd *cobra.Command, args []string) error {
		if err := validate.CheckDeviceProfileDecodeConfig(cfg); err != nil {
			return errs.WrapValidation(err)
		}
		w, finish, err := cli.OpenStdoutOrFile(cfg.OutputFile, cfg.InputFile, cfg.DeviceProfile)
		if err != nil {
			return cli.OutputOpenError(err)
		}
		// A write to --output that failed is an output error (exit 10), whatever the export says.
		return finish(capfile.WrapError(analysis.ExportDeviceProfileDecode(w, cfg.InputFile, cfg.DeviceProfile, cfg.CaptureSelection, cfg.CaptureBudget)))
	}
}
