/*
 * Copyright (c) 2026 IsArvin.
 * This file is part of ctyun-cli. Please refer to the LICENCE file for licence information.
 */

package openapipipeline

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"

	"github.com/ArvinZJC/ctyun-cli/internal/plugin"
)

// ReviewReport summarizes draft metadata readiness for promotion.
type ReviewReport struct {
	Product  string   `json:"product"`
	Quality  string   `json:"quality"`
	Ready    bool     `json:"ready"`
	Findings []string `json:"findings"`
	Notes    []string `json:"notes,omitempty"`
}

// ReviewDraft checks generated draft metadata against source evidence.
func (workspace Workspace) ReviewDraft(product string) (ReviewReport, error) {
	source, err := workspace.ReadSource(product)
	if err != nil {
		return ReviewReport{}, err
	}
	return workspace.reviewDraft(product, source)
}

// reviewDraft checks the same source snapshot that promotion will accept.
func (workspace Workspace) reviewDraft(product string, source Catalog) (ReviewReport, error) {
	draftDir := workspace.ProductPath(product, "draft")
	for _, dir := range []string{draftDir, filepath.Join(draftDir, "fixtures"), filepath.Join(draftDir, "i18n")} {
		if err := checkDirectory(dir); err != nil {
			return ReviewReport{}, err
		}
	}
	manifest, err := readDraftJSON[plugin.Manifest](filepath.Join(draftDir, "plugin.json"))
	if err != nil {
		return ReviewReport{}, err
	}
	commands, err := readDraftJSON[plugin.Commands](filepath.Join(draftDir, "commands.json"))
	if err != nil {
		return ReviewReport{}, err
	}
	tables, err := readDraftJSON[plugin.Tables](filepath.Join(draftDir, "tables.json"))
	if err != nil {
		return ReviewReport{}, err
	}
	draftWaiters, err := readDraftJSON[plugin.Waiters](filepath.Join(draftDir, "waiters.json"))
	if err != nil {
		return ReviewReport{}, err
	}
	report := ReviewReport{Product: product, Quality: manifest.Quality, Ready: true}
	draftI18N := make(map[string]map[string]string, 3)
	reviewedFiles := make(map[string]bool, len(source.Operations)+3)
	for _, language := range []string{"en-US", "en-GB", "zh-CN"} {
		name := "i18n/" + language + ".json"
		entries, err := readDraftJSON[map[string]string](filepath.Join(draftDir, name))
		if err != nil {
			return ReviewReport{}, err
		}
		reviewedFiles[name] = true
		draftI18N[language] = entries
		if title, want := entries["name"], source.Product.DisplayName[language]; title != want {
			addReviewFinding(&report, fmt.Sprintf("product display name %s %q does not match source name %q", language, title, want))
		}
	}
	for _, operation := range source.Operations {
		if path := fixturePath(operation); path != "" {
			reviewedFiles[path] = true
		}
	}
	reviewDraftFiles(&report, os.DirFS(draftDir), reviewedFiles)
	catalogs, err := workspace.readTrackedCatalogs()
	if err != nil {
		return ReviewReport{}, err
	}
	reviewExecutionContract(&report, source, draftDir, manifest, commands)
	minimum := generatedCoreMinimum(source)
	if minimumCoreRequirement(manifest.Requires.Ctyun, minimum) != manifest.Requires.Ctyun {
		addReviewFinding(&report, fmt.Sprintf("catalog metadata requires core >=%s", minimum))
	}

	if !reflect.DeepEqual(draftWaiters, buildWaiters(source)) {
		addReviewFinding(&report, "draft waiters do not match reviewed source definitions")
	}
	if manifest.Quality != "generated" && manifest.Quality != "reviewed" && manifest.Quality != "curated" {
		addReviewFinding(&report, fmt.Sprintf("plugin quality %s is unsupported", manifest.Quality))
	}
	if manifest.Quality == "reviewed" || manifest.Quality == "curated" {
		sourceFingerprint := catalogFingerprint(source)
		if manifest.API.SourceFingerprint == "" {
			addReviewFinding(&report, fmt.Sprintf("%s plugin must include source fingerprint %s", manifest.Quality, sourceFingerprint))
		} else if manifest.API.SourceFingerprint != sourceFingerprint {
			addReviewFinding(&report, fmt.Sprintf("%s plugin source fingerprint %s does not match source catalog %s", manifest.Quality, manifest.API.SourceFingerprint, sourceFingerprint))
		}
	}
	if !apiScopeEqual(manifest.API.Scope, source.Product.APIScope) {
		addReviewFinding(&report, "plugin API scope does not match source catalog")
	}
	commandsByOperation := make(map[string]plugin.Command, len(commands.Commands))
	for _, command := range commands.Commands {
		commandsByOperation[command.Operation] = command
	}
	reviewTableLabels(&report, source, commands, tables)
	for _, operation := range source.Operations {
		command, ok := commandsByOperation[operation.ID]
		workspace.reviewOperationRecommendation(&report, catalogs, source, operation, command, draftI18N)
		if !ok {
			addReviewFinding(&report, fmt.Sprintf("operation %s has no command", operation.ID))
			continue
		}
		if operation.Dangerous && command.Dangerous.Confirm == "" {
			addReviewFinding(&report, fmt.Sprintf("operation %s is dangerous but command %s lacks confirmation", operation.ID, command.ID))
		}
		if operation.Response.RowPath != "" && command.Table == "" {
			addReviewFinding(&report, fmt.Sprintf("operation %s has response rows but no table", operation.ID))
		}
		for _, language := range []string{"en-US", "en-GB", "zh-CN"} {
			description := draftI18N[language]["command."+command.ID+".description"]
			if strings.TrimSpace(description) == "" {
				addReviewFinding(&report, fmt.Sprintf("operation %s description %s is missing", operation.ID, language))
			} else if language != "zh-CN" {
				if finding := descriptionQualityFinding(source, operation, command, description); finding != "" {
					addReviewFinding(&report, fmt.Sprintf("operation %s description %s %s", operation.ID, language, finding))
				}
			}
		}
		if len(command.Examples) == 0 && (commandNeedsExample(operation, command) || operationHasSourceCommandExample(operation, command)) {
			addReviewFinding(&report, fmt.Sprintf("command %s has no example", command.ID))
		}
		for _, example := range command.Examples {
			if err := plugin.ValidateCommandExample(command, example); err != nil {
				addReviewFinding(&report, fmt.Sprintf("command %s example is invalid: %v", command.ID, err))
			} else if !commandExampleAddsInformation(example, command) {
				addReviewFinding(&report, fmt.Sprintf("command %s example only repeats the command path", command.ID))
			}
		}
		for _, name := range operationMissingExampleEvidence(operation, command) {
			addReviewFinding(&report, fmt.Sprintf("operation %s required input %s lacks example evidence", operation.ID, name))
		}
		for _, parameter := range operation.Parameters {
			if parameter.Argument != "" && !commandPathHasArgument(command.Path, parameter.Argument) {
				addReviewFinding(&report, fmt.Sprintf("operation %s argument %s is not exposed by command %s", operation.ID, parameter.Argument, command.ID))
			}
		}
	}
	graphReview := analyzeRecommendationGraph(catalogs)
	for _, ambiguity := range graphReview.Ambiguities {
		addReviewFinding(&report, fmt.Sprintf("recommendation source %s has ambiguous targets: %s", ambiguity.Source, strings.Join(ambiguity.Targets, ", ")))
	}
	for _, cycle := range graphReview.Cycles {
		addReviewFinding(&report, fmt.Sprintf("recommendation cycle detected: %s", strings.Join(cycle, " -> ")))
	}
	if err := writeWorkspaceFile(workspace.ProductPath(product, "review.md"), []byte(report.Markdown())); err != nil {
		return ReviewReport{}, err
	}
	return report, nil
}

