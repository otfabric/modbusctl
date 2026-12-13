// SPDX-License-Identifier: MIT

package server

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/otfabric/modbusctl/internal/capfile/capfiletest"
	"github.com/otfabric/modbusctl/internal/errs"
	"github.com/otfabric/modbusctl/internal/types"
)

// threeSamples writes a capture of three FC03 samples of holding registers
// 104-105 (5000 and 21) of unit 1.
func threeSamples(t *testing.T) string {
	t.Helper()
	rec := func(i uint32) types.CaptureRecord {
		return types.CaptureRecord{Iteration: i, StartAddress: 104, RegisterCount: 2, Data: []byte{0x13, 0x88, 0, 21}}
	}
	return capfiletest.WriteRecords(t, filepath.Join(t.TempDir(), "three.mbcap"),
		types.CaptureHeader{IP: "127.0.0.1", Port: 502, Unit: 1, Function: 3}, rec(0), rec(1), rec(2))
}

// A capture beyond the memory budget is refused before the server binds its
// port: invalid input (exit 3, capture_over_budget), naming the flags. The
// flags raise the budget or turn it off.
func TestBudget(t *testing.T) {
	in := threeSamples(t)
	for _, sub := range []string{"static", "replay"} {
		for _, tc := range []struct {
			flags []string
			want  string
		}{
			{[]string{"--max-samples", "2"}, "more than 2 samples; the capture needs more memory than --max-samples=2 and --max-bytes=1GiB allow: raise them, or set them to none"},
			{[]string{"--max-bytes", "1"}, "more than 1 bytes; the capture needs more memory than --max-samples=16777216 and --max-bytes=1 allow"},
		} {
			args := append([]string{"server", sub, "--input", in, "--listen", "127.0.0.1", "--port", freePort(t)}, tc.flags...)
			r := run(t, args...)
			wantKind(t, r, errs.KindInvalidInput)
			wantExit(t, r, errs.ExitInvalidInput)
			e, _ := errs.As(r.err)
			if e.Code != errs.CodeCaptureOverBudget {
				t.Fatalf("server %s %v: code %s, want %s", sub, tc.flags, e.Code, errs.CodeCaptureOverBudget)
			}
			wantContains(t, r.err.Error(), "capture: over the memory budget: "+tc.want)
			if strings.Contains(r.stderr, "Serving") {
				t.Fatalf("server %s %v served a capture over its budget:\n%s", sub, tc.flags, r.stderr)
			}
		}
		for _, flags := range [][]string{
			{"--max-samples", "3"},
			{"--max-samples", "none", "--max-bytes", "none"},
		} {
			s := startServer(t, append([]string{sub, "--input", in}, flags...)...)
			got, err := readHolding(t, s.dial(t), 1, 104, 2)
			if err != nil {
				t.Fatalf("server %s %v: %v", sub, flags, err)
			}
			if fmt.Sprint(got) != "[5000 21]" {
				t.Fatalf("server %s %v served %v", sub, flags, got)
			}
			if r := s.stop(t); r.err != nil {
				t.Fatalf("server %s %v: %v", sub, flags, r.err)
			}
		}
	}
}

// A malformed budget is rejected by the command line parser before anything
// is loaded or bound (cmd tests the exit code of the binary).
func TestBudget_badValues(t *testing.T) {
	in := threeSamples(t)
	for _, sub := range []string{"static", "replay"} {
		for _, flags := range [][]string{{"--max-samples", "0"}, {"--max-samples", "2MiB"}, {"--max-bytes", "-1"}, {"--max-bytes", "1 GiB"}} {
			r := run(t, append([]string{"server", sub, "--input", in, "--port", freePort(t)}, flags...)...)
			if r.err == nil {
				t.Fatalf("server %s %v: expected a usage error", sub, flags)
			}
			if _, typed := errs.As(r.err); typed {
				t.Fatalf("server %s %v: %v is a command error, want the parser's", sub, flags, r.err)
			}
			wantContains(t, r.err.Error(), `invalid argument "`+flags[1]+`" for "`+flags[0]+`" flag`)
		}
	}
}
