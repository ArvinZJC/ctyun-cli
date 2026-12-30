/*
 * Copyright (c) 2026 IsArvin.
 * This file is part of ctyun-cli. Please refer to the LICENCE file for licence information.
 */

package plugincheck

import (
	"encoding/json"
	"encoding/xml"
	"path/filepath"
	"slices"
	"testing"

	"github.com/ArvinZJC/ctyun-cli/internal/client"
	"github.com/ArvinZJC/ctyun-cli/internal/plugin"
	"github.com/ArvinZJC/ctyun-cli/internal/version"
)

// TestClassicGatewayActionsMatchRequestExamples checks fixed Action values
// against the captured requests, where sentence punctuation is not part of the token.
func TestClassicGatewayActionsMatchRequestExamples(t *testing.T) {
	context := loadStorageReviewContext(t, "classic-object-storage")
	for _, operation := range context.catalog.Operations {
		if operation.Native != nil {
			continue
		}
		for _, source := range operation.Parameters {
			if source.Name != "Action" {
				continue
			}
			var action string
			if err := json.Unmarshal(source.Example, &action); err != nil || action == "" {
				t.Fatalf("%s has no usable Action example: %s", operation.ID, source.Example)
			}
			command := context.commandParameter(operation.ID, source.Name)
			want := []string{action}
			if !slices.Equal(source.Enum, want) || source.Default != action {
				t.Errorf("%s source Action = %q, default %q, want %q", operation.ID, source.Enum, source.Default, action)
			}
			if !slices.Equal(command.AllowedValues, want) || command.Default != action {
				t.Errorf("%s --action = %q, default %q, want %q", operation.ID, command.AllowedValues, command.Default, action)
			}
		}
	}
}

// TestStorageProjectionsRetainResults verifies sparse and mixed results against promoted metadata.
func TestStorageProjectionsRetainResults(t *testing.T) {
	for _, tc := range []struct {
		product, command, root, contents, key, want string
		count                                       int
	}{
		{"media-storage", "website.show", "WebsiteConfiguration", `<RedirectAllRequestsTo><HostName>example.test</HostName><Protocol>https</Protocol></RedirectAllRequestsTo>`, "redirect_host", "example.test", 1},
		{"classic-object-storage", "account-summary.show", "GetAccountSummaryResponse", `<GetAccountSummaryResult><SummaryMap><entry><key>Users</key><value>392</value></entry><entry><key>Groups</key><value>29</value></entry></SummaryMap></GetAccountSummaryResult>`, "key", "Users", 2},
		{"classic-object-storage", "user.show", "GetUserResponse", `<GetUserResult><User><UserName>untagged</UserName><UserId>7</UserId></User></GetUserResult>`, "user_name", "untagged", 1},
		{"classic-object-storage", "user.create", "CreateUserResponse", `<CreateUserResult><User><UserName>untagged</UserName></User></CreateUserResult>`, "user_name", "untagged", 1},
		{"classic-object-storage", "entities-for-policy.list", "ListEntitiesForPolicyResponse", `<ListEntitiesForPolicyResult><PolicyGroups><member><GroupName>group-only</GroupName></member></PolicyGroups></ListEntitiesForPolicyResult>`, "group_name", "group-only", 1},
		{"classic-object-storage", "multiple-objects.delete", "DeleteResult", `<Error><Key>failed</Key><Code>AccessDenied</Code></Error><Deleted><Key>done</Key></Deleted>`, "code", "AccessDenied", 2},
		{"media-storage", "multiple-objects.delete", "DeleteResult", `<Error><Key>failed</Key><Code>AccessDenied</Code></Error><Deleted><Key>done</Key></Deleted>`, "code", "AccessDenied", 2},
		{"media-storage", "versions.list", "ListVersionsResult", `<DeleteMarker><Key>deleted</Key></DeleteMarker><Version><Key>existing</Key></Version>`, "record_type", "DeleteMarker", 2},
	} {
		t.Run(tc.product+"."+tc.command, func(t *testing.T) {
			bundle, err := plugin.LoadBundle(repoPath(t, filepath.Join("plugins", tc.product)), version.Version)
			if err != nil {
				t.Fatal(err)
			}
			for _, command := range bundle.Commands.Commands {
				if command.ID != tc.product+"."+tc.command {
					continue
				}
				// Retain the captured root and namespace when substituting sparse
				// or mixed results that the published example does not exercise.
				fixture := assertCommandFixtureResponse(t, bundle, command)
				if fixture.XML == nil || fixture.XML.Name.Local != tc.root {
					t.Fatalf("expected an XML response rooted at %s", tc.root)
				}
				data, err := xml.Marshal(struct {
					XMLName  xml.Name
					Contents string `xml:",innerxml"`
				}{XMLName: xml.Name(fixture.XML.Name), Contents: tc.contents})
				if err != nil {
					t.Fatal(err)
				}
				root, err := client.DecodeXML(data)
				if err != nil {
					t.Fatal(err)
				}
				rows, err := client.ProjectXML(root, *bundle.Tables.Tables[command.Table].XML)
				if err != nil || len(rows) != tc.count {
					t.Fatalf("rows %#v, %v", rows, err)
				}
				if rows[0][tc.key] != tc.want {
					t.Fatalf("rows %#v", rows)
				}
				return
			}
			t.Fatal("command missing")
		})
	}
}

// TestStorageHeadFixtureExposesMetadata protects the header-only object inspection contract.
func TestStorageHeadFixtureExposesMetadata(t *testing.T) {
	dir := repoPath(t, "plugins/classic-object-storage")
	bundle, err := plugin.LoadBundle(dir, version.Version)
	if err != nil {
		t.Fatal(err)
	}
	for _, command := range bundle.Commands.Commands {
		if command.ID != "classic-object-storage.object.head" {
			continue
		}
		result := assertCommandFixtureResponse(t, bundle, command)
		headers := result.Payload["headers"].(map[string]any)
		for _, key := range []string{"content_length", "e_tag", "last_modified", "content_type"} {
			if headers[key] == nil || headers[key] == "" {
				t.Errorf("missing %s in %#v", key, headers)
			}
		}
		return
	}
	t.Fatal("command missing")
}
