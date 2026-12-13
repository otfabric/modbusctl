// SPDX-License-Identifier: MIT

package capfile

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/otfabric/go-modbus"
	"github.com/otfabric/go-modbus-capture/capture"
	"github.com/otfabric/go-modbus-capture/jsonl"
	"github.com/otfabric/modbusctl/internal/config"
	"github.com/otfabric/modbusctl/internal/errs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func exchange(req, resp []byte) modbus.PDUExchange {
	return modbus.PDUExchange{UnitID: 1, Request: req, Response: resp, Received: time.Now()}
}

func newRecorder(t *testing.T, opts RecorderOptions) (*Recorder, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "rec.mbcap")
	r, err := Create(path, opts)
	require.NoError(t, err)
	require.NoError(t, r.AddTarget(capture.Target{ID: 1, Unit: 1}))
	require.NoError(t, r.AddStream(capture.Stream{ID: 1, Target: 1, Role: capture.RolePoll}))
	// Definitions are written once.
	require.NoError(t, r.AddTarget(capture.Target{ID: 1, Unit: 1}))
	require.NoError(t, r.AddStream(capture.Stream{ID: 1, Target: 1}))
	return r, path
}

// attempt plays one request attempt through the recorder: the tap sees the
// exchanges, then the attempt ends with err.
func attempt(t *testing.T, r *Recorder, err error, exs ...modbus.PDUExchange) {
	t.Helper()
	ctx, tok := r.Begin(context.Background())
	for _, ex := range exs {
		r.Tap().OnPDU(ctx, ex)
	}
	require.NoError(t, r.Commit(tok, 1, err))
}

func TestRecorder_commitsSuccessfulAttemptsOnly(t *testing.T) {
	r, path := newRecorder(t, RecorderOptions{})
	ok := exchange([]byte{0x03, 0, 0, 0, 1}, []byte{0x03, 2, 0, 7})
	attempt(t, r, nil, ok)
	// A busy device answers an exception; the retry succeeds. Only the retry is kept.
	attempt(t, r, &modbus.ExceptionError{}, exchange([]byte{0x03, 0, 0, 0, 1}, []byte{0x83, 6}))
	attempt(t, r, nil, exchange([]byte{0x03, 0, 0, 0, 1}, []byte{0x03, 2, 0, 8}))
	// A response the method rejects (wrong byte count) is not kept either.
	attempt(t, r, errors.New("protocol error"), exchange([]byte{0x03, 0, 0, 0, 1}, []byte{0x03, 4, 0, 8, 0, 9}))
	// A paged FC43 read keeps every page of the call.
	attempt(t, r, nil,
		exchange([]byte{0x2B, 0x0E, 0x01, 0x00}, []byte{0x2B, 0x0E, 0x01, 0x01, 0xFF, 0x01, 0x01, 0x00, 0x01, 'A'}),
		exchange([]byte{0x2B, 0x0E, 0x01, 0x01}, []byte{0x2B, 0x0E, 0x01, 0x01, 0x00, 0x00, 0x01, 0x01, 0x01, 'B'}))
	// A write is never recorded, and an exchange outside an attempt is ignored.
	attempt(t, r, nil, exchange([]byte{0x06, 0, 1, 0, 2}, []byte{0x06, 0, 1, 0, 2}))
	r.Tap().OnPDU(context.Background(), ok)
	require.Equal(t, 4, r.Samples())
	require.NoError(t, r.Close())
	require.NoError(t, r.Close(), "Close is idempotent")
	attempt(t, r, nil, ok) // after Close: dropped

	l, err := Load(path)
	require.NoError(t, err)
	require.False(t, l.Truncated)
	require.True(t, l.Capture.End.Known)
	require.Len(t, l.Samples, 4)
	assert.Equal(t, []byte{0x03, 2, 0, 8}, l.Samples[1].Response)
	assert.Equal(t, byte(0x2B), l.Samples[3].Request[0])
	assert.Equal(t, Producer, l.Header.Producer)
	for i := 1; i < len(l.Samples); i++ {
		assert.GreaterOrEqual(t, l.Samples[i].At, l.Samples[i-1].At)
	}
}

func TestRecorder_exceptions(t *testing.T) {
	r, path := newRecorder(t, RecorderOptions{Exceptions: true, Tags: map[string]string{"site": "lab"}})
	attempt(t, r, &modbus.ExceptionError{}, exchange([]byte{0x03, 0x27, 0x10, 0, 1}, []byte{0x83, 2}))
	attempt(t, r, errors.New("timeout"), exchange([]byte{0x03, 0, 0, 0, 1}, []byte{0x03, 2, 0, 1}))
	require.NoError(t, r.Close())
	l, err := Load(path)
	require.NoError(t, err)
	require.Len(t, l.Samples, 1)
	assert.True(t, l.Samples[0].IsException())
	assert.True(t, l.Header.Exceptions)
	assert.Equal(t, "lab", l.Header.Tags["site"])
}

