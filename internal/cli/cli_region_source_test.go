/*
 * Copyright (c) 2026 IsArvin.
 * This file is part of ctyun-cli. Please refer to the LICENCE file for licence information.
 */

package cli

import (
	"io"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ArvinZJC/ctyun-cli/internal/plugin"
)

// TestRegionSourceHelperBranches exercises argument matching, profile requirements and label lookup.
func TestRegionSourceHelperBranches(t *testing.T) {
	bundle := plugin.Bundle{
		Commands: plugin.Commands{Commands: []plugin.Command{
			{ID: "ecs.list", Path: []string{"ecs", "list"}},
			{ID: "region.missing", Path: []string{"missing", "show", "{region_id}"}, Operation: "missing"},
			{ID: "region.zone", Path: []string{"zone", "show", "{region_id}"}, Operation: "v4.zone.show"},
			{
				ID:        "region.show",
				Path:      []string{"region", "show", "{region_id}"},
				Operation: "v4.region.show",
			},
		}},
		APIs: plugin.APIs{Operations: map[string]plugin.Operation{
			"v4.zone.show":   {Query: map[string]string{"zoneID": "$arg.zone_id"}},
			"v4.region.show": {Query: map[string]string{"regionID": "$arg.region_id"}},
		}},
	}

	if _, _, _, ok := findOptionalRegionCommand(bundle, []string{"region", "show", "81f7728662dd11ec810800155d307d5b"}); ok {
		t.Fatal("findOptionalRegionCommand matched when positional region_id was supplied")
	}
	command, args, rest, ok := findOptionalRegionCommand(bundle, []string{"region", "show", "--region", "81f7728662dd11ec810800155d307d5b"})
	if !ok || command.ID != "region.show" || len(args) != 0 || !slices.Equal(rest, []string{"--region", "81f7728662dd11ec810800155d307d5b"}) {
		t.Fatalf("findOptionalRegionCommand = %#v %#v %#v %v", command, args, rest, ok)
	}
	if _, _, ok := pluginPathPrefix([]string{"region", "show"}, []string{"region"}); ok {
		t.Fatal("pluginPathPrefix matched too-short input")
	}
	if _, _, ok := pluginPathPrefix([]string{"region", "show"}, []string{"region", "bad"}); ok {
		t.Fatal("pluginPathPrefix matched mismatched literal")
	}
	prefixArgs, rest, ok := pluginPathPrefix([]string{"region", "{name}"}, []string{"region", "show", "--region", "81f7728662dd11ec810800155d307d5b"})
	if !ok || prefixArgs["name"] != "show" || !slices.Equal(rest, []string{"--region", "81f7728662dd11ec810800155d307d5b"}) {
		t.Fatalf("pluginPathPrefix placeholder = %#v %#v %v", prefixArgs, rest, ok)
	}

	profileOperation := plugin.Operation{Query: map[string]string{"regionID": "$profile.region"}}
	regionParameter := []plugin.Parameter{{Name: "region", Target: "regionID"}}
	if operationMissingProfileRegion(plugin.Operation{}, nil, nil, nil) {
		t.Fatal("operationMissingProfileRegion required region for operation without region source")
	}
	if operationMissingProfileRegion(profileOperation, nil, regionParameter, map[string]string{"region": "81f7728662dd11ec810800155d307d5b"}) {
		t.Fatal("operationMissingProfileRegion ignored region option for profile source")
	}
	argOperation := plugin.Operation{Query: map[string]string{"regionID": "$arg.region_id"}}
	if !operationMissingProfileRegion(argOperation, nil, nil, nil) {
		t.Fatal("operationMissingProfileRegion ignored missing argument and missing option")
	}
	if operationMissingProfileRegion(argOperation, map[string]string{"region_id": "81f7728662dd11ec810800155d307d5b"}, nil, nil) {
		t.Fatal("operationMissingProfileRegion ignored positional region_id")
	}
	if !operationMissingProfileRegion(argOperation, nil, regionParameter, map[string]string{"region": "81f7728662dd11ec810800155d307d5b"}) {
		t.Fatal("operationMissingProfileRegion accepted --region for argument source")
	}
	if got := pluginCommandArgumentDescription(plugin.Bundle{}, plugin.Command{ID: "demo"}, "missing", "en-US"); got != "" {
		t.Fatalf("pluginCommandArgumentDescription empty fallback = %q", got)
	}
	fallbackBundle := plugin.Bundle{Tables: plugin.Tables{Tables: map[string]plugin.Table{
		"current": {Columns: []plugin.TableColumn{{Key: "region_id", Labels: map[string]string{"en-US": "Current Region ID"}}}},
	}}}
	if got := pluginCommandArgumentDescription(fallbackBundle, plugin.Command{ID: "demo", Table: "current"}, "region_id", "en-US"); got != "Current Region ID" {
		t.Fatalf("pluginCommandArgumentDescription command table fallback = %q", got)
	}
	scanBundle := plugin.Bundle{Tables: plugin.Tables{Tables: map[string]plugin.Table{
		"fallback": {Columns: []plugin.TableColumn{{Key: "region_id", Labels: map[string]string{"en-US": "Region ID"}}}},
	}}}
	if got := pluginCommandArgumentDescription(scanBundle, plugin.Command{ID: "demo", Table: "missing"}, "region_id", "en-US"); got != "Region ID" {
		t.Fatalf("pluginCommandArgumentDescription table scan fallback = %q", got)
	}
}

