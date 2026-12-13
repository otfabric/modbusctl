// SPDX-License-Identifier: MIT

package format

import (
	"fmt"
	"io"

	"github.com/otfabric/modbusctl/internal/analysis"
	"github.com/otfabric/modbusctl/internal/config"
)

// ExportStrings scans each record's data for embedded ASCII substrings and writes them with their address range.
func ExportStrings(w io.Writer, cfg config.StringsConfig) error {
	records, _, err := analysis.LoadRecords(cfg.InputFile, cfg.CaptureSelection, cfg.CaptureBudget)
	if err != nil {
		return fmt.Errorf("failed to load records: %w", err)
	}

	for _, rec := range stitchAdjacentRecords(records) {
		processASCII(w, &rec)
	}
	return nil
}

// ExportHeuristicFrequency scans the records for potential frequency values and writes them to the provided writer.
// The capture is loaded within the memory budget b.
func ExportHeuristicFrequency(w io.Writer, path string, sel config.CaptureSelection, b config.CaptureBudget) error {
	records, _, err := analysis.LoadRecords(path, sel, b)
	if err != nil {
		return fmt.Errorf("failed to load records: %w", err)
	}

	matches := processFrequency(stitchAdjacentRecords(records))
	n := min(len(matches), 20)
	for _, m := range matches[:n] {
		_, _ = fmt.Fprintf(w, "[%d] %d regs (%s) = %.4f → candidate frequency (confidence: %.2f)\n",
			m.Addr, m.Regs, m.Format, m.Value, m.Confidence)
	}
	return nil
}
