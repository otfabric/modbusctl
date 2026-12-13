// SPDX-License-Identifier: MIT

package cmd

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/otfabric/modbusctl/internal/capfile/capfiletest"
	"github.com/otfabric/modbusctl/internal/errs"
	"github.com/otfabric/modbusctl/internal/types"
	"github.com/spf13/cobra"
)

// budgetCommands are the commands that load a whole capture, with their
// arguments for in (and profile, for capture decode).
func budgetCommands(in, profile string) map[string][]string {
	return map[string][]string{
		"capture decode":      {"capture", "decode", "--input", in, "--profile", profile},
		"capture extract":     {"capture", "extract", "--input", in},
		"capture strings":     {"capture", "strings", "--input", in},
		"capture frequencies": {"capture", "frequencies", "--input", in},
		"server static":       {"server", "static", "--input", in, "--listen", "127.0.0.1"},
		"server replay":       {"server", "replay", "--input", in, "--listen", "127.0.0.1"},
	}
}

// Every command that reads a capture (--input) loads it whole and has the
// budget flags; budgetCommands lists them all.
func TestBudgetFlags_everyCaptureCommand(t *testing.T) {
	var got []string
	walkCommands(rootCmd, func(c *cobra.Command) {
		if c.Flags().Lookup("input") == nil {
			return
		}
		got = append(got, strings.TrimPrefix(c.CommandPath(), rootCmd.Name()+" "))
		for _, name := range []string{"max-samples", "max-bytes"} {
			if c.Flags().Lookup(name) == nil {
				t.Errorf("%s has no --%s", c.CommandPath(), name)
			}
		}
	})
	var want []string
	for name := range budgetCommands("", "") {
		want = append(want, name)
	}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("commands with --input %v, want %v", got, want)
	}
}

// The exit codes of the real command line: a capture over the budget is
// invalid input (3, capture_over_budget) naming the flags, a malformed budget
// is a usage error (2), whether the error is text or JSON (these commands
// have no --format: MODBUSCTL_FORMAT asks for JSON).
func TestBudget_exitCodes(t *testing.T) {
	tmp := t.TempDir()
	rec := func(i uint32) types.CaptureRecord {
		return types.CaptureRecord{Iteration: i, StartAddress: 104, RegisterCount: 1, Data: []byte{0x13, 0x88}}
	}
	in := capfiletest.WriteRecords(t, filepath.Join(tmp, "three.mbcap"),
		types.CaptureHeader{IP: "127.0.0.1", Port: 502, Unit: 1, Function: 3}, rec(0), rec(1), rec(2))
	profile := filepath.Join(tmp, "profile.json")
	if err := os.WriteFile(profile, []byte(`{"protocolData":{"registers":[{"controlledPropertyId":"f","start":104,"size":1,"format":">H"}]}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, args := range budgetCommands(in, profile) {
		with := func(flags ...string) []string { return append(append([]string(nil), args...), flags...) }
		t.Run(name, func(t *testing.T) {
			t.Setenv("MODBUSCTL_FORMAT", "")
			code, stdout, stderr := execute(t, with("--max-samples", "2")...)
			if code != errs.ExitInvalidInput || stdout != "" {
				t.Fatalf("over the budget: exit %d, want %d\n%s\n%s", code, errs.ExitInvalidInput, stdout, stderr)
			}
			wantContains(t, stderr, "error: ", "capture: over the memory budget: more than 2 samples",
				"the capture needs more memory than --max-samples=2 and --max-bytes=1GiB allow: raise them, or set them to none")

			t.Setenv("MODBUSCTL_FORMAT", "json")
			code, stdout, stderr = execute(t, with("--max-bytes", "64")...)
			if code != errs.ExitInvalidInput {
				t.Fatalf("over the budget, JSON: exit %d, want %d\n%s\n%s", code, errs.ExitInvalidInput, stdout, stderr)
			}
			wantFatalJSON(t, stdout, stderr, errs.KindInvalidInput, errs.CodeCaptureOverBudget)
			wantContains(t, stdout, "--max-samples=16777216 and --max-bytes=64 allow")

			for _, flags := range [][]string{{"--max-samples", "0"}, {"--max-samples", "x"}, {"--max-bytes", "1PiB"}, {"--max-bytes", "-2"}} {
				code, stdout, stderr = execute(t, with(flags...)...)
				if code != errs.ExitUsage {
					t.Fatalf("%v: exit %d, want %d\n%s\n%s", flags, code, errs.ExitUsage, stdout, stderr)
				}
				wantFatalJSON(t, stdout, stderr, errs.KindUsage, errs.CodeInvalidUsage)
				wantContains(t, stdout, `invalid argument \"`+flags[1]+`\" for \"`+flags[0]+`\" flag`)
			}
		})
	}
}