// TestRegionArgumentCommandRejectsRegionOption checks that an option cannot substitute for the region argument.
func TestRegionArgumentCommandRejectsRegionOption(t *testing.T) {
	pluginRoot := t.TempDir()
	writeArgumentRegionOptionBundle(t, filepath.Join(pluginRoot, "region"))

	_, _, _, _, _, err := findPluginCommand([]string{"region", "show", "--region"}, pluginRoot, "en-US")
	if err == nil {
		t.Fatal("findPluginCommand returned nil error for missing --region value")
	}
}

// TestPluginCommandRequiresProfileRegionWhenOperationUsesProfileRegion prevents incomplete requests.
func TestPluginCommandRequiresProfileRegionWhenOperationUsesProfileRegion(t *testing.T) {
	pluginRoot := t.TempDir()
	writeIMSBundleWithoutFixture(t, filepath.Join(pluginRoot, "ims"))
	transport := roundTripFunc(func(*http.Request) (*http.Response, error) {
		t.Fatal("HTTP transport should not be called without profile region")
		return nil, nil
	})

	err := Run(Config{
		Args:          []string{"--lang", "en-US", "ims", "image", "list"},
		Stdout:        io.Discard,
		Stderr:        io.Discard,
		PluginRoot:    pluginRoot,
		HTTPTransport: transport,
		Env: func(key string) string {
			switch key {
			case "CTYUN_AK":
				return "ak-test"
			case "CTYUN_SK":
				return "sk-test"
			default:
				return ""
			}
		},
		Config: []byte(`{
  "active_profile": "default",
  "profiles": {
    "default": {
      "endpoint_url": "https://ctapi.example.test"
    }
  }
}`),
	})
	if err == nil {
		t.Fatal("Run returned nil error for missing profile region")
	}
	requireDiagnosticKey(t, err, "error.missing_profile_region")
}

// TestPluginCommandUsesRegionOptionWhenProfileRegionIsMissing checks an explicit request body override.
func TestPluginCommandUsesRegionOptionWhenProfileRegionIsMissing(t *testing.T) {
	pluginRoot := t.TempDir()
	writeIMSBundleWithoutFixture(t, filepath.Join(pluginRoot, "ims"))
	var seenBody string
	transport := roundTripFunc(func(req *http.Request) (*http.Response, error) {
		data, _ := io.ReadAll(req.Body)
		seenBody = string(data)
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader(`{"returnObj":{"images":[]}}`)),
		}, nil
	})

	err := Run(Config{
		Args:          []string{"--lang", "en-US", "ims", "image", "list", "--region", "100054c0416811e9a6690242ac110002"},
		Stdout:        io.Discard,
		Stderr:        io.Discard,
		PluginRoot:    pluginRoot,
		HTTPTransport: transport,
		Env: func(key string) string {
			switch key {
			case "CTYUN_AK":
				return "ak-test"
			case "CTYUN_SK":
				return "sk-test"
			default:
				return ""
			}
		},
		Config: []byte(`{
  "active_profile": "default",
  "profiles": {
    "default": {
      "endpoint_url": "https://ctapi.example.test"
    }
  }
}`),
	})
	if err != nil {
		t.Fatalf("Run returned error: %v", err)
	}
	if !strings.Contains(seenBody, `"regionID":"100054c0416811e9a6690242ac110002"`) {
		t.Fatalf("request body did not use region option: %s", seenBody)
	}
}

