/*
 * Copyright (c) 2026 IsArvin.
 * This file is part of ctyun-cli. Please refer to the LICENCE file for licence information.
 */

package openapipipeline

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/ArvinZJC/ctyun-cli/internal/plugin"
)

// TestDiffAfterBaselineWrite checks that promotion can omit empty optional
// collections without inventing changes or hiding subsequent evidence.
func TestDiffAfterBaselineWrite(t *testing.T) {
	source := loadCatalogFixture(t)
	source.Waiters = map[string]CatalogWaiter{}
	op := &source.Operations[0]
	op.RequestExample = map[string]json.RawMessage{}
	op.CommandPath = []string{}
	op.ConditionalRequirements = []plugin.ConditionalRequirement{}
	op.Recommendation = &APIRecommendation{
		Notice:        "Use the replacement API.",
		TargetAPI:     APIReference{Method: "GET", Path: "/target"},
		Applicability: map[string]string{},
	}
	op.Response.DefaultColumns = []string{}
	op.Response.AcceptedStatuses = []plugin.AcceptedStatusRule{}

	workspace := Workspace{Root: t.TempDir()}
	product := source.Product.PluginName
	if err := workspace.WriteCatalog(workspace.ProductPath(product, "baseline.json"), source); err != nil {
		t.Fatal(err)
	}
	baseline, err := workspace.ReadBaseline(product)
	if err != nil {
		t.Fatal(err)
	}
	if report := DiffCatalogs(baseline, source); len(report.Changes) != 0 {
		t.Errorf("unchanged catalogue after writing the baseline:\n%s", report.Markdown())
	}
	op.RequestExample["keyword"] = json.RawMessage(`""`)
	for _, report := range []DiffReport{DiffCatalogs(baseline, source), DiffCatalogs(source, baseline)} {
		if len(report.Changes) != 1 || !strings.Contains(report.Changes[0], "captured examples") {
			t.Errorf("expected only the addition or removal of an explicit empty string:\n%s", report.Markdown())
		}
	}
}

// TestDiffPositionalOrder distinguishes a change to implicit argument order
// from a source reordering that leaves an explicit command path intact.
func TestDiffPositionalOrder(t *testing.T) {
	baseline, source := loadCatalogFixture(t), loadCatalogFixture(t)
	first := Parameter{Name: "sourceID", Location: "body", Argument: "source_id", Type: "string", Required: true}
	second := Parameter{Name: "targetID", Location: "body", Argument: "target_id", Type: "string", Required: true}
	before, after := &baseline.Operations[0], &source.Operations[0]
	before.Parameters, after.Parameters = []Parameter{first, second}, []Parameter{second, first}
	before.CommandPath, after.CommandPath = nil, nil
	if report := DiffCatalogs(baseline, source); len(report.Changes) != 1 || !strings.Contains(report.Changes[0], "command path") {
		t.Errorf("changed %v to %v:\n%s", commandPath(baseline, *before), commandPath(source, *after), report.Markdown())
	}
	before.CommandPath = []string{"copy", "{source_id}", "{target_id}"}
	after.CommandPath = before.CommandPath
	if report := DiffCatalogs(baseline, source); len(report.Changes) != 0 {
		t.Errorf("unchanged explicit command path:\n%s", report.Markdown())
	}
}

// TestDiffConditionalRequirement checks for changes within a rule even when
// the number of rules and the required parameters stay the same.
func TestDiffConditionalRequirement(t *testing.T) {
	baseline, source := loadCatalogFixture(t), loadCatalogFixture(t)
	for _, c := range []*Catalog{&baseline, &source} {
		c.Operations[0].ConditionalRequirements = []plugin.ConditionalRequirement{{
			When:     plugin.ParameterCondition{Parameter: "mode", Equals: "custom"},
			Required: []string{"name"},
		}}
	}
	rule := &source.Operations[0].ConditionalRequirements[0]
	rule.AnyOf = []string{}
	if report := DiffCatalogs(baseline, source); len(report.Changes) != 0 {
		t.Fatal(report.Markdown())
	}
	rule.When.Equals = "automatic"
	if report := DiffCatalogs(baseline, source); len(report.Changes) != 1 || !strings.Contains(report.Changes[0], "conditional requirements") {
		t.Fatal(report.Markdown())
	}
}

