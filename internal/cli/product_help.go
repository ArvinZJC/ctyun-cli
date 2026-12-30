/*
 * Copyright (c) 2026 IsArvin.
 * This file is part of ctyun-cli. Please refer to the LICENCE file for licence information.
 */

package cli

import (
	"fmt"
	"slices"
	"strings"

	"github.com/ArvinZJC/ctyun-cli/internal/plugin"
)

// pluginCommandUsage formats the runtime usage line for one product command.
func pluginCommandUsage(command plugin.Command, binary, optionalRegion bool, language string) string {
	var usage strings.Builder
	usage.WriteString("  ctyun [")
	usage.WriteString(helpText("usage.global", language))
	usage.WriteString("] ")
	path := command.Path
	if optionalRegion {
		path = slices.Clone(path)
		path[len(path)-1] = "[{region_id}]"
	}
	usage.WriteString(strings.Join(path, " "))
	for _, parameter := range command.Parameters {
		usage.WriteByte(' ')
		usage.WriteString(parameterUsageToken(parameter))
	}
	if binary {
		if command.Download {
			return usage.String() + " (--output raw | --output-file <path> [--overwrite])"
		}
		return usage.String() + " --output raw"
	}
	for _, option := range productTransferOptions(command) {
		usage.WriteString(" [--" + option.Name)
		if option.TakesValue {
			usage.WriteString(" <path>")
		}
		usage.WriteString("]")
	}
	return usage.String()
}

// optionalTrailingRegionArgument checks that omitting the region still selects
// this command. Use supplied arguments when a literal sibling could match them.
func optionalTrailingRegionArgument(args []string, bundle plugin.Bundle, command plugin.Command, bundles []plugin.Bundle) bool {
	last := len(command.Path) - 1
	if last < 0 || !isRegionPathPlaceholder(command.Path[last]) {
		return false
	}
	prefix := command.Path[:last]
	if len(args) >= last {
		prefix = args[:last]
	}
	owner, selected, _, _, ok := matchProductCommand(bundles, prefix)
	return ok && owner.Manifest.Name == bundle.Manifest.Name && selected.ID == command.ID
}

// parameterUsageToken formats one product-command option for a usage line.
func parameterUsageToken(parameter plugin.Parameter) string {
	token := parameterOptionToken(parameter)
	if parameter.Required {
		return token
	}
	return "[" + token + "]"
}

// parameterOptionToken formats the visible option name and value placeholder.
func parameterOptionToken(parameter plugin.Parameter) string {
	token := "--" + parameter.Flag
	if placeholder := parameterValuePlaceholder(parameter); placeholder != "" {
		token += " <" + placeholder + ">"
	}
	return token
}

// parameterValuePlaceholder returns a scoped value marker from the command
// declaration without translating machine-oriented JSON syntax.
func parameterValuePlaceholder(parameter plugin.Parameter) string {
	if len(parameter.AllowedValues) > 0 {
		return strings.Join(parameter.AllowedValues, "|")
	}
	if compositeParameterValueType(parameter.ValueType) {
		return "json"
	}
	return "value"
}

// pluginCommandParameterHelpRows returns sorted option rows for a product
// command help page.
func pluginCommandParameterHelpRows(bundle plugin.Bundle, command plugin.Command, language string) []helpRow {
	rows := make([]helpRow, 0, len(command.Parameters))
	for _, parameter := range command.Parameters {
		rows = append(rows, helpRow{
			Name:        parameterOptionToken(parameter),
			Description: parameterHelpDescription(bundle, command, parameter, language),
			SortKey:     parameter.Flag,
		})
	}
	for _, option := range productTransferOptions(command) {
		name := "--" + option.Name
		if option.TakesValue {
			name += " <path>"
		}
		rows = append(rows, helpRow{Name: name, Description: helpText("option."+option.Name, language), SortKey: option.Name})
	}
	sortHelpRows(rows)
	return rows
}

