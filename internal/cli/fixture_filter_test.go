/*
 * Copyright (c) 2026 IsArvin.
 * This file is part of ctyun-cli. Please refer to the LICENCE file for licence information.
 */

package cli

import (
	"testing"

	"github.com/ArvinZJC/ctyun-cli/internal/plugin"
)

// TestFixtureFilterDocumentedSpelling checks exact fields first and uses only an unambiguous declared alternate.
func TestFixtureFilterDocumentedSpelling(t *testing.T) {
	table := plugin.Table{Columns: []plugin.TableColumn{
		{Key: "date", Path: "date"}, {Key: "sample", Path: "date "}, {Key: "other", Path: " date"},
	}}
	parameters := []plugin.Parameter{{Name: "date", Target: "date"}}
	padded := map[string]any{"date ": "today "}
	if rows := filteredFixtureRows(t, []any{padded}, table, parameters, map[string]string{"date": "today "}); len(rows) != 1 {
		t.Fatal("an exact value in the alternate field must also match")
	}
	for _, tc := range []struct {
		name string
		row  map[string]any
		want bool
	}{
		{"sample", map[string]any{"date ": "today "}, true},
		{"absent", map[string]any{}, false},
		{"different sample", map[string]any{"date ": "yesterday "}, false},
		{"unrelated key", map[string]any{"another": "today"}, false},
		{"exact wins", map[string]any{"date": "yesterday", "date ": "today "}, false},
		{"exact empty wins", map[string]any{"date": "", "date ": "today "}, false},
		{"exact whitespace is significant", map[string]any{"date": "today "}, false},
		{"ambiguous", map[string]any{"date ": "today ", " date": "today"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := filteredFixtureRows(t, []any{tc.row}, table, parameters, map[string]string{"date": "today"})
			if (len(got) == 1) != tc.want {
				t.Fatalf("matched %t, want %t", len(got) == 1, tc.want)
			}
		})
	}
}

// filteredFixtureRows passes decoded fixture rows through the command's projection and filters.
func filteredFixtureRows(t *testing.T, rows []any, table plugin.Table, parameters []plugin.Parameter, values map[string]string) []map[string]string {
	t.Helper()
	table.RowPath = "items"
	filters, err := newFixtureFilters(table, parameters, values, "en-GB")
	if err != nil {
		t.Fatal(err)
	}
	got, err := rowsFromPayload(map[string]any{"items": rows}, table, filters...)
	if err != nil {
		t.Fatal(err)
	}
	return got
}
