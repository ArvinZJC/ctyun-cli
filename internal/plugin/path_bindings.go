/*
 * Copyright (c) 2026 IsArvin.
 * This file is part of ctyun-cli. Please refer to the LICENCE file for licence information.
 */

package plugin

import (
	"slices"
	"strings"

	"github.com/ArvinZJC/ctyun-cli/internal/diagnostic"
)

// commandPaths indexes previously declared paths. The empty key denotes any
// positional argument and cannot be a literal command word.
type commandPaths struct {
	children map[string]*commandPaths
	path     []string
}

// coveringPath finds an earlier declaration that accepts every input to path.
// An earlier argument can match a literal, but an earlier literal cannot
// prevent a later argument from accepting other values.
func (paths *commandPaths) coveringPath(path []string) []string {
	if paths == nil {
		return nil
	}
	if len(path) == 0 {
		return paths.path
	}
	if match := paths.children[path[0]].coveringPath(path[1:]); match != nil {
		return match
	}
	return paths.children[""].coveringPath(path[1:])
}

// add checks equal-length paths in dispatch order, keeping longer commands
// and literal commands followed by a fallback reachable.
func (paths *commandPaths) add(path []string) error {
	if earlier := paths.coveringPath(path); earlier != nil {
		for i, word := range path {
			if isPathPlaceholder(earlier[i]) && !isPathPlaceholder(word) {
				return diagnostic.New("error.command_shadowed_path", strings.Join(path, " "), strings.Join(earlier, " "))
			}
		}
		return diagnostic.New("error.duplicate_command_path", strings.Join(path, " "))
	}
	node := paths
	for _, word := range path {
		if isPathPlaceholder(word) {
			word = ""
		}
		if node.children == nil {
			node.children = make(map[string]*commandPaths)
		}
		if node.children[word] == nil {
			node.children[word] = &commandPaths{}
		}
		node = node.children[word]
	}
	node.path = path
	return nil
}

// validateOperationPathBindings requires every HTTP path placeholder to name
// an argument declared by its command, so no unresolved template can be sent.
func validateOperationPathBindings(command Command, operation Operation) error {
	for segment := range strings.SplitSeq(operation.Path, "/") {
		if !strings.ContainsAny(segment, "{}") {
			continue
		}
		if !strings.HasPrefix(segment, "{") || !validCommandPathSegment(segment) {
			return diagnostic.New("error.operation_invalid_path", strings.Join(command.Path, " "), operation.Path)
		}
		if !slices.Contains(command.Path, segment) {
			return diagnostic.New("error.missing_path_argument", strings.TrimSuffix(strings.TrimPrefix(segment, "{"), "}"))
		}
	}
	return nil
}
