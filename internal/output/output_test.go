/*
 * Copyright (c) 2026 IsArvin.
 * This file is part of ctyun-cli. Please refer to the LICENCE file for licence information.
 */

package output

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/mattn/go-runewidth"
)

// TestRenderTableUsesWidestPhysicalLine checks natural widths of multiline labels and values.
func TestRenderTableUsesWidestPhysicalLine(t *testing.T) {
	rows := []map[string]string{{"region": "华东\n上海", "id": "r1"}}
	columns := []Column{{Key: "region", Label: "区\n域"}, {Key: "id", Label: "ID"}}
	got, err := RenderTable(rows, columns, TableOptions{Style: "plain"})
	if err != nil {
		t.Fatal(err)
	}
	const want = "+------+----+\n| 区   | ID |\n| 域   |    |\n+------+----+\n| 华东 | r1 |\n| 上海 |    |\n+------+----+\n"
	if got != want {
		t.Errorf("multiline table:\n%swant:\n%s", got, want)
	}
}

func TestRenderTableUsesSelectedColumnsAndLabels(t *testing.T) {
	rows := []map[string]string{
		{"instance_id": "ins-1", "name": "web", "status": "running", "private_ip": "10.0.0.2"},
	}
	columns := []Column{
		{Key: "instance_id", Label: "Instance ID"},
		{Key: "name", Label: "Name"},
		{Key: "status", Label: "Status"},
		{Key: "private_ip", Label: "Private IP"},
	}

	got, err := RenderTable(rows, columns, TableOptions{Columns: []string{"instance_id", "status"}})
	if err != nil {
		t.Fatalf("RenderTable returned error: %v", err)
	}

	if !strings.Contains(got, "Instance ID") || !strings.Contains(got, "Status") {
		t.Fatalf("rendered table is missing selected headers:\n%s", got)
	}
	if strings.Contains(got, "Private IP") {
		t.Fatalf("rendered table contains unselected header:\n%s", got)
	}
}

func TestRenderTableSelectsColumnsByVisibleLabel(t *testing.T) {
	rows := []map[string]string{{"instance_id": "ins-1", "name": "web", "status": "running"}}
	columns := []Column{
		{Key: "instance_id", Label: "实例ID"},
		{Key: "name", Label: "名称"},
		{Key: "status", Label: "状态"},
	}

	got, err := RenderTable(rows, columns, TableOptions{Columns: []string{"实例ID", "名称"}, Style: "compact"})
	if err != nil {
		t.Fatalf("RenderTable returned error: %v", err)
	}
	if !strings.Contains(got, "实例ID") || !strings.Contains(got, "名称") || strings.Contains(got, "状态") {
		t.Fatalf("rendered table did not select visible labels:\n%s", got)
	}
}

func TestRenderTableCanHideHeader(t *testing.T) {
	got, err := RenderTable(
		[]map[string]string{{"instance_id": "ins-1"}},
		[]Column{{Key: "instance_id", Label: "Instance ID"}},
		TableOptions{NoHeader: true},
	)
	if err != nil {
		t.Fatalf("RenderTable returned error: %v", err)
	}
	if strings.Contains(got, "Instance ID") {
		t.Fatalf("rendered table contains header despite NoHeader:\n%s", got)
	}
}

func TestRenderTableCanRenderSingleRowVertically(t *testing.T) {
	got, err := RenderTable(
		[]map[string]string{{"ecs": "yes", "ebs": "SATA, SAS"}},
		[]Column{{Key: "ecs", Label: "ECS"}, {Key: "ebs", Label: "EBS"}},
		TableOptions{Vertical: true, FieldLabel: "Field", ValueLabel: "Value", Style: "plain"},
	)
	if err != nil {
		t.Fatalf("RenderTable returned error: %v", err)
	}
	for _, want := range []string{"Field", "Value", "ECS", "yes", "EBS", "SATA, SAS"} {
		if !strings.Contains(got, want) {
			t.Fatalf("vertical table missing %q:\n%s", want, got)
		}
	}
}

