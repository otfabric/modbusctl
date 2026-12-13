// SPDX-License-Identifier: MIT

package capture

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/otfabric/modbusctl/internal/capfile/capfiletest"
	"github.com/otfabric/modbusctl/internal/errs"
	"github.com/otfabric/modbusctl/internal/types"
)

// budgetCapture writes a capture of three FC03 samples of holding registers
// 104-105 (5000 and 21) and a device profile for them, and returns the
// arguments of each capture command for it, without the budget flags.
func budgetCapture(t *testing.T) map[string][]string {
	t.Helper()
	tmp := t.TempDir()
	in := capfiletest.WriteRecords(t, filepath.Join(tmp, "three.mbcap"),
		types.CaptureHeader{IP: "127.0.0.1", Port: 502, Unit: 1, Function: 3},
		types.CaptureRecord{Iteration: 0, StartAddress: 104, RegisterCount: 2, Data: []byte{0x13, 0x88, 0, 21}},
		types.CaptureRecord{Iteration: 1, StartAddress: 104, RegisterCount: 2, Data: []byte{0x13, 0x88, 0, 21}},
		types.CaptureRecord{Iteration: 2, StartAddress: 104, RegisterCount: 2, Data: []byte{0x13, 0x88, 0, 21}})
	profile := filepath.Join(tmp, "profile.json")
	writeFile(t, profile, `{"protocolData":{"registers":[{"controlledPropertyId":"f","valueScaleFactor":0.01,"start":104,"size":1,"format":">H"}]}}`)
	return map[string][]string{
		"decode":      {"capture", "decode", "--input", in, "--profile", profile},
		"extract":     {"capture", "extract", "--input", in},
		"strings":     {"capture", "strings", "--input", in},
		"frequencies": {"capture", "frequencies", "--input", in},
	}
}

// A capture beyond the memory budget fails with invalid input (exit 3,
// capture_over_budget) and a message naming the flags, and writes nothing;
// the flags raise the budget or turn it off.
func TestBudget(t *testing.T) {
	for sub, args := range budgetCapture(t) {
		with := func(flags ...string) []string { return append(append([]string(nil), args...), flags...) }
		for _, tc := range []struct {
			flags []string
			want  string
		}{
			{[]string{"--max-samples", "2"}, "more than 2 samples; the capture needs more memory than --max-samples=2 and --max-bytes=1GiB allow: raise them, or set them to none"},
			{[]string{"--max-samples", "1", "--max-bytes", "none"}, "more than 1 samples; the capture needs more memory than --max-samples=1 and --max-bytes=none allow"},
			{[]string{"--max-bytes", "100"}, "more than 100 bytes; the capture needs more memory than --max-samples=16777216 and --max-bytes=100 allow"},
		} {
			out := filepath.Join(t.TempDir(), "out")
			r := run(t, with(append(tc.flags, "--output", out)...)...)
			wantKind(t, r, errs.KindInvalidInput)
			wantExit(t, r, errs.ExitInvalidInput)
			e, _ := errs.As(r.err)
			if e.Code != errs.CodeCaptureOverBudget {
				t.Fatalf("capture %s %v: code %s, want %s", sub, tc.flags, e.Code, errs.CodeCaptureOverBudget)
			}
			wantContains(t, r.err.Error(), "capture: over the memory budget: "+tc.want)
			// --output is opened first, so it exists, but nothing is written to it.
			if got := readFile(t, out); got != "" {
				t.Fatalf("capture %s %v wrote %q", sub, tc.flags, got)
			}
		}
		for _, flags := range [][]string{
			nil, // the default budget
			{"--max-samples", "3"},
			{"--max-samples", "1000", "--max-bytes", "1KiB"},
			{"--max-samples", "none"},
			{"--max-samples", "none", "--max-bytes", "none"},
		} {
			out := filepath.Join(t.TempDir(), "out")
			r := run(t, with(append(flags, "--output", out)...)...)
			wantExit(t, r, errs.ExitOK)
			// The strings of these registers are none.
			if got := readFile(t, out); sub != "strings" && strings.TrimSpace(got) == "" {
				t.Fatalf("capture %s %v wrote nothing", sub, flags)
			}
		}
	}
}

// A malformed budget is rejected by the command line parser, before the
// capture is opened: a usage error (cmd tests the exit code of the binary).
func TestBudget_badValues(t *testing.T) {
	for sub, args := range budgetCapture(t) {
		for _, flags := range [][]string{
			{"--max-samples", "0"},
			{"--max-samples", "-1"},
			{"--max-samples", "1KiB"},
			{"--max-samples", "lots"},
			{"--max-bytes", "0"},
			{"--max-bytes", "2XiB"},
			{"--max-bytes", "2gib"},
			{"--max-bytes", ""},
		} {
			r := run(t, append(append([]string(nil), args...), flags...)...)
			if r.err == nil {
				t.Fatalf("capture %s %v: expected a usage error", sub, flags)
			}
			if _, typed := errs.As(r.err); typed {
				t.Fatalf("capture %s %v: %v is a command error, want the parser's", sub, flags, r.err)
			}
			wantContains(t, r.err.Error(), `invalid argument "`+flags[1]+`" for "`+flags[0]+`" flag`)
		}
	}
}