// TestDiffMaterialMetadataChanges prevents changed runtime or table behavior
// from being reported as an unchanged catalog.
func TestDiffMaterialMetadataChanges(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mutate func(*Catalog)
	}{
		{"defaults", func(c *Catalog) { c.Operations[0].Parameters[1].Default = "demo" }},
		{"enum", func(c *Catalog) { c.Operations[0].Parameters[1].Enum = []string{"one"} }},
		{"pattern", func(c *Catalog) { c.Operations[0].Parameters[1].Pattern = "^one$" }},
		{"binding", func(c *Catalog) { c.Operations[0].Parameters[1].CLIFlag = "other" }},
		{"retry", func(c *Catalog) { c.Operations[0].Retryable = false }},
		{"dangerous", func(c *Catalog) { c.Operations[0].Dangerous = true }},
		{"table defaults", func(c *Catalog) { c.Operations[0].Response.DefaultColumns = []string{"name"} }},
		{"endpoint", func(c *Catalog) { c.Product.EndpointURL = "https://other.example.com" }},
		{"schema", func(c *Catalog) { c.SchemaVersion++ }},
		{"conditional requirements", func(c *Catalog) { c.Operations[0].ConditionalRequirements = []plugin.ConditionalRequirement{{}} }},
		{"command path", func(c *Catalog) { c.Operations[0].CommandPath = []string{"another", "path"} }},
		{"response result", func(c *Catalog) { c.Operations[0].Response.ResultPath = "other" }},
		{"documentation", func(c *Catalog) { c.Operations[0].Title = "Changed upstream title" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			baseline, source := loadCatalogFixture(t), loadCatalogFixture(t)
			tc.mutate(&source)
			if len(DiffCatalogs(baseline, source).Changes) == 0 {
				t.Fatal("material change hidden")
			}
		})
	}
}

// TestEVSSnapshotDefaultColumnDrift checks the previously invisible response
// presentation change without depending on or modifying the live source drift.
func TestEVSSnapshotDefaultColumnDrift(t *testing.T) {
	baseline, source := loadCatalogFixture(t), loadCatalogFixture(t)
	baseline.Product.PluginName, source.Product.PluginName = "evs", "evs"
	baseline.Operations[0].ID, source.Operations[0].ID = "v4.evs.snapshot.list", "v4.evs.snapshot.list"
	baseline.Operations[0].Response.DefaultColumns = []string{"snapshot_id"}
	source.Operations[0].Response.DefaultColumns = []string{"snapshot_id", "status"}
	if got := DiffCatalogs(baseline, source).Markdown(); !strings.Contains(got, "v4.evs.snapshot.list") || !strings.Contains(got, "default columns") {
		t.Fatal(got)
	}
}

// TestDiffVisibleRecommendationGuidance reports changed CLI help mappings
// independently of intentionally ignored upstream prose-only revisions.
func TestDiffVisibleRecommendationGuidance(t *testing.T) {
	for _, change := range []func(*APIRecommendation){
		func(r *APIRecommendation) { r.Applicability = map[string]string{"en-US": "private images"} },
		func(r *APIRecommendation) {
			r.TargetCommand = &plugin.CommandTarget{Plugin: "other", Path: []string{"other", "show"}}
		},
	} {
		baseline, source := loadCatalogFixture(t), loadCatalogFixture(t)
		baseline.Operations[0].Recommendation = &APIRecommendation{Notice: "original", TargetAPI: APIReference{Method: "GET", Path: "/target", DocsURL: "https://example.test/old"}}
		recommendation := *baseline.Operations[0].Recommendation
		source.Operations[0].Recommendation = &recommendation
		change(source.Operations[0].Recommendation)
		report := DiffCatalogs(baseline, source).Markdown()
		if !strings.Contains(report, "visible recommendation guidance changed") {
			t.Fatal(report)
		}
		if strings.Contains(report, "https://example.test") || strings.Contains(report, "different upstream guidance") {
			t.Fatalf("raw evidence in summary: %s", report)
		}
	}
}
