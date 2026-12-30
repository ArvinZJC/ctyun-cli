/*
 * Copyright (c) 2026 IsArvin.
 * This file is part of ctyun-cli. Please refer to the LICENCE file for licence information.
 */

package cli

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/ArvinZJC/ctyun-cli/internal/apicontract"
	"github.com/ArvinZJC/ctyun-cli/internal/client"
	"github.com/ArvinZJC/ctyun-cli/internal/diagnostic"
	"github.com/ArvinZJC/ctyun-cli/internal/i18n"
	"github.com/ArvinZJC/ctyun-cli/internal/jsonvalue"
	"github.com/ArvinZJC/ctyun-cli/internal/output"
	"github.com/ArvinZJC/ctyun-cli/internal/plugin"
)

// rowsFromPayload projects matching response rows into cells indexed by stable column keys.
func rowsFromPayload(payload map[string]any, table plugin.Table, filters ...fixtureParameterFilter) ([]map[string]string, error) {
	if table.XML != nil && (payload["status"] == nil || payload["name"] != nil) {
		data, err := json.Marshal(payload)
		if err != nil {
			return nil, err
		}
		var root client.XMLNode
		if err := json.Unmarshal(data, &root); err != nil {
			return nil, err
		}
		rows, err := client.ProjectXML(&root, *table.XML)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			for _, column := range table.Columns {
				if column.Path == "status" {
					row[column.Key] = formatTableCell(payload["status"])
				}
			}
		}
		if len(filters) != 0 {
			rows = slices.DeleteFunc(rows, func(row map[string]string) bool {
				return !matchesFixtureFilters(filters, func(column *plugin.TableColumn) (any, bool) {
					value, ok := row[column.Key]
					return value, ok
				})
			})
		}
		return rows, nil
	}
	rowPath := table.RowPath
	if table.XML != nil {
		rowPath = "$"
	}
	rawRows, err := valueAtPath(payload, apicontract.ResponsePath(payload, rowPath))
	if err != nil {
		return nil, err
	}
	rowValues, ok := rawRows.([]any)
	if !ok {
		if rowMap, ok := rawRows.(map[string]any); ok {
			rowValues = []any{rowMap}
		} else {
			return nil, diagnostic.New("error.row_path_not_array", table.RowPath)
		}
	}

	rows := make([]map[string]string, 0, len(rowValues))
	for _, rawRow := range rowValues {
		rowMap, ok := rawRow.(map[string]any)
		if !ok {
			return nil, diagnostic.New("error.row_path_non_object", table.RowPath)
		}
		if len(filters) != 0 && !matchesFixtureFilters(filters, func(column *plugin.TableColumn) (any, bool) {
			value, err := valueAtPath(rowMap, column.Path)
			return value, err == nil
		}) {
			continue
		}
		row := make(map[string]string, len(table.Columns))
		for _, column := range table.Columns {
			// Missing optional paths render as empty cells; malformed row paths
			// were already rejected above.
			value, err := valueAtPath(rowMap, column.Path)
			if err == nil {
				row[column.Key] = formatTableCell(value)
			}
		}
		rows = append(rows, row)
	}
	return rows, nil
}

// fixtureParameterFilter keeps the typed input separate from its original spelling.
// Distinct arrays and objects can have the same table representation.
type fixtureParameterFilter struct {
	column     *plugin.TableColumn
	alternates []*plugin.TableColumn
	kind       plugin.ParameterValueType
	text       string
	value      any
}

// newFixtureFilters decodes each applicable input once, independently of the row count.
func newFixtureFilters(table plugin.Table, parameters []plugin.Parameter, values map[string]string, language string) ([]fixtureParameterFilter, error) {
	if len(parameters) == 0 || len(values) == 0 {
		return nil, nil
	}
	byPath := make(map[string]*plugin.TableColumn, len(table.Columns))
	var alternates map[string][]*plugin.TableColumn
	for i := range table.Columns {
		column := &table.Columns[i]
		byPath[column.Path] = column
		if trimmed := strings.TrimSpace(column.Path); trimmed != column.Path {
			if alternates == nil {
				alternates = make(map[string][]*plugin.TableColumn)
			}
			alternates[trimmed] = append(alternates[trimmed], column)
		}
	}
	var filters []fixtureParameterFilter
	for _, parameter := range parameters {
		text := values[parameter.Name]
		column := byPath[parameter.Target]
		if text == "" || column == nil {
			continue
		}
		filter := fixtureParameterFilter{column: column, alternates: alternates[parameter.Target], kind: parameter.ValueType, text: text}
		if filter.kind != "" && filter.kind != plugin.ParameterValueString {
			value, err := plugin.ParseParameterValue(parameter, text)
			if err != nil {
				return nil, localizedInvalidOptionValueType(parameter, text, language)
			}
			filter.value = value
		}
		filters = append(filters, filter)
	}
	return filters, nil
}

