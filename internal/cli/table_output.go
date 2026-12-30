/*
 * Copyright (c) 2026 IsArvin.
 * This file is part of ctyun-cli. Please refer to the LICENCE file for licence information.
 */

package cli

import (
	"io"

	"github.com/ArvinZJC/ctyun-cli/internal/output"
)

// defaultTerminalWidth is the fallback when an interactive terminal cannot report its width.
const defaultTerminalWidth = 80

// resolveTableControls checks user selections before confirmation or network
// access. Build the localised columns only when a table control needs them.
func (opts *globalOptions) resolveTableControls(columnsFor func(string) []output.Column) error {
	if opts.Output != "table" || len(opts.Columns) == 0 && opts.Filter == "" && opts.Sort == "" {
		return nil
	}
	columns := columnsFor(opts.Language)
	var err error
	opts.Filter, err = output.ResolveFilterExpression(columns, opts.Filter)
	if err != nil {
		return err
	}
	opts.Sort, err = output.ResolveSortExpression(columns, opts.Sort)
	if err != nil {
		return err
	}
	opts.Columns, err = output.ResolveColumnSelectors(columns, opts.Columns)
	return err
}

// terminalDisplayWidth returns a positive interactive terminal width or zero
// when output is not attached to a terminal.
func terminalDisplayWidth(writer io.Writer, capabilities terminalCapabilities) int {
	if capabilities.Interactive == nil || !capabilities.Interactive(writer) {
		return 0
	}
	width, err := capabilities.Width(writer)
	if err != nil || width <= 0 {
		return defaultTerminalWidth
	}
	return width
}

// renderTableOutput applies the shared terminal-width policy before rendering
// any core, plugin-management, diagnostic, or product-command table.
func renderTableOutput(writer io.Writer, rows []map[string]string, columns []output.Column, options output.TableOptions) (string, error) {
	if options.MaxWidth <= 0 {
		options.MaxWidth = terminalDisplayWidth(writer, defaultTerminalCapabilities)
	}
	return renderOutputTable(rows, columns, options)
}
