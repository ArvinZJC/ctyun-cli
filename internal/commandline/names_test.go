/*
 * Copyright (c) 2026 IsArvin.
 * This file is part of ctyun-cli. Please refer to the LICENCE file for licence information.
 */

package commandline

import (
	"slices"
	"strings"
	"testing"
)

// TestGlobalSpellings checks that parsing and completion agree on every alias.
func TestGlobalSpellings(t *testing.T) {
	for i := range GlobalOptions {
		option := &GlobalOptions[i]
		if !strings.HasPrefix(option.Long, "--") || option.Key == "" {
			t.Errorf("invalid global option: %+v", option)
		}
		for _, name := range option.Names() {
			if flag, long := strings.CutPrefix(name, "--"); long && !ReservedFlag(flag) {
				t.Errorf("unreserved global spelling %q", name)
			}
			if GlobalByName[name] != option || IsFixtureOption(name) || name == "--"+Bundled {
				t.Errorf("ambiguous spelling %q for %s", name, option.Long)
			}
		}
	}
	longOnly := GlobalOption{Long: "--test"}
	if !slices.Equal(longOnly.Names(), []string{"--test"}) {
		t.Errorf("unexpected names for a long-only option: %q", longOnly.Names())
	}
}

// TestCoreNames ensures that aliases reserve distinct, non-empty command words.
func TestCoreNames(t *testing.T) {
	for i, name := range CoreNames {
		if name == "" || strings.ContainsAny(name, " |") || slices.Contains(CoreNames[:i], name) {
			t.Errorf("invalid or duplicate command word %q", name)
		}
	}
}

// TestDevelopmentFlags keeps the development spellings unavailable to plugins
// while allowing names specific to the plugin manager.
func TestDevelopmentFlags(t *testing.T) {
	for _, name := range []string{"offline", "fixture", "bundled"} {
		if !ReservedFlag(name) {
			t.Errorf("unreserved development flag %q", name)
		}
	}
	if ReservedFlag("channel") || ReservedFlag("source") {
		t.Fatal("unexpected restriction on product flags")
	}
}