func TestRenderTableVerticalUsesFallbackLabelsAndKeepsMultipleRowsHorizontal(t *testing.T) {
	got, err := RenderTable(
		[]map[string]string{{"ecs": "yes"}},
		[]Column{{Key: "ecs", Label: "ECS"}},
		TableOptions{Vertical: true, Style: "compact"},
	)
	if err != nil {
		t.Fatalf("RenderTable returned error: %v", err)
	}
	if !strings.Contains(got, "Field") || !strings.Contains(got, "Value") {
		t.Fatalf("vertical table did not use fallback labels:\n%s", got)
	}

	got, err = RenderTable(
		[]map[string]string{{"ecs": "yes"}, {"ecs": "no"}},
		[]Column{{Key: "ecs", Label: "ECS"}},
		TableOptions{Vertical: true, Style: "compact"},
	)
	if err != nil {
		t.Fatalf("RenderTable returned error for multiple rows: %v", err)
	}
	if strings.Contains(got, "Field") || strings.Contains(got, "Value") || !strings.Contains(got, "ECS") {
		t.Fatalf("multiple rows should stay horizontal:\n%s", got)
	}
}

func TestRenderTableDefaultsToBorderedStyle(t *testing.T) {
	got, err := RenderTable(
		[]map[string]string{{"name": "华东1", "status": "running"}},
		[]Column{{Key: "name", Label: "资源池名称"}, {Key: "status", Label: "Status"}},
		TableOptions{},
	)
	if err != nil {
		t.Fatalf("RenderTable returned error: %v", err)
	}
	for _, want := range []string{"┌", "┬", "│ 资源池名称 ", "├", "└"} {
		if !strings.Contains(got, want) {
			t.Fatalf("default bordered table missing %q:\n%s", want, got)
		}
	}
}

func TestRenderTableAlignsWideCharacters(t *testing.T) {
	got, err := RenderTable(
		[]map[string]string{
			{"name": "华东1", "status": "running"},
			{"name": "prod", "status": "stopped"},
		},
		[]Column{{Key: "name", Label: "资源池名称"}, {Key: "status", Label: "Status"}},
		TableOptions{Style: "compact"},
	)
	if err != nil {
		t.Fatalf("RenderTable returned error: %v", err)
	}

	for _, want := range []string{
		"华东1       running",
		"prod        stopped",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("wide character alignment missing %q:\n%s", want, got)
		}
	}
}

func TestRenderTableAlignsEmojiWidth(t *testing.T) {
	got, err := RenderTable(
		[]map[string]string{
			{"name": "✅✅", "status": "running"},
			{"name": "prod", "status": "stopped"},
		},
		[]Column{{Key: "name", Label: "名称"}, {Key: "status", Label: "Status"}},
		TableOptions{Style: "compact"},
	)
	if err != nil {
		t.Fatalf("RenderTable returned error: %v", err)
	}

	if !strings.Contains(got, "✅✅  running") {
		t.Fatalf("emoji-width alignment is off:\n%s", got)
	}
}

func TestRenderTableWrapsWideContentToMaximumDisplayWidth(t *testing.T) {
	got, err := RenderTable(
		[]map[string]string{{"check": "凭据", "detail": "AK 和 SK 存储在配置文件中；请保护该文件或改用环境变量"}},
		[]Column{{Key: "check", Label: "检查"}, {Key: "detail", Label: "详情"}},
		TableOptions{Style: "bordered", MaxWidth: 40},
	)
	if err != nil {
		t.Fatalf("RenderTable returned error: %v", err)
	}
	for line := range strings.SplitSeq(strings.TrimSuffix(got, "\n"), "\n") {
		if width := runewidth.StringWidth(line); width > 40 {
			t.Fatalf("rendered line width = %d, want <= 40:\n%s", width, got)
		}
	}
	for _, want := range []string{"AK 和 SK", "存储在配置文件中", "改用环境变量"} {
		if !strings.Contains(got, want) {
			t.Fatalf("wrapped table lost %q:\n%s", want, got)
		}
	}
}

func TestRenderTableMaximumWidthAppliesToEveryStyle(t *testing.T) {
	for _, style := range []string{"bordered", "plain", "compact"} {
		t.Run(style, func(t *testing.T) {
			got, err := RenderTable(
				[]map[string]string{{"name": "cloud-assistant", "detail": "插件元数据有效；版本 0.1.0-beta.1"}},
				[]Column{{Key: "name", Label: "插件"}, {Key: "detail", Label: "详情"}},
				TableOptions{Style: style, MaxWidth: 36},
			)
			if err != nil {
				t.Fatal(err)
			}
			for line := range strings.SplitSeq(strings.TrimSuffix(got, "\n"), "\n") {
				if width := runewidth.StringWidth(line); width > 36 {
					t.Fatalf("%s line width = %d, want <= 36:\n%s", style, width, got)
				}
			}
			if !strings.Contains(got, "0.1.0-beta.1") {
				t.Fatalf("%s table split a version token that fits on one line:\n%s", style, got)
			}
		})
	}
}