// TestTrailingRegionArgumentFallsBackToProfileRegion checks the query sent when the region is omitted.
func TestTrailingRegionArgumentFallsBackToProfileRegion(t *testing.T) {
	pluginRoot := t.TempDir()
	writeArgumentRegionOptionBundle(t, filepath.Join(pluginRoot, "region"))
	var seenQuery string
	transport := roundTripFunc(func(req *http.Request) (*http.Response, error) {
		seenQuery = req.URL.RawQuery
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader(`{"returnObj":{"regionID":"81f7728662dd11ec810800155d307d5b"}}`)),
		}, nil
	})

	err := Run(Config{
		Args:          []string{"--lang", "en-US", "region", "show"},
		Stdout:        io.Discard,
		Stderr:        io.Discard,
		PluginRoot:    pluginRoot,
		HTTPTransport: transport,
		Env:           regionTestCredentials,
		Config: []byte(`{
  "active_profile": "default",
  "profiles": {
    "default": {
      "endpoint_url": "https://ctapi.example.test",
      "region": "81f7728662dd11ec810800155d307d5b"
    }
  }
}`),
	})
	if err != nil {
		t.Fatalf("Run returned error: %v", err)
	}
	if !strings.Contains(seenQuery, "regionID=81f7728662dd11ec810800155d307d5b") {
		t.Fatalf("request query did not use profile region: %s", seenQuery)
	}
}

// TestTrailingRegionArgumentRejectsRegionOption prevents duplicate sources for the same region.
func TestTrailingRegionArgumentRejectsRegionOption(t *testing.T) {
	pluginRoot := t.TempDir()
	writeArgumentRegionOptionBundle(t, filepath.Join(pluginRoot, "region"))
	transport := roundTripFunc(func(*http.Request) (*http.Response, error) {
		t.Fatal("HTTP transport should not be called when region argument command receives --region")
		return nil, nil
	})

	err := Run(Config{
		Args:          []string{"--lang", "en-US", "region", "show", "--region", "100054c0416811e9a6690242ac110002"},
		Stdout:        io.Discard,
		Stderr:        io.Discard,
		PluginRoot:    pluginRoot,
		HTTPTransport: transport,
		Env:           regionTestCredentials,
		Config: []byte(`{
  "active_profile": "default",
  "profiles": {
    "default": {
      "endpoint_url": "https://ctapi.example.test"
    }
  }
}`),
	})
	if err == nil {
		t.Fatal("Run returned nil error for duplicate region option")
	}
}

// regionTestCredentials provides synthetic API credentials for in-memory transports.
func regionTestCredentials(key string) string {
	switch key {
	case "CTYUN_AK":
		return "ak-test"
	case "CTYUN_SK":
		return "sk-test"
	default:
		return ""
	}
}

