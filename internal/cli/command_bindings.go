/*
 * Copyright (c) 2026 IsArvin.
 * This file is part of ctyun-cli. Please refer to the LICENCE file for licence information.
 */

package cli

import (
	"sort"
	"strings"

	"github.com/ArvinZJC/ctyun-cli/internal/plugin"
)

// multipartRegionBindings exposes region fields to the same checks and overrides
// as ordinary request maps. The encoder still writes parts in declaration order.
func multipartRegionBindings(operation plugin.Operation) map[string]string {
	if operation.Request == nil {
		return nil
	}
	var bindings map[string]string
	for _, part := range operation.Request.Parts {
		if part.Source == "$profile.region" || part.Source == "$arg.region_id" {
			if bindings == nil {
				bindings = make(map[string]string)
			}
			bindings[part.Name] = part.Source
		}
	}
	return bindings
}

// regionBindingLocations keeps fields with the same name in different parts
// of the request separate when resolving the resource pool.
func regionBindingLocations(operation plugin.Operation) [4]map[string]string {
	return [4]map[string]string{operation.Body, operation.Query, operation.Headers, multipartRegionBindings(operation)}
}

// requestLocationParameters maps explicitly bound inputs to their wire fields in
// one request location. Only unbound parameters can use the legacy target
// fallback, so native storage and body inputs cannot overwrite unrelated fields.
func requestLocationParameters(operation plugin.Operation, bindings map[string]string, parameters []plugin.Parameter) []plugin.Parameter {
	bound := map[string]bool{}
	explicit := map[string]bool{}
	bindSource := func(source string) {
		if name, ok := strings.CutPrefix(source, "$param."); ok {
			bound[name] = true
			explicit[name] = true
		}
	}
	for _, fields := range regionBindingLocations(operation) {
		for field, source := range fields {
			bindSource(source)
			if source == "$profile.region" {
				for _, parameter := range parameters {
					if parameter.Target == field {
						bound[parameter.Name] = true
					}
				}
			}
		}
	}
	if native := operation.Native; native != nil {
		bindSource(native.Bucket)
		bindSource(native.Object)
		bindSource(native.ContentType)
		bindSource(native.Metadata)
	}
	if request := operation.Request; request != nil {
		bindSource(request.Document)
		for _, part := range request.Parts {
			bindSource(part.Source)
		}
	}
	keys := make([]string, 0, len(bindings))
	for key := range bindings {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	result := make([]plugin.Parameter, 0, len(parameters))
	for _, parameter := range parameters {
		matched := false
		for _, key := range keys {
			source := bindings[key]
			if source != "$param."+parameter.Name && !(source == "$profile.region" && key == parameter.Target && (!explicit[parameter.Name] || parameter.Name == "region")) {
				continue
			}
			copyParameter := parameter
			copyParameter.Target = key
			result = append(result, copyParameter)
			matched = true
		}
		if matched || bound[parameter.Name] {
			continue
		}
		if source := bindings[parameter.Target]; strings.HasPrefix(source, "$param.") || strings.HasPrefix(source, "$arg.") {
			continue
		}
		result = append(result, parameter)
	}
	return result
}
