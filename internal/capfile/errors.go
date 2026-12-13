// SPDX-License-Identifier: MIT

package capfile

import (
	"errors"

	"github.com/otfabric/go-modbus-capture/capture"
	"github.com/otfabric/modbusctl/internal/errs"
)

// WrapError maps an error from loading or selecting capture data to a typed
// modbusctl error with a stable code:
//
//   - a modbusctl 2.x capture file: invalid input, capture_legacy_format (exit 3);
//   - an ambiguous or empty --target/--function selection: invalid input,
//     capture_selection_ambiguous or capture_selection_empty (exit 3);
//   - a sample of a function modbusctl does not support (vendor or unknown
//     function codes): invalid input, capture_unsupported_function (exit 3);
//   - a capture that needs more memory than --max-samples and --max-bytes
//     allow (capture.ErrBudget): invalid input, capture_over_budget (exit 3);
//   - anything else (a missing, unreadable, corrupt or truncated file): invalid
//     input, capture_load_failed (exit 3).
//
// An error that is already typed is returned as it is.
func WrapError(err error) error {
	if err == nil {
		return nil
	}
	if _, ok := errs.As(err); ok {
		return err
	}
	switch {
	case errors.Is(err, ErrLegacyFormat):
		return errs.InvalidInput(errs.CodeCaptureLegacyFormat, err.Error(), err)
	case errors.Is(err, ErrAmbiguousSelection):
		return errs.InvalidInput(errs.CodeCaptureSelectionAmbiguous, err.Error(), err)
	case errors.Is(err, ErrEmptySelection):
		return errs.InvalidInput(errs.CodeCaptureSelectionEmpty, err.Error(), err)
	case errors.Is(err, ErrUnsupportedFunction):
		return errs.InvalidInput(errs.CodeCaptureUnsupportedFunction, err.Error(), err)
	case errors.Is(err, capture.ErrBudget):
		return errs.InvalidInput(errs.CodeCaptureOverBudget, err.Error(), err)
	}
	return errs.InvalidInput(errs.CodeCaptureLoadFailed, err.Error(), err)
}