// TestRenderTableWrapsProseWithoutSplittingWords reserves 22 cells for the detail column in both width modes.
func TestRenderTableWrapsProseWithoutSplittingWords(t *testing.T) {
	// In wide mode the three dividers and the odd-width first column need one extra cell each.
	maximum := 40 + 4*(runewidth.StringWidth("│")-1)
	got, err := RenderTable(
		[]map[string]string{{"check": "Credentials", "detail": "AK and SK resolve from config; environment variables avoid keeping credentials on disk"}},
		[]Column{{Key: "check", Label: "Check"}, {Key: "detail", Label: "Detail"}},
		TableOptions{Style: "bordered", MaxWidth: maximum},
	)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"config; environment", "variables avoid", "keeping credentials on"} {
		if !strings.Contains(got, want) {
			t.Fatalf("word-aware table missing %q:\n%s", want, got)
		}
	}
}

func TestRenderTableSupportsBorderedStyle(t *testing.T) {
	got, err := RenderTable(
		[]map[string]string{{"name": "华东1", "status": "running"}},
		[]Column{{Key: "name", Label: "资源池名称"}, {Key: "status", Label: "Status"}},
		TableOptions{Style: "bordered"},
	)
	if err != nil {
		t.Fatalf("RenderTable returned error: %v", err)
	}
	for _, want := range []string{"┌", "┬", "│ 资源池名称 ", "├", "└"} {
		if !strings.Contains(got, want) {
			t.Fatalf("bordered table missing %q:\n%s", want, got)
		}
	}
}

func TestRenderTableSupportsPlainStyleAndRejectsBadInputs(t *testing.T) {
	columns := []Column{{Key: "name", Label: "Name"}}
	rows := []map[string]string{{"name": "api"}}

	plain, err := RenderTable(rows, columns, TableOptions{Style: "plain"})
	if err != nil {
		t.Fatalf("RenderTable plain returned error: %v", err)
	}
	if !strings.Contains(plain, "+") || !strings.Contains(plain, "| api  |") {
		t.Fatalf("plain table = %q, want ASCII borders", plain)
	}

	if _, err := RenderTable(rows, columns, TableOptions{Style: "rounded"}); err == nil {
		t.Fatal("RenderTable returned nil error for unsupported style")
	}
	if _, err := RenderTable(rows, columns, TableOptions{Columns: []string{"missing"}}); err == nil {
		t.Fatal("RenderTable returned nil error for unknown selected column")
	}
}

func TestRenderTableHandlesEmptyCellsAndImpossibleWidthLimit(t *testing.T) {
	got, err := RenderTable(
		[]map[string]string{{"empty": ""}},
		[]Column{{Key: "empty", Label: ""}},
		TableOptions{Style: "compact"},
	)
	if err != nil || got != "\n\n" {
		t.Fatalf("empty compact table = %q, %v", got, err)
	}
	got, err = RenderTable(
		[]map[string]string{{"left": "value", "right": "value"}},
		[]Column{{Key: "left", Label: "Left"}, {Key: "right", Label: "Right"}},
		TableOptions{Style: "bordered", MaxWidth: 1},
	)
	if err != nil || got == "" {
		t.Fatalf("impossibly narrow table = %q, %v", got, err)
	}
}

func TestRenderJSONPreservesOriginalPayload(t *testing.T) {
	payload := map[string]any{
		"returnObj": map[string]any{
			"instances": []any{map[string]any{"instanceID": "ins-1"}},
		},
	}

	got, err := RenderJSON(payload)
	if err != nil {
		t.Fatalf("RenderJSON returned error: %v", err)
	}

	var decoded map[string]any
	if err := json.Unmarshal([]byte(got), &decoded); err != nil {
		t.Fatalf("RenderJSON output is not JSON: %v", err)
	}
	if _, ok := decoded["returnObj"]; !ok {
		t.Fatalf("RenderJSON did not preserve returnObj: %s", got)
	}
}

func TestRenderJSONReportsMarshalErrors(t *testing.T) {
	if _, err := RenderJSON(map[string]any{"bad": func() {}}); err == nil {
		t.Fatal("RenderJSON returned nil error for unmarshalable value")
	}
}

func TestFilterRowsUsesStableKeys(t *testing.T) {
	rows := []map[string]string{
		{"instance_id": "ins-1", "status": "running"},
		{"instance_id": "ins-2", "status": "stopped"},
	}

	filtered, err := FilterRows(rows, "status=running")
	if err != nil {
		t.Fatalf("FilterRows returned error: %v", err)
	}
	if len(filtered) != 1 || filtered[0]["instance_id"] != "ins-1" {
		t.Fatalf("filtered rows = %#v, want only ins-1", filtered)
	}

	filtered, err = FilterRows(rows, "status!=running")
	if err != nil {
		t.Fatalf("FilterRows returned error: %v", err)
	}
	if len(filtered) != 1 || filtered[0]["instance_id"] != "ins-2" {
		t.Fatalf("filtered rows = %#v, want only ins-2", filtered)
	}
}

