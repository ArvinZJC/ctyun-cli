/*
 * Copyright (c) 2026 IsArvin.
 * This file is part of ctyun-cli. Please refer to the LICENCE file for licence information.
 */

package plugin

import (
	"path/filepath"
	"testing"
)

// TestSharedRequestFields permits a narrower command to omit an optional
// input while rejecting names unavailable to every command for that operation.
func TestSharedRequestFields(t *testing.T) {
	dir := writeBundle(t, "ecs", ">=0.4.0 <1.0.0")
	mustWrite(t, filepath.Join(dir, "commands.json"), `{"commands":[
		{"id":"all","path":["ecs","all"],"operation":"list","table":"ecs.instance.list"},
		{"id":"filtered","path":["ecs","filtered","{scope}"],"operation":"list","table":"ecs.instance.list","parameters":[{"name":"filter","flag":"server-filter","target":"filter"}]},
		{"id":"other","path":["ecs","other","{id}"],"operation":"other","table":"ecs.instance.list"}
	]}`)
	for _, source := range []string{"$param.filter", "$arg.scope", "$param.typo", "$arg.id"} {
		mustWrite(t, filepath.Join(dir, "apis.json"), `{"operations":{
			"list":{"method":"GET","path":"/test/list","query":{"filter":"`+source+`"}},
			"other":{"method":"GET","path":"/test/other/{id}"}
		}}`)
		_, err := LoadBundle(dir, "0.5.0")
		if (err == nil) != (source == "$param.filter" || source == "$arg.scope") {
			t.Errorf("shared field %q: %v", source, err)
		}
	}
}

// TestLoadBundleRejectsUnboundHTTPPathArguments keeps malformed templates and
// undeclared argument references out of executable plugin bundles.
func TestLoadBundleRejectsUnboundHTTPPathArguments(t *testing.T) {
	for _, path := range []string{"/v4/{missing}", "/v4/{instance_id", "/v4/prefix{instance_id}"} {
		t.Run(path, func(t *testing.T) {
			dir := writeBundle(t, "ecs", ">=0.4.0 <1.0.0")
			mustWrite(t, filepath.Join(dir, "apis.json"), `{"operations":{"show":{"method":"GET","path":"`+path+`"}}}`)
			mustWrite(t, filepath.Join(dir, "commands.json"), `{"commands":[{"id":"show","path":["ecs","show","{instance_id}"],"operation":"show","table":"ecs.instance.list"}]}`)
			// The fixture's table identity is independent of the path contract.
			mustWrite(t, filepath.Join(dir, "tables.json"), `{"tables":{"ecs.instance.list":{"row_path":"returnObj","columns":[{"key":"id","path":"id","labels":{"en-US":"ID","en-GB":"ID","zh-CN":"ID"}}]}}}`)
			if _, err := LoadBundle(dir, "0.5.0"); err == nil {
				t.Fatal("accepted unresolved API path")
			}
		})
	}
	if err := validateOperationPathBindings(Command{Path: []string{"cf", "show", "{function_name}"}}, Operation{Path: "/openapi/v1/functions/{function_name}"}); err != nil {
		t.Fatal(err)
	}
}

// TestRejectAmbiguousCommandBindings prevents one input from overwriting
// another or making a command unreachable during path matching.
func TestRejectAmbiguousCommandBindings(t *testing.T) {
	for _, tc := range []struct{ name, commands, key string }{
		{"repeated argument", `{"id":"move","path":["ecs","move","{id}","{id}"],"table":"ecs.instance.list"}`, "error.command_duplicate_argument"},
		{"repeated parameter", `{"id":"move","path":["ecs","move"],"table":"ecs.instance.list","parameters":[
			{"name":"id","flag":"from-id","target":"source","required":true},
			{"name":"id","flag":"to-id","target":"destination","required":true}]}`, "error.command_duplicate_parameter_name"},
		{"earlier argument captures literal", `{"id":"read","path":["ecs","{pool}","show","{id}"],"table":"ecs.instance.list"},
			{"id":"find","path":["ecs","instance","show","{name}"],"table":"ecs.instance.list"}`, "error.command_shadowed_path"},
		{"same path with renamed arguments", `{"id":"read","path":["ecs","{pool}","show","{id}"],"table":"ecs.instance.list"},
			{"id":"find","path":["ecs","{region}","show","{name}"],"table":"ecs.instance.list"}`, "error.duplicate_command_path"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := writeBundle(t, "ecs", testCompatibleCoreConstraint())
			mustWrite(t, filepath.Join(dir, "commands.json"), `{"commands":[`+tc.commands+`]}`)
			_, err := LoadBundle(dir, testCoreVersion())
			requireDiagnosticKey(t, err, tc.key)
		})
	}
}

// TestReservedCommandSyntax checks that a bundle cannot advertise inputs
// intercepted by the core, including aliases and development switches.
func TestReservedCommandSyntax(t *testing.T) {
	dir := writeBundle(t, "sample", testCompatibleCoreConstraint())
	check := func(t *testing.T, first, flag, key string) {
		t.Helper()
		mustWrite(t, filepath.Join(dir, "commands.json"), `{"commands":[{
			"id":"private.list","path":["`+first+`","list"],"table":"ecs.instance.list",
			"parameters":[{"name":"filter","flag":"`+flag+`","target":"filter"}]
		}]}`)
		_, err := LoadBundle(dir, testCoreVersion())
		if key == "" {
			if err != nil {
				t.Fatalf("%s --%s: %v", first, flag, err)
			}
			return
		}
		requireDiagnosticKey(t, err, key)
	}
	for _, word := range []string{"completion", "config", "doctor", "help", "plugin", "plugins", "update", "upgrade", "version"} {
		t.Run(word, func(t *testing.T) {
			check(t, word, "server-filter", "error.command_reserved_path")
		})
	}
	for _, flag := range []string{"filter", "lang", "language", "yes", "timeout", "output", "help", "offline", "fixture", "bundled"} {
		t.Run("--"+flag, func(t *testing.T) {
			check(t, "sample", flag, "error.command_reserved_option")
		})
	}
	check(t, "sample", "name=value", "error.command_flag_contains_equals")
	for _, flag := range []string{"server-filter", "overwrite", "output-file", "source", "channel"} {
		check(t, "sample", flag, "")
	}
}

// TestReachableCommandPaths preserves a specific command before a fallback,
// longer paths and partially overlapping patterns with distinct invocations.
func TestReachableCommandPaths(t *testing.T) {
	dir := writeBundle(t, "ecs", testCompatibleCoreConstraint())
	mustWrite(t, filepath.Join(dir, "commands.json"), `{"commands":[
		{"id":"list","path":["ecs","list"],"table":"ecs.instance.list"},
		{"id":"pool","path":["ecs","{pool}"],"table":"ecs.instance.list"},
		{"id":"show","path":["ecs","{pool}","show"],"table":"ecs.instance.list"},
		{"id":"instance","path":["ecs","instance","{id}"],"table":"ecs.instance.list"}
	]}`)
	bundle, err := LoadBundle(dir, testCoreVersion())
	if err != nil {
		t.Fatal(err)
	}
	for id, path := range map[string][]string{
		"list":     {"ecs", "list"},
		"pool":     {"ecs", "other"},
		"show":     {"ecs", "other", "show"},
		"instance": {"ecs", "instance", "abc"},
	} {
		command, _, rest, ok := FindCommandPrefixWithArgs(bundle, path)
		if !ok || command.ID != id || len(rest) != 0 {
			t.Errorf("%q selected %q with tail %q, want %q", path, command.ID, rest, id)
		}
	}
}