// TestProfileRegionDispatch checks which command runs when a trailing region
// can come from the profile but its prefix is also a complete command.
func TestProfileRegionDispatch(t *testing.T) {
	for _, shortFirst := range []bool{false, true} {
		name := "short last"
		if shortFirst {
			name = "short first"
		}
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			dir := filepath.Join(root, "region")
			writeArgumentRegionOptionBundle(t, dir)
			short := `{"id":"all","path":["region","show"],"operation":"list","table":"region.show","parameters":[{"name":"label","target":"label","flag":"label"}]}`
			long := `{"id":"one","path":["region","show","{region_id}"],"operation":"show","table":"region.show","parameters":[{"name":"zone","target":"zone","flag":"zone"}]}`
			commands := []string{long, short}
			if shortFirst {
				slices.Reverse(commands)
			}
			mustWrite(t, filepath.Join(dir, "commands.json"), `{"commands":[`+strings.Join(commands, ",")+`]}`)
			mustWrite(t, filepath.Join(dir, "apis.json"), `{"operations":{
"list":{"method":"GET","path":"/all","query":{"label":"$param.label"}},
"show":{"method":"GET","path":"/one","query":{"regionID":"$arg.region_id","zone":"$param.zone"}}
}}`)
			for _, tc := range []struct {
				args []string
				want string
			}{
				{nil, "/all"},
				{[]string{"--label", "api"}, "/all?label=api"},
				{[]string{"west", "--zone=a"}, "/one?regionID=west&zone=a"},
			} {
				var seen []string
				transport := roundTripFunc(func(req *http.Request) (*http.Response, error) {
					seen = append(seen, req.URL.RequestURI())
					return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"statusCode":800,"returnObj":[]}`))}, nil
				})
				args := append([]string{"region", "show"}, tc.args...)
				err := Run(Config{Args: args, Stdout: io.Discard, Stderr: io.Discard, PluginRoot: root, Env: regionTestCredentials, Config: []byte(`{"profiles":{"demo":{"region":"east"}}}`), HTTPTransport: transport})
				if err != nil || !slices.Equal(seen, []string{tc.want}) {
					t.Errorf("%q sent %q, want %q (%v)", args, seen, tc.want, err)
				}
			}
			for _, tc := range []struct {
				path        []string
				want, other string
			}{
				{[]string{"region", "show"}, "--label", "--zone"},
				{[]string{"region", "show", "west"}, "--zone", "--label"},
			} {
				for _, prefix := range []string{"", "--"} {
					words := completeArgs(append(slices.Clone(tc.path), prefix), root)
					if !slices.Contains(words, tc.want) || slices.Contains(words, tc.other) {
						t.Errorf("complete %q %q = %q", tc.path, prefix, words)
					}
				}
				var out strings.Builder
				err := Run(Config{Args: append([]string{"--lang", "en-GB", "--help"}, tc.path...), PluginRoot: root, Stdout: &out, Stderr: io.Discard})
				if err != nil || !strings.Contains(out.String(), tc.want) || strings.Contains(out.String(), tc.other) || strings.Contains(out.String(), "[{region_id}]") {
					t.Errorf("help for %q = %q (%v)", tc.path, out.String(), err)
				}
			}
		})
	}
}

// TestRegionArgumentUsage checks that help only offers omission when the
// command can actually obtain every required binding from the profile.
func TestRegionArgumentUsage(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "region")
	writeArgumentRegionOptionBundle(t, dir)
	for _, tc := range []struct{ path, query, want string }{
		{"/by-id/{region_id}", "{}", "show {region_id}"},
		{"/by-id/{region_id}", `{"regionID":"$arg.region_id"}`, "show {region_id}"},
		{"/other", "{}", "show {region_id}"},
		{"/by-query", `{"regionID":"$arg.region_id"}`, "show [{region_id}]"},
	} {
		mustWrite(t, filepath.Join(dir, "apis.json"), `{"operations":{"v4.region.show":{"method":"GET","path":"`+tc.path+`","query":`+tc.query+`}}}`)
		var out strings.Builder
		err := Run(Config{Args: []string{"--lang", "en-GB", "region", "show", "--help"}, PluginRoot: root, Stdout: &out, Stderr: io.Discard})
		if err != nil || !strings.Contains(out.String(), "ctyun [global options] region "+tc.want) {
			t.Errorf("%s %s expected %q in %.135q (%v)", tc.path, tc.query, tc.want, out.String(), err)
		}
	}
}

// TestMultipartRegionSelection verifies the actual form field when a profile,
// option or trailing argument supplies the region. Missing input must stop the request.
func TestMultipartRegionSelection(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "region")
	writeArgumentRegionOptionBundle(t, dir)
	for _, tc := range []struct {
		name, source, saved, want string
		args                      []string
		header                    bool
	}{
		{"override", "$profile.region", "east", "west", []string{"--region", "west"}, false},
		{"override alone", "$profile.region", "", "west", []string{"--region=west"}, false},
		{"empty override", "$profile.region", "east", "east", []string{"--region="}, false},
		{"no profile or option", "$profile.region", "", "", nil, false},
		{"argument", "$arg.region_id", "east", "west", []string{"west"}, false},
		{"omitted argument", "$arg.region_id", "east", "east", nil, false},
		{"header and part", "$arg.region_id", "east", "east", nil, true},
		{"no profile or argument", "$arg.region_id", "", "", nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := `"path":["region","submit","{region_id}"]`
			if tc.source == "$profile.region" {
				path = `"path":["region","submit"],"parameters":[{"name":"region","flag":"region","target":"regionID"}]`
			}
			mustWrite(t, filepath.Join(dir, "commands.json"), `{"commands":[{"id":"submit",`+path+`,"operation":"send","table":"region.show"}]}`)
			header := ""
			if tc.header {
				header = `"headers":{"X-Scope":"$arg.region_id"},`
			}
			mustWrite(t, filepath.Join(dir, "apis.json"), `{"operations":{"send":{"method":"POST","path":"/send",`+header+`
"query":{"regionID":"fixed"},"content_type":"multipart/form-data","request":{"encoding":"multipart","parts":[{"name":"regionID","source":"`+tc.source+`"}]}}}}`)
			if tc.source == "$arg.region_id" {
				var out strings.Builder
				err := Run(Config{Args: []string{"--lang", "en-GB", "region", "submit", "--help"}, PluginRoot: root, Stdout: &out, Stderr: io.Discard})
				if err != nil || !strings.Contains(out.String(), "region submit [{region_id}]") {
					t.Errorf("omitted region unavailable in help: %.130q (%v)", out.String(), err)
				}
			}
			var calls int
			transport := roundTripFunc(func(req *http.Request) (*http.Response, error) {
				calls++
				err := req.ParseMultipartForm(1024)
				if closeErr := req.Body.Close(); closeErr != nil || err != nil {
					t.Fatalf("parse: %v, close: %v", err, closeErr)
				}
				if err = req.MultipartForm.RemoveAll(); err != nil {
					t.Fatal(err)
				}
				if got := req.URL.Query().Get("regionID"); got != "fixed" {
					t.Errorf("multipart option changed the query field to %q", got)
				}
				if got := req.PostForm["regionID"]; !slices.Equal(got, []string{tc.want}) || tc.header && req.Header.Get("X-Scope") != tc.want {
					t.Errorf("regionID = %q, X-Scope = %q, want %q", got, req.Header.Get("X-Scope"), tc.want)
				}
				return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"statusCode":800,"returnObj":[]}`))}, nil
			})
			err := Run(Config{
				Args:       append([]string{"--lang", "en-GB", "region", "submit"}, tc.args...),
				Config:     []byte(`{"profiles":{"demo":{"region":"` + tc.saved + `"}}}`),
				PluginRoot: root, Env: regionTestCredentials, HTTPTransport: transport, Stdout: io.Discard, Stderr: io.Discard,
			})
			if tc.want == "" {
				if err == nil || !strings.Contains(err.Error(), "missing_profile_region") || calls != 0 {
					t.Fatalf("missing region made %d requests, error %v", calls, err)
				}
			} else if err != nil || calls != 1 {
				t.Fatalf("made %d requests, error %v", calls, err)
			}
		})
	}
}

// TestRegionHelpBeforeMissingArguments checks that an incomplete sibling
// does not take precedence over an executable command in help.
func TestRegionHelpBeforeMissingArguments(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "region")
	writeArgumentRegionOptionBundle(t, dir)
	mustWrite(t, filepath.Join(dir, "commands.json"), `{"commands":[
{"id":"details","path":["region","show","{id}","{detail}"],"table":"region.show"},
{"id":"overview","path":["region","show","{region_id}"],"operation":"v4.region.show","table":"region.show"}
]}`)
	for _, args := range [][]string{{"region", "show", "--help"}, {"help", "region", "show"}, {"help", "region", "show", "west"}, {"help", "region", "show", "west", "detail"}} {
		var out strings.Builder
		err := Run(Config{Args: append([]string{"--lang", "en-GB"}, args...), PluginRoot: root, Stdout: &out, Stderr: io.Discard})
		want := "region show [{region_id}]"
		if args[len(args)-1] == "detail" {
			want = "region show {id} {detail}"
		}
		if err != nil || !strings.Contains(out.String(), want) {
			t.Errorf("%q wanted %q, got %.136q (%v)", args, want, out.String(), err)
		}
	}
}
