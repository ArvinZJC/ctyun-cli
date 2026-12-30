/*
 * Copyright (c) 2026 IsArvin.
 * This file is part of ctyun-cli. Please refer to the LICENCE file for licence information.
 */

package openapipipeline

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ArvinZJC/ctyun-cli/internal/plugin"
)

// TestWorkspaceRejectsMisplacedEvidence ensures a valid catalogue copied into
// another product's directory cannot replace that product or its baseline.
func TestWorkspaceRejectsMisplacedEvidence(t *testing.T) {
	workspace := Workspace{Root: t.TempDir()}
	writeCatalogAndGenerateDraft(t, workspace, "ecs", loadCatalogFixture(t))
	if err := os.Rename(workspace.ProductPath("ecs"), workspace.ProductPath("region")); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(workspace.Root, "plugins", "region")
	if err := workspace.PromoteDraft("region", target); err == nil {
		t.Error("promoted an ECS bundle as Region")
	}
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Error("failed promotion wrote a plugin")
	}
	if err := workspace.GenerateDraft("region"); err == nil {
		t.Error("generated a Region draft from ECS evidence")
	}
	if _, err := workspace.readTrackedCatalogs(); err == nil {
		t.Error("accepted a misfiled recommendation owner")
	}
	if err := os.Rename(workspace.ProductPath("region", "source.json"), workspace.ProductPath("region", "baseline.json")); err != nil {
		t.Fatal(err)
	}
	if _, err := workspace.ReadBaseline("region"); err == nil {
		t.Error("accepted an ECS baseline for Region")
	}
}

// TestCatalogueRejectsDuplicateRequestFields protects bindings that would be
// overwritten in an API map or collapsed by HTTP header canonicalisation.
func TestCatalogueRejectsDuplicateRequestFields(t *testing.T) {
	op := loadCatalogFixture(t).Operations[0]
	for _, tc := range []struct {
		first, second, name string
		valid               bool
	}{
		{"body", "body", "route", false},
		{"query", "query", "route", false},
		{"header", "header", "Route", false},
		{"body", "query", "route", true},
		{"query", "query", "Route", true},
	} {
		op.Parameters = []Parameter{
			{Name: "route", Location: tc.first, Type: "string", Constant: "one"},
			{Name: tc.name, Location: tc.second, Type: "string", Constant: "two"},
		}
		if err := op.Validate(); (err == nil) != tc.valid {
			t.Errorf("%s.route and %s.%s: %v", tc.first, tc.second, tc.name, err)
		}
	}
}