// parameterHelpDescription resolves and annotates a product-command option
// description.
func parameterHelpDescription(bundle plugin.Bundle, command plugin.Command, parameter plugin.Parameter, language string) string {
	description := compactHelpDescription(localizedPluginText(bundle, language, "parameter."+command.ID+"."+parameter.Name+".description", parameter.Description))
	marks := make([]string, 0, 2)
	if parameter.Required {
		marks = append(marks, helpText("required", language))
	}
	if hint := parameterConditionalHint(command, parameter, language); hint != "" {
		marks = append(marks, hint)
	}
	marks = append(marks, helpDeprecationMarks(parameter.Deprecation, language)...)
	if len(marks) > 0 {
		description = strings.TrimSpace(description + " (" + strings.Join(marks, "; ") + ")")
	}
	if hint := parameterValidationHint(parameter, language); hint != "" {
		description = strings.TrimSpace(description + hint)
	}
	return optionHelpDescription(description, parameter.Default, language)
}

// helpDeprecationSentence formats a standalone deprecation help notice.
func helpDeprecationSentence(kindKey string, deprecation *plugin.Deprecation, language string) string {
	parts := []string{helpText(kindKey, language)}
	for _, part := range helpDeprecationMarks(deprecation, language)[1:] {
		parts = append(parts, capitalizeHelpSentencePart(part))
	}
	return helpPageDescription(strings.Join(parts, ". "), language)
}

// capitalizeHelpSentencePart capitalises only an initial lower-case ASCII letter.
func capitalizeHelpSentencePart(part string) string {
	if part == "" || part[0] < 'a' || part[0] > 'z' {
		return part
	}
	return string(part[0]-'a'+'A') + part[1:]
}

// helpDeprecationMarks returns compact help-row markers for deprecated
// metadata.
func helpDeprecationMarks(deprecation *plugin.Deprecation, language string) []string {
	if !deprecation.Active() {
		return nil
	}
	marks := []string{helpText("deprecated.marker", language)}
	if deprecation.Replacement != nil && cliReplacementKind(deprecation.Replacement.Kind) && deprecation.Replacement.Label != "" {
		marks = append(marks, helpf("deprecated.replacement", language, deprecation.Replacement.Label))
	}
	return marks
}

// parameterConditionalHint lists every rule for an option in declaration
// order. Simple selectors can share a value list if the alternatives agree.
func parameterConditionalHint(command plugin.Command, parameter plugin.Parameter, language string) string {
	type selector struct {
		flag, alternatives string
	}
	type group struct {
		index  int
		values []string
	}
	groups := make(map[selector]group)
	var hints []string
	for _, requirement := range command.ConditionalRequirements {
		alternatives := ""
		if !slices.Contains(requirement.Required, parameter.Name) {
			if !slices.Contains(requirement.AnyOf, parameter.Name) {
				continue
			}
			alternatives = conditionalRequirementFlags(command, requirement.AnyOf)
		}
		if requirement.When.Always || len(requirement.When.All) > 0 {
			hint := helpText("required", language)
			if alternatives != "" {
				hint = helpf("conditional.unconditional_any", language, alternatives)
			}
			if !requirement.When.Always {
				hint += helpf("conditional.when", language, parameterConditionDescription(command, requirement.When, language, true))
			}
			hints = append(hints, hint)
			continue
		}
		conditionParameter, ok := commandParameterByName(command, requirement.When.Parameter)
		values := requirement.When.SelectorValues()
		if !ok || len(values) == 0 {
			continue
		}
		key := selector{conditionParameter.Flag, alternatives}
		entry, exists := groups[key]
		if !exists {
			entry.index = len(hints)
			hints = append(hints, "")
		}
		for _, value := range values {
			if !slices.Contains(entry.values, value) {
				entry.values = append(entry.values, value)
			}
		}
		groups[key] = entry
	}
	for key, entry := range groups {
		value := strings.Join(entry.values, "|")
		if key.alternatives == "" {
			hints[entry.index] = helpf("conditional.required", language, key.flag, value)
		} else {
			hints[entry.index] = helpf("conditional.any_of", language, key.alternatives, key.flag, value)
		}
	}
	return strings.Join(hints, "; ")
}

