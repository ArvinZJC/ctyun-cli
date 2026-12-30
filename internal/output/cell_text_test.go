/*
 * Copyright (c) 2026 IsArvin.
 * This file is part of ctyun-cli. Please refer to the LICENCE file for licence information.
 */

package output

import "testing"

// TestTableCellLineEndings checks that a carriage return cannot move the
// cursor back over an earlier column before the rest of the row is printed.
func TestTableCellLineEndings(t *testing.T) {
	for _, ending := range []string{"\r\n", "\r"} {
		checkCellLayout(t, "First"+ending+"second", "First\nsecond", "alpha"+ending+ending+"omega", "alpha\n\nomega")
	}
}

// TestTableCellOnlyLineBreaks keeps the neighbouring columns and borders
// intact when a cell has two lines but neither has any display width.
func TestTableCellOnlyLineBreaks(t *testing.T) {
	got, err := RenderTable(
		[]map[string]string{{"a": "item", "x": "\n", "b": "done"}},
		[]Column{{"a", "A"}, {"x", ""}, {"b", "B"}},
		TableOptions{Style: "plain", NoHeader: true},
	)
	if err != nil {
		t.Fatal(err)
	}
	const want = "+------+--+------+\n| item |  | done |\n|      |  |      |\n+------+--+------+\n"
	if got != want {
		t.Fatalf("table with an empty middle column = %q, want %q", got, want)
	}
}

// TestTableCellTabs measures tab stops from the start of each cell line,
// including after wide characters, consecutive tabs and a full tab stop.
func TestTableCellTabs(t *testing.T) {
	checkCellLayout(t, "A\tB", "A       B", "华东\tX\t\tY\r\n12345678\tZ", "华东    X               Y\n12345678        Z")
}

// checkCellLayout compares labels and data with their expected physical layout
// at natural and constrained widths, leaving the original values available to callers.
func checkCellLayout(t *testing.T, label, wantLabel, value, wantValue string) {
	t.Helper()
	columns := []Column{{"task", "Task"}, {"text", label}, {"state", "State"}}
	rows := []map[string]string{{"task": "release", "text": value, "state": "ready"}}
	wantColumns := []Column{{"task", "Task"}, {"text", wantLabel}, {"state", "State"}}
	wantRows := []map[string]string{{"task": "release", "text": wantValue, "state": "ready"}}
	for _, style := range []string{"bordered", "compact", "plain"} {
		for _, width := range []int{0, 30} {
			options := TableOptions{Style: style, MaxWidth: width}
			want, err := RenderTable(wantRows, wantColumns, options)
			if err != nil {
				t.Fatal(err)
			}
			got, err := RenderTable(rows, columns, options)
			if err != nil {
				t.Fatal(err)
			}
			if got != want {
				t.Errorf("%s width %d with %q: got %q, want %q", style, width, value, got, want)
			}
			if rows[0]["text"] != value || columns[1].Label != label {
				t.Fatal("rendering changed the input")
			}
		}
	}
}