// matchesFixtureFilters prefers the exact field, including an explicit null. A padded field
// from a published example is a fallback only when its spelling is unambiguous.
func matchesFixtureFilters(filters []fixtureParameterFilter, read func(*plugin.TableColumn) (any, bool)) bool {
	for _, filter := range filters {
		value, exact := read(filter.column)
		if !exact {
			found := false
			for _, alternate := range filter.alternates {
				if candidate, present := read(alternate); present {
					if found {
						return false
					}
					value, found = candidate, true
				}
			}
			if !found {
				return false
			}
		}
		if !filter.matches(value, exact) {
			return false
		}
	}
	return true
}

// matches compares JSON inputs before formatting. Keep literal matching for
// text options and for services that return scalar identifiers as strings.
func (filter fixtureParameterFilter) matches(value any, exact bool) bool {
	_, text := value.(string)
	if filter.kind == plugin.ParameterValueJSON || !text && filter.kind != "" && filter.kind != plugin.ParameterValueString {
		return jsonvalue.Equal(value, filter.value)
	}
	cell := formatTableCell(value)
	return cell == filter.text || !exact && strings.TrimSpace(cell) == filter.text
}

// formatTableCell converts decoded JSON values into readable table cells.
func formatTableCell(value any) string {
	if value == nil {
		return ""
	}
	return formatTableCellValue(value, false)
}

// formatTableCellValue formats nested JSON values with stable object ordering.
func formatTableCellValue(value any, nested bool) string {
	switch typed := value.(type) {
	case []any:
		parts := make([]string, 0, len(typed))
		for _, item := range typed {
			parts = append(parts, formatTableCellValue(item, true))
		}
		return strings.Join(parts, ", ")
	case map[string]any:
		parts := sortedMapCellParts(typed)
		if len(parts) == 0 {
			return "{}"
		}
		if nested {
			return "{" + strings.Join(parts, "; ") + "}"
		}
		return strings.Join(parts, "; ")
	}
	return fmt.Sprint(value)
}

// sortedMapCellParts returns stable key=value fragments for a JSON object cell.
func sortedMapCellParts(value map[string]any) []string {
	if len(value) == 0 {
		return []string{}
	}
	keys := make([]string, 0, len(value))
	for key := range value {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		parts = append(parts, key+"="+formatTableCellValue(value[key], true))
	}
	return parts
}

// tableColumns gives each localized header a selector that resolves back to its own column.
func tableColumns(table plugin.Table, language string) []output.Column {
	columns := make([]output.Column, 0, len(table.Columns))
	names := make(map[string]int, len(table.Columns))
	for _, column := range table.Columns {
		catalog := i18n.Catalog{column.Key: column.Labels}
		label := catalog.Text(column.Key, language)
		columns = append(columns, output.Column{Key: column.Key, Label: label})
		names[column.Key]++
		if label != column.Key {
			names[label]++
		}
	}
	for i, column := range columns {
		if column.Label != column.Key && names[column.Label] > 1 {
			label := column.Label + " (" + column.Key + ")"
			if names[label] > 0 {
				label = column.Key
			}
			columns[i].Label = label
			names[label]++
		}
	}
	return columns
}

// valueAtPath walks a dot-separated path through decoded JSON objects, and
// projects object paths through arrays so table columns can target leaf values.
func valueAtPath(value any, path string) (any, error) {
	if path == "$" {
		return value, nil
	}
	return valueAtPathParts(value, strings.Split(path, "."), path)
}

// valueAtPathParts recursively reads path parts, flattening projected arrays.
func valueAtPathParts(value any, parts []string, fullPath string) (any, error) {
	if len(parts) == 0 {
		return value, nil
	}
	switch typed := value.(type) {
	case map[string]any:
		next, ok := typed[parts[0]]
		if !ok {
			return nil, diagnostic.New("error.path_missing", fullPath, parts[0])
		}
		return valueAtPathParts(next, parts[1:], fullPath)
	case []any:
		projected := make([]any, 0, len(typed))
		for _, item := range typed {
			next, err := valueAtPathParts(item, parts, fullPath)
			if err != nil {
				return nil, err
			}
			projected = appendProjectedValue(projected, next)
		}
		return projected, nil
	default:
		return nil, diagnostic.New("error.path_cannot_read", fullPath, parts[0])
	}
}

// appendProjectedValue appends value, flattening arrays from nested projection.
func appendProjectedValue(values []any, value any) []any {
	if nested, ok := value.([]any); ok {
		return append(values, nested...)
	}
	return append(values, value)
}
