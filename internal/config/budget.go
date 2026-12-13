// SPDX-License-Identifier: MIT

package config

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/otfabric/go-modbus-capture/capture"
)

// CaptureBudget is the memory budget of a command that loads a whole capture
// (capture.Budget of go-modbus-capture): a binary file stores repeated samples
// in a few bytes, so a small file can describe a capture far larger than
// itself. A zero field keeps the library's default (capture.DefaultMaxSamples,
// capture.DefaultMaxBytes); "none" turns that limit off. The flags have the
// syntax of mbcapctl's.
type CaptureBudget struct {
	MaxSamples SampleLimit `env:"MODBUSCTL_MAX_SAMPLES" desc:"Most samples of the capture held in memory, or none for no limit" flag:"max-samples"`
	MaxBytes   ByteLimit   `env:"MODBUSCTL_MAX_BYTES" desc:"Most bytes the samples of the capture take in memory (64 per sample and their PDUs), with a KiB, MiB, GiB or TiB suffix, or none for no limit" flag:"max-bytes"`
}

// Budget returns the capture.Budget of b.
func (b CaptureBudget) Budget() capture.Budget {
	return capture.Budget{MaxSamples: int64(b.MaxSamples), MaxBytes: int64(b.MaxBytes)}
}

// Flags describes b as the flags that set it, with the defaults filled in, for
// the message of a capture that needs more.
func (b CaptureBudget) Flags() string {
	return fmt.Sprintf("--max-samples=%s and --max-bytes=%s", b.MaxSamples.String(), b.MaxBytes.String())
}

// SampleLimit is the --max-samples flag: a positive number of samples, or
// "none" for no limit. Zero is the default, capture.DefaultMaxSamples.
type SampleLimit int64

// String returns the limit in the syntax of Set, with the default filled in.
func (l *SampleLimit) String() string {
	return formatLimit(int64(*l), capture.DefaultMaxSamples, false)
}

// Set parses a positive number or none.
func (l *SampleLimit) Set(s string) error {
	v, err := parseLimit(s, false)
	if err != nil {
		return err
	}
	*l = SampleLimit(v)
	return nil
}

// Type names the value in the help.
func (*SampleLimit) Type() string { return "N" }

// ByteLimit is the --max-bytes flag: a positive number of bytes with an
// optional KiB, MiB, GiB or TiB suffix, or "none" for no limit. Zero is the
// default, capture.DefaultMaxBytes.
type ByteLimit int64

// String returns the limit in the syntax of Set, with the default filled in.
func (l *ByteLimit) String() string {
	return formatLimit(int64(*l), capture.DefaultMaxBytes, true)
}

// Set parses a positive size or none.
func (l *ByteLimit) Set(s string) error {
	v, err := parseLimit(s, true)
	if err != nil {
		return err
	}
	*l = ByteLimit(v)
	return nil
}

// Type names the value in the help.
func (*ByteLimit) Type() string { return "SIZE" }

// sizeUnits are the binary suffixes of a size, largest first.
var sizeUnits = []struct {
	suffix string
	shift  uint
}{{"TiB", 40}, {"GiB", 30}, {"MiB", 20}, {"KiB", 10}}

// parseLimit parses a positive number, with a size suffix when size is set,
// or none, which is capture.NoLimit.
func parseLimit(s string, size bool) (int64, error) {
	if s == "none" {
		return capture.NoLimit, nil
	}
	digits, shift := s, uint(0)
	if size {
		for _, u := range sizeUnits {
			if d, ok := strings.CutSuffix(s, u.suffix); ok {
				digits, shift = d, u.shift
				break
			}
		}
	}
	v, err := strconv.ParseInt(digits, 10, 64)
	if err != nil || v <= 0 || v > math.MaxInt64>>shift {
		if size {
			return 0, fmt.Errorf("%q is not a positive size (such as 2GiB) or none", s)
		}
		return 0, fmt.Errorf("%q is not a positive number or none", s)
	}
	return v << shift, nil
}

// formatLimit formats v as parseLimit reads it: none for no limit, def for
// zero, and a size with the largest suffix that divides it.
func formatLimit(v, def int64, size bool) string {
	switch {
	case v == 0:
		v = def
	case v < 0:
		return "none"
	}
	if size {
		for _, u := range sizeUnits {
			if v%(1<<u.shift) == 0 {
				return strconv.FormatInt(v>>u.shift, 10) + u.suffix
			}
		}
	}
	return strconv.FormatInt(v, 10)
}
