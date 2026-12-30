/*
 * Copyright (c) 2026 IsArvin.
 * This file is part of ctyun-cli. Please refer to the LICENCE file for licence information.
 */

package openapipipeline

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/ArvinZJC/ctyun-cli/internal/plugin"
	"github.com/ArvinZJC/ctyun-cli/internal/version"
)

// TestPromotionPreservesNumericIdentityChanges prevents adjacent large numeric
// identifiers from being treated as equivalent during artefact promotion.
func TestPromotionPreservesNumericIdentityChanges(t *testing.T) {
	before := []byte(`{"id":9007199254740992}`)
	after := []byte(`{"id":9007199254740993}`)
	if equivalentJSON(before, after) {
		t.Fatal("different numeric identities considered equivalent")
	}
	if !equivalentJSON([]byte(`{"values":[1,1.25]}`), []byte(`{"values":[1.0,125e-2]}`)) {
		t.Fatal("equivalent numeric spellings considered different")
	}
	dir := t.TempDir()
	source, target := filepath.Join(dir, "source.json"), filepath.Join(dir, "target.json")
	if err := os.WriteFile(source, after, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, before, 0600); err != nil {
		t.Fatal(err)
	}
	p := promotion{backup: t.TempDir()}
	if err := p.copyJSONFileIfChanged(source, target); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(target)
	if err != nil || string(got) != string(after) {
		t.Fatalf("got %s: %v", got, err)
	}
}

// TestPromotionChecksDecodedMetadata checks that a retained file loads as the
// reviewed plugin, while ordinary response data keeps equivalent spellings.
func TestPromotionChecksDecodedMetadata(t *testing.T) {
	catalog := loadCatalogFixture(t)
	catalog.Waiters = map[string]CatalogWaiter{"ready": {
		Waiter: plugin.Waiter{
			Commands: []string{"ecs.instance.show"}, Path: "returnObj.instanceStatus",
			Success: "running", MaxAttempts: 3, IntervalSeconds: 1,
		},
		Evidence: "Documented lifecycle",
	}}
	workspace, draft := generateCatalogFixtureBundle(t, catalog)
	reviewed := string(readFileBytes(t, filepath.Join(draft.Dir, "waiters.json")))
	retired := strings.Replace(reviewed, `"ready"`, `"retired"`, 1)
	merged := strings.TrimSuffix(strings.TrimSpace(retired), "}") + "," + strings.TrimPrefix(reviewed, "{")
	fixture := fixturePath(catalog.Operations[0])
	response := string(readFileBytes(t, filepath.Join(draft.Dir, fixture)))
	equivalent := strings.Replace(response, "800", "8e2", 1)
	if equivalent == response {
		t.Fatal("missing numeric status code in response")
	}
	for _, tc := range []struct {
		name, existing string
		preserve       bool
	}{
		{"non-integer spelling", strings.Replace(reviewed, `"max_attempts": 3`, `"max_attempts": 3.0`, 1), false},
		{"merged waiter maps", merged, false},
		{"formatting only", "  " + reviewed, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			target := filepath.Join(t.TempDir(), "ecs")
			path := filepath.Join(target, "waiters.json")
			if tc.existing == reviewed || !equivalentJSON([]byte(tc.existing), []byte(reviewed)) {
				t.Fatal("expected a different spelling of the same generic JSON value")
			}
			if err := writeWorkspaceFile(path, []byte(tc.existing)); err != nil {
				t.Fatal(err)
			}
			if err := writeWorkspaceFile(filepath.Join(target, fixture), []byte(equivalent)); err != nil {
				t.Fatal(err)
			}
			if err := workspace.PromoteDraft("ecs", target); err != nil {
				t.Fatal(err)
			}
			bundle, err := plugin.LoadBundle(target, version.Version)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(bundle.Waiters, draft.Waiters) {
				t.Errorf("promoted waiters differ from the draft: %v", bundle.Waiters)
			}
			if tc.preserve && string(readFileBytes(t, path)) != tc.existing {
				t.Error("rewrote equivalent waiter metadata")
			}
			if string(readFileBytes(t, filepath.Join(target, fixture))) != equivalent {
				t.Error("rewrote equivalent response data")
			}
		})
	}
}

// TestNumericExampleIdentity retains the upstream identity in generated command
// examples rather than rounding it or writing scientific notation.
func TestNumericExampleIdentity(t *testing.T) {
	operation := Operation{Parameters: []Parameter{{Name: "id", Argument: "id"}}, ExampleResponse: json.RawMessage(`{"id":9007199254740993}`)}
	if got := exampleArgumentValues(operation)["id"]; got != "9007199254740993" {
		t.Fatal(got)
	}
}