func TestFilterRowsHandlesEmptyAndInvalidExpressions(t *testing.T) {
	rows := []map[string]string{{"instance_id": "ins-1"}}

	unchanged, err := FilterRows(rows, " ")
	if err != nil {
		t.Fatalf("FilterRows empty returned error: %v", err)
	}
	if len(unchanged) != 1 || unchanged[0]["instance_id"] != "ins-1" {
		t.Fatalf("empty filter changed rows: %#v", unchanged)
	}

	for _, expression := range []string{"status", "=running"} {
		if _, err := FilterRows(rows, expression); err == nil {
			t.Fatalf("FilterRows returned nil error for %q", expression)
		}
	}
}

func TestResolveFilterExpressionAcceptsVisibleLabels(t *testing.T) {
	columns := []Column{{Key: "status", Label: "状态"}, {Key: "name", Label: "名称"}}

	empty, err := ResolveFilterExpression(columns, " ")
	if err != nil {
		t.Fatalf("ResolveFilterExpression empty returned error: %v", err)
	}
	if empty != "" {
		t.Fatalf("resolved empty filter = %q, want empty", empty)
	}

	got, err := ResolveFilterExpression(columns, "状态!=运行中")
	if err != nil {
		t.Fatalf("ResolveFilterExpression returned error: %v", err)
	}
	if got != "status!=运行中" {
		t.Fatalf("resolved filter = %q, want status!=运行中", got)
	}

	for _, expression := range []string{"状态", "=运行中", "缺失=运行中"} {
		if _, err := ResolveFilterExpression(columns, expression); err == nil {
			t.Fatalf("ResolveFilterExpression returned nil error for %q", expression)
		}
	}
}

func TestSortRowsUsesStableKeys(t *testing.T) {
	rows := []map[string]string{
		{"instance_id": "ins-2", "name": "worker"},
		{"instance_id": "ins-1", "name": "api"},
	}

	sorted, err := SortRows(rows, "instance_id")
	if err != nil {
		t.Fatalf("SortRows returned error: %v", err)
	}
	if sorted[0]["instance_id"] != "ins-1" {
		t.Fatalf("ascending sort = %#v", sorted)
	}

	sorted, err = SortRows(rows, "-instance_id")
	if err != nil {
		t.Fatalf("SortRows returned error: %v", err)
	}
	if sorted[0]["instance_id"] != "ins-2" {
		t.Fatalf("descending sort = %#v", sorted)
	}
}

func TestSortRowsHandlesEmptyAndInvalidExpressions(t *testing.T) {
	rows := []map[string]string{{"instance_id": "ins-1"}}

	unchanged, err := SortRows(rows, " ")
	if err != nil {
		t.Fatalf("SortRows empty returned error: %v", err)
	}
	if len(unchanged) != 1 || unchanged[0]["instance_id"] != "ins-1" {
		t.Fatalf("empty sort changed rows: %#v", unchanged)
	}

	if _, err := SortRows(rows, "-"); err == nil {
		t.Fatal("SortRows returned nil error for missing key")
	}
}

func TestResolveSortExpressionAcceptsVisibleLabels(t *testing.T) {
	columns := []Column{{Key: "instance_id", Label: "实例ID"}}

	empty, err := ResolveSortExpression(columns, " ")
	if err != nil {
		t.Fatalf("ResolveSortExpression empty returned error: %v", err)
	}
	if empty != "" {
		t.Fatalf("resolved empty sort = %q, want empty", empty)
	}

	got, err := ResolveSortExpression(columns, "-实例ID")
	if err != nil {
		t.Fatalf("ResolveSortExpression returned error: %v", err)
	}
	if got != "-instance_id" {
		t.Fatalf("resolved sort = %q, want -instance_id", got)
	}

	got, err = ResolveSortExpression(columns, "实例ID")
	if err != nil {
		t.Fatalf("ResolveSortExpression ascending returned error: %v", err)
	}
	if got != "instance_id" {
		t.Fatalf("resolved ascending sort = %q, want instance_id", got)
	}

	for _, expression := range []string{"-", "缺失"} {
		if _, err := ResolveSortExpression(columns, expression); err == nil {
			t.Fatalf("ResolveSortExpression returned nil error for %q", expression)
		}
	}
}

