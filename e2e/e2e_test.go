// SPDX-License-Identifier: MIT

//go:build e2e

package e2e

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/otfabric/modbusctl/internal/capfile/capfiletest"
	"github.com/otfabric/modbusctl/internal/types"
)

// run executes the binary named by MODBUSCTL_E2E_BIN (set by make e2e).
func run(t *testing.T, args ...string) (output string, exitCode int) {
	t.Helper()
	bin := os.Getenv("MODBUSCTL_E2E_BIN")
	if bin == "" {
		t.Fatal("MODBUSCTL_E2E_BIN is not set; run make e2e")
	}
	var out bytes.Buffer
	cmd := exec.Command(bin, args...)
	cmd.Stdout = &out
	cmd.Stderr = &out
	err := cmd.Run()
	var exit *exec.ExitError
	switch {
	case err == nil:
		return out.String(), 0
	case errors.As(err, &exit):
		return out.String(), exit.ExitCode()
	default:
		t.Fatalf("run %s: %v", bin, err)
		return "", -1
	}
}

func TestVersionPrintsTheBuiltVersion(t *testing.T) {
	output, code := run(t, "version")
	if code != 0 {
		t.Fatalf("exit code %d, want 0\n%s", code, output)
	}
	// make e2e sets it to the tag of HEAD, empty off a tag: then the binary is a dev build.
	want, ok := os.LookupEnv("MODBUSCTL_E2E_VERSION")
	if !ok {
		t.Fatal("MODBUSCTL_E2E_VERSION is not set; run make e2e")
	}
	if want == "" {
		want = "dev"
	}
	want = strings.TrimPrefix(want, "v")
	if !strings.HasPrefix(output, "modbusctl "+want+" (") || strings.Count(output, "\n") != 1 {
		t.Fatalf("output is not one line naming modbusctl %s:\n%s", want, output)
	}

	output, code = run(t, "version", "--json")
	if code != 0 {
		t.Fatalf("version --json: exit code %d, want 0\n%s", code, output)
	}
	var info map[string]any
	if err := json.Unmarshal([]byte(output), &info); err != nil || info["name"] != "modbusctl" || info["version"] != want {
		t.Fatalf("version --json is not the build information of modbusctl %s (%v):\n%s", want, err, output)
	}
}

// An unknown command is a usage error: exit code 2 in docs/exitcodes.md.
func TestUnknownCommandIsAUsageError(t *testing.T) {
	output, code := run(t, "nosuchcommand")
	if code != 2 {
		t.Fatalf("exit code %d, want 2\n%s", code, output)
	}
	if !strings.Contains(output, `unknown command "nosuchcommand"`) {
		t.Fatalf("output does not name the unknown command:\n%s", output)
	}
}

// A capture beyond the memory budget exits 3 (capture_over_budget) and names
// the flags; the flags raise the budget, and a malformed budget is a usage
// error (2): docs/exitcodes.md.
func TestCaptureOverTheBudget(t *testing.T) {
	rec := func(i uint32) types.CaptureRecord {
		return types.CaptureRecord{Iteration: i, StartAddress: 104, RegisterCount: 1, Data: []byte{0x13, 0x88}}
	}
	in := capfiletest.WriteRecords(t, filepath.Join(t.TempDir(), "three.mbcap"),
		types.CaptureHeader{IP: "127.0.0.1", Port: 502, Unit: 1, Function: 3}, rec(0), rec(1), rec(2))

	output, code := run(t, "capture", "frequencies", "--input", in, "--max-samples", "2")
	if code != 3 {
		t.Fatalf("exit code %d, want 3\n%s", code, output)
	}
	if !strings.Contains(output, "the capture needs more memory than --max-samples=2 and --max-bytes=1GiB allow: raise them, or set them to none") {
		t.Fatalf("output does not name the budget flags:\n%s", output)
	}
	t.Setenv("MODBUSCTL_FORMAT", "json")
	output, code = run(t, "server", "static", "--input", in, "--listen", "127.0.0.1", "--max-bytes", "64")
	if code != 3 || !strings.Contains(output, `"code": "capture_over_budget"`) {
		t.Fatalf("exit code %d, want 3 with capture_over_budget\n%s", code, output)
	}
	t.Setenv("MODBUSCTL_FORMAT", "")

	for _, flags := range [][]string{{"--max-samples", "3"}, {"--max-samples", "none", "--max-bytes", "none"}} {
		output, code = run(t, append([]string{"capture", "frequencies", "--input", in}, flags...)...)
		if code != 0 || !strings.Contains(output, "= 5000.0000") {
			t.Fatalf("%v: exit code %d, want 0 and the frequency\n%s", flags, code, output)
		}
	}

	output, code = run(t, "capture", "frequencies", "--input", in, "--max-bytes", "2XiB")
	if code != 2 || !strings.Contains(output, `invalid argument "2XiB" for "--max-bytes" flag`) {
		t.Fatalf("exit code %d, want 2 for a malformed --max-bytes\n%s", code, output)
	}
}