func TestTargetFor(t *testing.T) {
	for _, tc := range []struct {
		url  string
		want capture.Target
	}{
		{"tcp://10.0.0.1:502", capture.Target{Transport: capture.TransportTCP, Host: "10.0.0.1", Port: 502}},
		{"tcp+tls://plc:802", capture.Target{Transport: capture.TransportTLS, Host: "plc", Port: 802}},
		{"udp://10.0.0.2:502", capture.Target{Transport: capture.TransportUDP, Host: "10.0.0.2", Port: 502}},
		{"rtuovertcp://gw:4001", capture.Target{Transport: capture.TransportRTUOverTCP, Host: "gw", Port: 4001}},
		{"asciiovertcp://gw:4002", capture.Target{Transport: capture.TransportUnknown, Host: "gw", Port: 4002}},
		{"rtu:///dev/ttyUSB0", capture.Target{Transport: capture.TransportRTU,
			Serial: capture.Serial{Device: "/dev/ttyUSB0", Baud: 19200, Parity: capture.ParityEven, DataBits: 8, StopBits: 1}}},
	} {
		got := TargetFor(3, tc.url, 7, config.SerialConfig{Baud: 19200, Parity: "even", DataBits: 8, StopBits: 1}, "x")
		assert.Equal(t, tc.want.Transport, got.Transport, tc.url)
		assert.Equal(t, tc.want.Host, got.Host, tc.url)
		assert.Equal(t, tc.want.Port, got.Port, tc.url)
		assert.Equal(t, tc.want.Serial, got.Serial, tc.url)
		assert.Equal(t, uint32(3), got.ID)
		assert.Equal(t, uint8(7), got.Unit)
		assert.Equal(t, tc.url, got.Tags["url"])
	}
}

func TestOpenReader(t *testing.T) {
	var jl bytes.Buffer
	h := capture.Header{TickNS: 1000, WallStart: time.Unix(0, 0).UTC()}
	w, err := jsonl.NewWriter(&jl, h)
	require.NoError(t, err)
	require.NoError(t, w.Close(capture.End{}))
	for _, tc := range []struct {
		name string
		in   []byte
		enc  Encoding
		err  error
	}{
		{"jsonl", jl.Bytes(), JSONL, nil},
		{"csv", []byte("t,version,tick_ns,wall_start\nheader,0.1,1000,1970-01-01T00:00:00Z\n"), CSV, nil},
		{"v1", []byte("MCAP\x01\x00\x02{}"), "", ErrLegacyFormat},
		{"other", []byte("hello"), "", capture.ErrCorrupt},
	} {
		_, enc, err := OpenReader(bytes.NewReader(tc.in))
		if tc.err != nil {
			require.ErrorIs(t, err, tc.err, tc.name)
			continue
		}
		require.NoError(t, err, tc.name)
		assert.Equal(t, tc.enc, enc, tc.name)
	}
	assert.True(t, strings.Contains(ErrLegacyFormat.Error(), "modbusctl 3"))
}

func TestLoad_truncatedAndErrors(t *testing.T) {
	r, path := newRecorder(t, RecorderOptions{})
	attempt(t, r, nil, exchange([]byte{0x03, 0, 0, 0, 1}, []byte{0x03, 2, 0, 7}))
	require.NoError(t, r.Close())
	b, err := os.ReadFile(path)
	require.NoError(t, err)
	cut := filepath.Join(t.TempDir(), "cut.mbcap")
	require.NoError(t, os.WriteFile(cut, b[:len(b)-20], 0o600))
	l, err := Load(cut)
	require.NoError(t, err)
	assert.True(t, l.Truncated)
	assert.Len(t, l.Samples, 1)
	assert.Equal(t, l.Samples[0].At, l.End(), "a truncated capture holds until its last sample")
	assert.Equal(t, `1 (unit 1)`, l.ListTargets())

	_, err = Load(filepath.Join(t.TempDir(), "missing.mbcap"))
	require.ErrorIs(t, err, os.ErrNotExist)
}