// reviewDraftFiles checks the subtrees copied in full by promotion. An empty
// fixture directory is valid when no operation has a captured response.
func reviewDraftFiles(report *ReviewReport, draft fs.FS, reviewed map[string]bool) {
	for _, dir := range []string{"fixtures", "i18n"} {
		err := fs.WalkDir(draft, dir, func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if !entry.IsDir() && (!entry.Type().IsRegular() || !reviewed[path]) {
				addReviewFinding(report, fmt.Sprintf("unexpected draft file %q", path))
			}
			return nil
		})
		if err != nil {
			addReviewFinding(report, fmt.Sprintf("cannot inspect draft directory %q: %v", dir, err))
		}
	}
}

// Markdown renders review status for human reviewers.
func (report ReviewReport) Markdown() string {
	status := "ready"
	if !report.Ready {
		status = "blocked"
	}
	var body strings.Builder
	body.WriteString("# OpenAPI Review: ")
	body.WriteString(report.Product)
	body.WriteString("\n\nStatus: ")
	body.WriteString(status)
	body.WriteString("\n\n## Findings\n")
	if len(report.Findings) == 0 {
		body.WriteString("\nNone.\n")
	} else {
		for _, finding := range report.Findings {
			body.WriteString("\n- ")
			body.WriteString(finding)
		}
		body.WriteByte('\n')
	}
	body.WriteString("\n## Notes\n")
	if len(report.Notes) == 0 {
		body.WriteString("\nNone.\n")
	} else {
		for _, note := range report.Notes {
			body.WriteString("\n- ")
			body.WriteString(note)
		}
		body.WriteByte('\n')
	}
	return body.String()
}

// addReviewFinding marks the report blocked and appends one review finding.
func addReviewFinding(report *ReviewReport, finding string) {
	report.Ready = false
	report.Findings = append(report.Findings, finding)
}

// addReviewNote appends non-blocking context without changing review readiness.
func addReviewNote(report *ReviewReport, note string) {
	report.Notes = append(report.Notes, note)
}

// commandPathHasArgument reports whether a command path exposes an argument.
func commandPathHasArgument(path []string, argument string) bool {
	return slices.Contains(path, "{"+argument+"}")
}

// apiScopeEqual reports whether two plugin API scopes declare the same
// operation selection boundary.
func apiScopeEqual(left, right plugin.APIScope) bool {
	if left.Notes != right.Notes {
		return false
	}
	if len(left.IncludeURIPrefixes) != len(right.IncludeURIPrefixes) || len(left.ExcludeURIPrefixes) != len(right.ExcludeURIPrefixes) {
		return false
	}
	for i, prefix := range left.IncludeURIPrefixes {
		if prefix != right.IncludeURIPrefixes[i] {
			return false
		}
	}
	for i, prefix := range left.ExcludeURIPrefixes {
		if prefix != right.ExcludeURIPrefixes[i] {
			return false
		}
	}
	return true
}

// readDraftJSON reads generated draft JSON into a typed metadata value.
func readDraftJSON[T any](path string) (T, error) {
	var value T
	data, err := readPromotionFile(path)
	if err != nil {
		return value, err
	}
	if err := decodeJSON(data, &value); err != nil {
		return value, err
	}
	return value, nil
}
