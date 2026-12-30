/*
 * Copyright (c) 2026 IsArvin.
 * This file is part of ctyun-cli. Please refer to the LICENCE file for licence information.
 */

// Package commandline declares the names shared by the CLI and plugin validation.
package commandline

import "strings"

// CoreCommands groups built-in commands and their aliases as shown in help.
var CoreCommands = []struct {
	Name string
	Key  string
}{
	{"config", "core.config"},
	{"completion", "core.completion"},
	{"doctor", "core.doctor"},
	{"help", "core.help"},
	{"plugin|plugins", "core.plugin"},
	{"update|upgrade", "core.upgrade"},
	{"version", "core.version"},
}

// CoreNames lists all top-level words handled before product dispatch.
var CoreNames = func() []string {
	var names []string
	for _, command := range CoreCommands {
		names = append(names, strings.Split(command.Name, "|")...)
	}
	return names
}()

// GlobalOption describes one global flag for help and completion output.
type GlobalOption struct {
	Short   string
	Long    string
	Aliases []string
	Value   string
	Key     string
	Default string
}

// GlobalOptions lists the options parsed before command dispatch.
var GlobalOptions = []GlobalOption{
	{Short: "-o", Long: "--output", Value: "table|json", Key: "option.output", Default: "table"},
	{Short: "-c", Long: "--cols", Value: "keys", Key: "option.cols"},
	{Short: "-H", Long: "--no-header", Key: "option.no_header"},
	{Short: "-f", Long: "--filter", Value: "key=value", Key: "option.filter"},
	{Short: "-s", Long: "--sort", Value: "key|-key", Key: "option.sort"},
	{Short: "-l", Long: "--lang", Aliases: []string{"--language"}, Value: "locale", Key: "option.lang"},
	{Short: "-y", Long: "--yes", Key: "option.yes"},
	{Short: "-w", Long: "--wait", Value: "waiter", Key: "option.wait"},
	{Short: "-t", Long: "--table", Value: "bordered|compact|plain", Key: "option.table", Default: "bordered"},
	{Short: "-T", Long: "--timeout", Value: "seconds", Key: "option.timeout"},
	{Short: "-C", Long: "--config", Value: "path", Key: "option.config"},
	{Short: "-P", Long: "--profile", Value: "name", Key: "option.profile"},
	{Short: "-d", Long: "--debug", Key: "option.debug"},
	{Short: "-v", Long: "--version", Key: "option.version"},
	{Short: "-h", Long: "--help", Key: "option.help"},
}

// Names returns every spelling accepted for this option, starting with its long name.
func (option GlobalOption) Names() []string {
	names := []string{option.Long}
	if option.Short != "" {
		names = append(names, option.Short)
	}
	names = append(names, option.Aliases...)
	return names
}

// GlobalByName maps long names, short names and aliases to their declarations.
var GlobalByName = func() map[string]*GlobalOption {
	byName := make(map[string]*GlobalOption, 2*len(GlobalOptions))
	for i := range GlobalOptions {
		option := &GlobalOptions[i]
		for _, name := range option.Names() {
			byName[name] = option
		}
	}
	return byName
}()

// Bundled is the development-only plugin management flag without leading dashes.
const Bundled = "bundled"

// IsFixtureOption recognises the development switches that select a product fixture.
func IsFixtureOption(arg string) bool {
	return arg == "--offline" || arg == "--fixture"
}

// ReservedFlag reports whether a product flag, written without leading dashes,
// would conflict with a global option or a development switch.
func ReservedFlag(flag string) bool {
	option := "--" + flag
	return GlobalByName[option] != nil || IsFixtureOption(option) || flag == Bundled
}