func TestWrapError(t *testing.T) {
	for _, tc := range []struct {
		err  error
		kind errs.Kind
		code string
	}{
		{fmt.Errorf("x.mbcap: %w", ErrLegacyFormat), errs.KindInvalidInput, errs.CodeCaptureLegacyFormat},
		{fmt.Errorf("%w; choose one: ...", ErrAmbiguousSelection), errs.KindInvalidInput, errs.CodeCaptureSelectionAmbiguous},
		{fmt.Errorf("%w for target 2", ErrEmptySelection), errs.KindInvalidInput, errs.CodeCaptureSelectionEmpty},
		{fmt.Errorf("x: %w: sample 3", ErrUnsupportedFunction), errs.KindInvalidInput, errs.CodeCaptureUnsupportedFunction},
		{fmt.Errorf("x: %w", capture.ErrTruncated), errs.KindInvalidInput, errs.CodeCaptureLoadFailed},
		{fmt.Errorf("x: %w: more than 2 samples", capture.ErrBudget), errs.KindInvalidInput, errs.CodeCaptureOverBudget},
		{os.ErrNotExist, errs.KindInvalidInput, errs.CodeCaptureLoadFailed},
		{errs.InvalidInput(errs.CodeInvalidInput, "already typed", nil), errs.KindInvalidInput, errs.CodeInvalidInput},
	} {
		e, ok := errs.As(WrapError(tc.err))
		require.True(t, ok, "%v", tc.err)
		assert.Equal(t, tc.kind, e.Kind, "%v", tc.err)
		assert.Equal(t, tc.code, e.Code, "%v", tc.err)
		assert.ErrorIs(t, WrapError(tc.err), tc.err)
	}
	assert.NoError(t, WrapError(nil))
}

func TestIsSpecRead(t *testing.T) {
	for _, tc := range []struct {
		req  []byte
		want bool
	}{
		{[]byte{0x01, 0, 0, 0, 8}, true},
		{[]byte{0x02, 0, 0, 0, 8}, true},
		{[]byte{0x03, 0, 0, 0, 1}, true},
		{[]byte{0x04, 0, 0, 0, 1}, true},
		{[]byte{0x07}, true},
		{[]byte{0x08, 0x00, 0x00, 0xA5, 0x37}, true},
		{[]byte{0x08, 0x00, 0x02, 0, 0}, true},
		{[]byte{0x08, 0x00, 0x0B, 0, 0}, true},
		{[]byte{0x08, 0x00, 0x12, 0, 0}, true},
		{[]byte{0x08, 0x00, 0x01, 0, 0}, false}, // restart communications
		{[]byte{0x08, 0x00, 0x04, 0, 0}, false}, // force listen only
		{[]byte{0x08, 0x00, 0x0A, 0, 0}, false}, // clear counters
		{[]byte{0x08, 0x00, 0x14, 0, 0}, false}, // clear overrun counter
		{[]byte{0x08, 0x01, 0x0B, 0, 0}, false},
		{[]byte{0x08, 0x00}, false},
		{[]byte{0x0B}, true},
		{[]byte{0x0C}, true},
		{[]byte{0x11}, true},
		{[]byte{0x14, 0x07, 0x06, 0, 1, 0, 0, 0, 1}, true},
		{[]byte{0x18, 0, 1}, true},
		{[]byte{0x2B, 0x0E, 0x01, 0x00}, true},
		{[]byte{0x2B, 0x0D, 0x00}, false},
		{[]byte{0x2B}, false},
		{[]byte{0x05, 0, 0, 0xFF, 0}, false},
		{[]byte{0x10, 0, 0, 0, 1, 2, 0, 0}, false},
		{[]byte{0x15}, false},
		{[]byte{0x17}, false},
		{[]byte{0x41, 0x01}, false},
		{[]byte{0x09}, false},
		{nil, false},
	} {
		assert.Equalf(t, tc.want, IsSpecRead(tc.req), "% X", tc.req)
	}
}

// go-modbus-capture rejects samples of unsupported functions as corrupt; Load
// reports exactly those as ErrUnsupportedFunction, and nothing else.
func TestUnsupportedSample(t *testing.T) {
	for _, req := range [][]byte{{0x41}, {0x10, 0, 0, 0, 1, 2, 0, 0}, {0x08, 0x00, 0x01, 0, 0}, {0x2B, 0x0D}} {
		err := capture.CheckPDUs(req, req)
		require.Errorf(t, err, "% X", req)
		assert.Truef(t, unsupportedSample(fmt.Errorf("x.mbcap: %w", err)), "% X: %v", req, err)
	}
	require.NoError(t, capture.CheckPDUs([]byte{0x08, 0, 0x0B, 0, 0}, []byte{0x08, 0, 0x0B, 0, 1}))
	assert.False(t, unsupportedSample(capture.CheckPDUs([]byte{0x03, 0, 0, 0, 1}, []byte{0x04, 2, 0, 1})), "a mismatched response is corrupt, not unsupported")
	assert.False(t, unsupportedSample(capture.ErrTruncated))
	assert.False(t, unsupportedSample(nil))
}