// TestHarvestRejectsTrailingData protects the accepted source when an import
// contains concatenated catalogues or a damaged suffix.
func TestHarvestRejectsTrailingData(t *testing.T) {
	workspace := Workspace{Root: t.TempDir()}
	source := workspace.ProductPath("ecs", "source.json")
	original := loadCatalogFixture(t)
	original.Product.SourceRevision = "previous"
	if err := workspace.WriteCatalog(source, original); err != nil {
		t.Fatal(err)
	}
	input := filepath.Join(workspace.Root, "input.json")
	for _, suffix := range []string{"\n{}", "\n!"} {
		if err := os.WriteFile(input, append(catalogFixtureJSON(t), suffix...), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := workspace.HarvestFromFile("ecs", input); err == nil {
			t.Errorf("harvest accepted trailing data %q", suffix)
		}
		stored, err := workspace.ReadSource("ecs")
		if err != nil {
			t.Fatal(err)
		}
		if stored.Product.SourceRevision != "previous" {
			t.Fatalf("invalid import changed stored revision to %q", stored.Product.SourceRevision)
		}
	}
}

// TestReviewRejectsConcatenatedFixture checks the entire file that promotion
// would ship, including data after a valid captured response.
func TestReviewRejectsConcatenatedFixture(t *testing.T) {
	workspace := Workspace{Root: t.TempDir()}
	source := loadCatalogFixture(t)
	writeCatalogAndGenerateDraft(t, workspace, "ecs", source)
	op := source.Operations[0]
	path := workspace.ProductPath("ecs", "draft", fixturePath(op))
	if err := os.WriteFile(path, append(op.ExampleResponse, '\n', '{', '}'), 0o600); err != nil {
		t.Fatal(err)
	}
	report, err := workspace.ReviewDraft("ecs")
	if err != nil {
		t.Fatal(err)
	}
	if report.Ready {
		t.Fatal("review accepted a fixture that cannot be decoded offline")
	}
}

// TestWriteDiffRejectsUnreadableBaseline prevents malformed or unreadable accepted
// evidence from being silently reported as a first-time catalog.
func TestWriteDiffRejectsUnreadableBaseline(t *testing.T) {
	for _, kind := range []string{"malformed", "invalid catalog", "directory"} {
		t.Run(kind, func(t *testing.T) {
			workspace := Workspace{Root: t.TempDir()}
			if err := workspace.WriteCatalog(workspace.ProductPath("ecs", "source.json"), loadCatalogFixture(t)); err != nil {
				t.Fatal(err)
			}
			baseline := workspace.ProductPath("ecs", "baseline.json")
			var err error
			switch kind {
			case "malformed":
				err = os.WriteFile(baseline, []byte(`{broken`), 0o644)
			case "invalid catalog":
				err = os.WriteFile(baseline, []byte(`{}`), 0o644)
			case "directory":
				err = os.Mkdir(baseline, 0o755)
			}
			if err != nil {
				t.Fatal(err)
			}
			if _, err := workspace.WriteDiff("ecs"); err == nil {
				t.Fatal("invalid baseline was reported as missing")
			}
			if _, err := os.Stat(workspace.ProductPath("ecs", "changes.md")); !os.IsNotExist(err) {
				t.Fatal("failed diff wrote a misleading report")
			}
		})
	}
}

// TestTypedBodyCompatibilityOnRegeneration prevents promoted release identity
// from retaining a core floor that cannot preserve JSON scalar request types.
func TestTypedBodyCompatibilityOnRegeneration(t *testing.T) {
	workspace := Workspace{Root: t.TempDir()}
	catalog := typedBodyCatalog(t)
	promoted := buildManifest(catalog)
	promoted.Requires.Ctyun = ">=0.3.1 <1.0.0"
	if err := writeJSON(filepath.Join(workspace.Root, "plugins", "ecs", "plugin.json"), promoted); err != nil {
		t.Fatal(err)
	}
	writeCatalogAndGenerateDraft(t, workspace, "ecs", catalog)
	manifest := readJSONFile[plugin.Manifest](t, workspace.ProductPath("ecs", "draft", "plugin.json"))
	if manifest.Requires.Ctyun != ">=0.4.0 <1.0.0" {
		t.Fatalf("typed body generated with obsolete core constraint %q", manifest.Requires.Ctyun)
	}
}

// TestReviewRejectsObsoleteTypedBodyCompatibility prevents manual draft edits
// from bypassing the minimum core needed for typed JSON body values.
func TestReviewRejectsObsoleteTypedBodyCompatibility(t *testing.T) {
	workspace := Workspace{Root: t.TempDir()}
	writeCatalogAndGenerateDraft(t, workspace, "ecs", typedBodyCatalog(t))
	report, err := workspace.ReviewDraft("ecs")
	if err != nil || !report.Ready {
		t.Fatalf("valid draft failed review: %#v, %v", report, err)
	}
	path := workspace.ProductPath("ecs", "draft", "plugin.json")
	manifest := readJSONFile[plugin.Manifest](t, path)
	manifest.Requires.Ctyun = ">=0.3.1 <1.0.0"
	if err := writeJSON(path, manifest); err != nil {
		t.Fatal(err)
	}
	report, err = workspace.ReviewDraft("ecs")
	if err != nil {
		t.Fatal(err)
	}
	if report.Ready {
		t.Fatal("review accepted typed body with obsolete compatibility")
	}
	if err := workspace.PromoteDraft("ecs", filepath.Join(workspace.Root, "plugins", "ecs")); err == nil {
		t.Fatal("promoted incompatible draft")
	}
}

// typedBodyCatalog isolates typed JSON scalar requirements from newer transport
// and independent request-binding features.
func typedBodyCatalog(t *testing.T) Catalog {
	t.Helper()
	catalog := loadCatalogFixture(t)
	catalog.Operations = catalog.Operations[:1]
	operation := &catalog.Operations[0]
	operation.Parameters = []Parameter{{Name: "pageNo", Location: "body", Type: "integer", CLIName: "page_no", CLIFlag: "page-no", Description: "Page number", Descriptions: map[string]string{"en-US": "Page number", "en-GB": "Page number", "zh-CN": "页码"}}}
	operation.Examples = nil
	operation.RequestExample = nil
	return catalog
}