func TestWriteCompactLineHandlesFinalColumnWithoutPadding(t *testing.T) {
	var b strings.Builder
	writeCompactLine(&b, []Column{{Key: "name", Label: "Name"}}, map[string]string{"name": "api"}, []int{8}, false)

	if got := b.String(); got != "api\n" {
		t.Fatalf("compact line = %q, want no trailing padding for final column", got)
	}
}

// TestRenderTableKeepsCombiningMarksOnSeparators checks that a preferred line
// break keeps an accent on the punctuation that it modifies.
func TestRenderTableKeepsCombiningMarksOnSeparators(t *testing.T) {
	const token = "a-\u0301bcdef"
	for _, style := range []string{"compact", "plain", "bordered"} {
		width := 4
		if style != "compact" {
			width += 4
		}
		got, err := RenderTable([]map[string]string{{"x": token}}, []Column{{Key: "x", Label: "X"}}, TableOptions{Style: style, MaxWidth: width})
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(got, "-\u0301") {
			t.Errorf("%s split the accented hyphen across table lines:\n%s", style, got)
		}
	}
}

// TestTableWrapWhitespace checks the continuation after plain or accented spacing.
func TestTableWrapWhitespace(t *testing.T) {
	for _, test := range []struct {
		text string
		want string
	}{
		{"abcd    ", "abcd\n"},
		{"abcd \u0301ef", "abcd\n \u0301ef"},
	} {
		if got := strings.Join(wrapDisplayText(test.text, 4), "\n"); got != test.want {
			t.Errorf("wrapDisplayText(%q, 4) = %q, want %q", test.text, got, test.want)
		}
	}
}

// TestCompoundColumnLabels exercises comma lists and filters with operators in the label or value.
func TestCompoundColumnLabels(t *testing.T) {
	columns := []Column{{"id", "ID"}, {"short", "Area, Zone"}, {"long", "Area, Zone, Name"}, {"state", "=State"}, {"prefix", ",Units"}}
	keys, err := ResolveColumnSelectors(columns, []string{" ID , Area, Zone, Name, ,Units ,, "})
	if err != nil || strings.Join(keys, ",") != "id,long,prefix" {
		t.Errorf("column list = %v, %v", keys, err)
	}
	for expression, want := range map[string]string{"=State!=a=b": "state!=a=b", "id=a=b": "id=a=b"} {
		got, err := ResolveFilterExpression(columns, expression)
		if err != nil || got != want {
			t.Errorf("filter %q = %q, %v; want %q", expression, got, err, want)
		}
	}
}

// TestCompoundLabelsWithAStableKeyPrefix preserves unambiguous labels and existing lists of stable keys.
func TestCompoundLabelsWithAStableKeyPrefix(t *testing.T) {
	columns := []Column{{"id", "ID"}, {"region", "Region"}, {"detail", "id, with detail"}, {"list", "id,region"}}
	for spec, want := range map[string]string{
		"id, with detail,region": "detail,region",
		"id,region":              "id,region",
	} {
		keys, err := ResolveColumnSelectors(columns, []string{spec})
		if err != nil || strings.Join(keys, ",") != want {
			t.Errorf("ResolveColumnSelectors(%q) = %v, %v; want %s", spec, keys, err, want)
		}
	}
}

// TestWideBoxDrawingGlyphs checks border alignment in locales where line drawing uses two cells.
func TestWideBoxDrawingGlyphs(t *testing.T) {
	original := runewidth.DefaultCondition
	t.Cleanup(func() { runewidth.DefaultCondition = original })
	condition := runewidth.NewCondition()
	condition.EastAsianWidth = true
	runewidth.DefaultCondition = condition
	for _, limit := range []int{0, 31, 32, 14} {
		table, err := RenderTable(
			[]map[string]string{{"id": "123", "detail": "华东1 ✅ Test-1234"}},
			[]Column{{Key: "id", Label: "ID"}, {Key: "detail", Label: "Details"}},
			TableOptions{Style: "bordered", MaxWidth: limit},
		)
		if err != nil {
			t.Fatal(err)
		}
		lines := strings.Split(strings.TrimSuffix(table, "\n"), "\n")
		width := runewidth.StringWidth(lines[0])
		for _, line := range lines {
			if got := runewidth.StringWidth(line); got != width || limit > 0 && got > limit {
				t.Fatalf("limit %d, border width %d, line width %d:\n%s", limit, width, got, table)
			}
		}
	}
}