// recordSamples records n FC03 samples of 2 registers and returns the path.
func recordSamples(t *testing.T, n int) string {
	t.Helper()
	r, path := newRecorder(t, RecorderOptions{})
	for i := range n {
		attempt(t, r, nil, exchange([]byte{0x03, 0, 0, 0, 2}, []byte{0x03, 4, 0, byte(i), 0, 1}))
	}
	require.NoError(t, r.Close())
	return path
}

func TestLoadBudget(t *testing.T) {
	path := recordSamples(t, 3)
	l, err := Load(path)
	require.NoError(t, err)
	require.Len(t, l.Samples, 3, "Load has the default budget")
	samples, cost := l.Cost()
	require.Equal(t, int64(3), samples)
	exact, under := strconv.FormatInt(cost, 10), strconv.FormatInt(cost-1, 10)
	budget := func(samples, bytes string) config.CaptureBudget {
		var b config.CaptureBudget
		if samples != "" {
			require.NoError(t, b.MaxSamples.Set(samples))
		}
		if bytes != "" {
			require.NoError(t, b.MaxBytes.Set(bytes))
		}
		return b
	}
	// Within the budget, exactly at it, raised, or without one: the whole capture.
	for _, b := range []config.CaptureBudget{{}, budget("3", ""), budget("", exact), budget("1000", "1MiB"), budget("none", "none")} {
		l, err = LoadBudget(path, b)
		require.NoError(t, err, b.Flags())
		assert.Len(t, l.Samples, 3, b.Flags())
		assert.False(t, l.Truncated, b.Flags())
	}
	// Over either limit: an error naming the limit and the flags, never a partial capture.
	for _, tc := range []struct {
		b    config.CaptureBudget
		want string
	}{
		{budget("2", ""), "more than 2 samples; the capture needs more memory than --max-samples=2 and --max-bytes=1GiB allow: raise them, or set them to none"},
		{budget("2", "none"), "more than 2 samples; the capture needs more memory than --max-samples=2 and --max-bytes=none allow"},
		{budget("", under), "more than " + under + " bytes; the capture needs more memory than --max-samples=16777216 and --max-bytes=" + under + " allow"},
		{budget("none", "100"), "more than 100 bytes; the capture needs more memory than --max-samples=none and --max-bytes=100 allow"},
	} {
		l, err = LoadBudget(path, tc.b)
		require.ErrorIs(t, err, capture.ErrBudget, tc.b.Flags())
		assert.Nil(t, l, tc.b.Flags())
		assert.Contains(t, err.Error(), path+": capture: over the memory budget: "+tc.want)
		e, ok := errs.As(WrapError(err))
		require.True(t, ok)
		assert.Equal(t, errs.KindInvalidInput, e.Kind)
		assert.Equal(t, errs.CodeCaptureOverBudget, e.Code)
		assert.Equal(t, errs.ExitInvalidInput, errs.ExitCodeForKind(e.Kind))
	}
}

// A truncated file is read as far as it goes, but a truncated file over the
// budget before it ends is over the budget: the samples read before the budget
// ran out are not taken for the truncated capture.
func TestLoadBudget_truncated(t *testing.T) {
	b, err := os.ReadFile(recordSamples(t, 3))
	require.NoError(t, err)
	cut := filepath.Join(t.TempDir(), "cut.mbcap")
	require.NoError(t, os.WriteFile(cut, b[:len(b)-20], 0o600))

	l, err := LoadBudget(cut, config.CaptureBudget{})
	require.NoError(t, err)
	require.True(t, l.Truncated)
	n := len(l.Samples)
	require.GreaterOrEqual(t, n, 2)

	var over config.CaptureBudget
	require.NoError(t, over.MaxSamples.Set(strconv.Itoa(n-1)))
	l, err = LoadBudget(cut, over)
	require.ErrorIs(t, err, capture.ErrBudget)
	assert.NotErrorIs(t, err, capture.ErrTruncated)
	assert.Nil(t, l)
	e, ok := errs.As(WrapError(err))
	require.True(t, ok)
	assert.Equal(t, errs.CodeCaptureOverBudget, e.Code)

	var exact config.CaptureBudget
	require.NoError(t, exact.MaxSamples.Set(strconv.Itoa(n)))
	l, err = LoadBudget(cut, exact)
	require.NoError(t, err, "the samples the truncated file holds fit")
	assert.True(t, l.Truncated)
	assert.Len(t, l.Samples, n)
}
