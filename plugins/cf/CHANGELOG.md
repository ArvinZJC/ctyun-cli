# Changelog

## Unreleased

Before retrying a change that an earlier version reported as failed, check whether it took effect.

### Added

- Use `--output raw` to write the response body to standard output without reformatting it.

### Fixed

- Recognise `statusCode` 0 as success for all 67 Cloud Function commands. Earlier versions could reject successful responses, interrupt polling or accept a response with a missing status code.

## 0.1.0-beta.6 - 2026-12-16

### Fixed

- Restore missing category headings in the changelog.

## 0.1.0-beta.5 - 2026-11-24

### Added

- Add workflow schedule creation, retrieval, listing, updates and deletion. Support enterprise-project filters and workflow qualifiers, and read execution lists from the current response envelope.

## 0.1.0-beta.4 - 2026-10-10

### Changed

- Raise the required core range `>=0.5.0 <1.0.0` → `>=0.5.1 <1.0.0` so explicit header, query and body bindings remain independent.

## 0.1.0-beta.3 - 2026-09-23

### Added

- Added asynchronous-task success, layer-build completion, execution completion, and trigger enabled/disabled waits, including documented failure outcomes.

### Changed

- Required core range `>=0.4.0 <1.0.0` → `>=0.5.0 <1.0.0` for command-bound waiter metadata.

## 0.1.0-beta.2 - 2026-07-21

### Changed

- Normalized generated technical casing and replaced mixed-language table and help labels with concise source-backed labels.
- Required core range `>=0.3.1 <1.0.0` → `>=0.4.0 <1.0.0` because typed request-body options rely on non-string JSON serialization introduced in core 0.4.0.

## 0.1.0-beta.1 - 2026-07-17

### Added

- Added the initial generated Cloud Function plugin with all 62 first-class-node APIs from the selected public portal revision.
- Added function, version, alias, trigger, reserved-instance, concurrency, layer, asynchronous invocation, custom-domain, workflow, execution, and task-event commands with profile-region overrides and confirmations for state-changing operations.
- Added localized help, typed request inputs, source-backed command examples, official response fixtures, and table metadata for all commands.
- Added normalized source and promoted baseline evidence for reproducible API inventory and provenance checks.