// commandParameterByName returns the parameter metadata with the requested
// stable parameter name.
func commandParameterByName(command plugin.Command, name string) (plugin.Parameter, bool) {
	for _, parameter := range command.Parameters {
		if parameter.Name == name {
			return parameter, true
		}
	}
	return plugin.Parameter{}, false
}

// conditionalRequirementFlags formats the flags that can satisfy an any-of
// conditional requirement.
func conditionalRequirementFlags(command plugin.Command, names []string) string {
	flags := make([]string, 0, len(names))
	for _, name := range names {
		if parameter, ok := commandParameterByName(command, name); ok {
			flags = append(flags, "--"+parameter.Flag)
		}
	}
	return strings.Join(flags, ", ")
}

// pluginCommandArgumentHelpRows returns positional argument help rows in path
// declaration order.
func pluginCommandArgumentHelpRows(bundle plugin.Bundle, command plugin.Command, language string) []helpRow {
	arguments := commandPathArguments(command.Path)
	rows := make([]helpRow, 0, len(arguments))
	for _, argument := range arguments {
		rows = append(rows, helpRow{
			Name:        "{" + argument + "}",
			Description: compactHelpDescription(pluginCommandArgumentDescription(bundle, command, argument, language)),
		})
	}
	return rows
}

// commandPathArguments extracts positional argument names from a command path.
func commandPathArguments(path []string) []string {
	arguments := make([]string, 0)
	for _, segment := range path {
		if argument, ok := commandPathArgumentName(segment); ok {
			arguments = append(arguments, argument)
		}
	}
	return arguments
}

// commandPathArgumentName unwraps one {argument} command path placeholder.
func commandPathArgumentName(segment string) (string, bool) {
	if !strings.HasPrefix(segment, "{") || !strings.HasSuffix(segment, "}") {
		return "", false
	}
	name := strings.TrimSuffix(strings.TrimPrefix(segment, "{"), "}")
	name = strings.TrimSuffix(name, "...")
	return name, name != ""
}

// pluginCommandArgumentDescription resolves a localized argument description,
// then falls back to table labels by stable key.
func pluginCommandArgumentDescription(bundle plugin.Bundle, command plugin.Command, argument, language string) string {
	key := "argument." + command.ID + "." + argument + ".description"
	if description := localizedPluginText(bundle, language, key, ""); description != "" {
		return description
	}
	if table, ok := bundle.Tables.Tables[command.Table]; ok {
		if label := tableColumnLabel(table, argument, language); label != "" {
			return label
		}
	}
	for _, table := range bundle.Tables.Tables {
		if label := tableColumnLabel(table, argument, language); label != "" {
			return label
		}
	}
	return ""
}

// parameterConditionDescription formats nested selectors using visible option
// names and catalog-owned prose for help or runtime diagnostics.
func parameterConditionDescription(command plugin.Command, condition plugin.ParameterCondition, language string, help bool) string {
	text := messageText
	if help {
		text = helpText
	}
	if condition.Always {
		return text("conditional.always", language)
	}
	if len(condition.All) > 0 {
		parts := make([]string, 0, len(condition.All))
		for _, child := range condition.All {
			parts = append(parts, parameterConditionDescription(command, child, language, help))
		}
		return strings.Join(parts, text("conditional.and", language))
	}
	parameter, ok := commandParameterByName(command, condition.Parameter)
	if !ok {
		return ""
	}
	return fmt.Sprintf(text("conditional.selector", language), parameter.Flag, strings.Join(condition.SelectorValues(), "|"))
}

// binaryExample adds a local destination without changing the published API inputs.
func binaryExample(example string, download bool) string {
	fields, err := plugin.ParseCommandExample(example)
	if err != nil {
		return example
	}
	for _, field := range fields {
		name, _, _ := strings.Cut(field, "=")
		if name == "--output-file" || name == "--output" || name == "-o" {
			return example
		}
	}
	if download {
		return example + " --output-file download.bin"
	}
	return example + " --output raw"
}
