// SPDX-License-Identifier: MIT

package config

import (
	"math"
	"testing"

	"github.com/otfabric/go-modbus-capture/capture"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSampleLimit(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want int64
		str  string
	}{
		{"1", 1, "1"},
		{"2", 2, "2"},
		{"16777216", capture.DefaultMaxSamples, "16777216"},
		{"9223372036854775807", math.MaxInt64, "9223372036854775807"},
		{"none", capture.NoLimit, "none"},
	} {
		var l SampleLimit
		require.NoError(t, l.Set(tc.in), tc.in)
		assert.Equal(t, tc.want, int64(l), tc.in)
		assert.Equal(t, tc.str, l.String(), tc.in)
	}
	// The samples take no size suffix, and only a positive number or none.
	for _, in := range []string{"", "0", "-1", "-5", "x", "1KiB", "1.5", "None", "9223372036854775808", " 1"} {
		var l SampleLimit
		err := l.Set(in)
		require.Error(t, err, in)
		assert.Contains(t, err.Error(), "is not a positive number or none", in)
		assert.Zero(t, l, "a failed Set keeps the value")
	}
	var unset SampleLimit
	assert.Equal(t, "16777216", unset.String(), "zero is the library's default")
	assert.Equal(t, "N", unset.Type())
}

func TestByteLimit(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want int64
		str  string
	}{
		{"1", 1, "1"},
		{"100", 100, "100"},
		{"1024", 1024, "1KiB"},
		{"1KiB", 1 << 10, "1KiB"},
		{"3MiB", 3 << 20, "3MiB"},
		{"2GiB", 2 << 30, "2GiB"},
		{"1536MiB", 1536 << 20, "1536MiB"},
		{"8TiB", 8 << 40, "8TiB"},
		{"8388607TiB", 8388607 << 40, "8388607TiB"},
		{"none", capture.NoLimit, "none"},
	} {
		var l ByteLimit
		require.NoError(t, l.Set(tc.in), tc.in)
		assert.Equal(t, tc.want, int64(l), tc.in)
		assert.Equal(t, tc.str, l.String(), tc.in)
	}
	for _, in := range []string{"", "0", "0GiB", "-1", "-1KiB", "GiB", "2XiB", "2gib", "2 GiB", "2KB", "8388608TiB", "9223372036854775808"} {
		var l ByteLimit
		err := l.Set(in)
		require.Error(t, err, in)
		assert.Contains(t, err.Error(), "is not a positive size (such as 2GiB) or none", in)
		assert.Zero(t, l, "a failed Set keeps the value")
	}
	var unset ByteLimit
	assert.Equal(t, "1GiB", unset.String(), "zero is the library's default")
	assert.Equal(t, "SIZE", unset.Type())
}

func TestCaptureBudget(t *testing.T) {
	var b CaptureBudget
	assert.Equal(t, capture.Budget{}, b.Budget(), "unset is the library's default budget")
	assert.Equal(t, "--max-samples=16777216 and --max-bytes=1GiB", b.Flags())

	require.NoError(t, b.MaxSamples.Set("2"))
	require.NoError(t, b.MaxBytes.Set("none"))
	assert.Equal(t, capture.Budget{MaxSamples: 2, MaxBytes: capture.NoLimit}, b.Budget())
	assert.Equal(t, "--max-samples=2 and --max-bytes=none", b.Flags())
	maxSamples, maxBytes := b.Budget().Limits()
	assert.Equal(t, int64(2), maxSamples)
	assert.Equal(t, int64(capture.NoLimit), maxBytes)
}

// The budget flags are registered as their own values: their syntax, their
// placeholder in the help and the defaults it shows.
func TestRegisterFlags_captureBudget(t *testing.T) {
	cfg := StringsConfig{}
	cmd := &cobra.Command{Use: "x"}
	RegisterFlags(cmd, &cfg)

	samples := cmd.Flags().Lookup("max-samples")
	require.NotNil(t, samples)
	assert.Equal(t, "N", samples.Value.Type())
	assert.Equal(t, "16777216", samples.DefValue)
	assert.Contains(t, samples.Usage, "[env: MODBUSCTL_MAX_SAMPLES]")
	bytes := cmd.Flags().Lookup("max-bytes")
	require.NotNil(t, bytes)
	assert.Equal(t, "SIZE", bytes.Value.Type())
	assert.Equal(t, "1GiB", bytes.DefValue)
	assert.Contains(t, bytes.Usage, "[env: MODBUSCTL_MAX_BYTES]")

	require.NoError(t, cmd.Flags().Parse([]string{"--max-samples", "none", "--max-bytes", "2MiB"}))
	assert.Equal(t, capture.Budget{MaxSamples: capture.NoLimit, MaxBytes: 2 << 20}, cfg.Budget())
	err := cmd.Flags().Parse([]string{"--max-bytes", "lots"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), `"lots" is not a positive size`)

	// Every command that loads a whole capture has the flags.
	for _, cfg := range []any{&ExtractConfig{}, &StringsConfig{}, &DeviceProfileDecodeConfig{}, &StaticServerConfig{}, &ReplayServerConfig{}} {
		c := &cobra.Command{Use: "x"}
		RegisterFlags(c, cfg)
		assert.NotNil(t, c.Flags().Lookup("max-samples"), "%T", cfg)
		assert.NotNil(t, c.Flags().Lookup("max-bytes"), "%T", cfg)
	}
}

func TestLoadFromEnv_captureBudget(t *testing.T) {
	t.Setenv("MODBUSCTL_MAX_SAMPLES", "none")
	t.Setenv("MODBUSCTL_MAX_BYTES", "4GiB")
	var cfg ReplayServerConfig
	require.NoError(t, LoadFromEnv(&cfg))
	assert.Equal(t, capture.Budget{MaxSamples: capture.NoLimit, MaxBytes: 4 << 30}, cfg.Budget())

	t.Setenv("MODBUSCTL_MAX_SAMPLES", "0")
	t.Setenv("MODBUSCTL_MAX_BYTES", "1XiB")
	cfg = ReplayServerConfig{}
	err := LoadFromEnv(&cfg)
	require.Error(t, err)
	assert.Contains(t, err.Error(), `MODBUSCTL_MAX_SAMPLES="0": "0" is not a positive number or none`)
	assert.Contains(t, err.Error(), `MODBUSCTL_MAX_BYTES="1XiB": "1XiB" is not a positive size`)
	assert.Equal(t, capture.Budget{}, cfg.Budget(), "malformed variables keep the default")
}
