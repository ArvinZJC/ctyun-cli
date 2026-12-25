# Changelog

## 0.1.0-beta.4 - 2026-12-25

### Added

- Filter events by resource group with `--res-group-id`. Show the first alarm value, contact group scheduling and on-call members, and dashboard view names, monitoring types and recommended units.

### Changed

- Require `--status` when enabling or disabling alarm rules. Clarify resource group selection, voice notifications, site task names and the 31-day notification and 90-day dashboard query limits.

## 0.1.0-beta.3 - 2026-12-16

### Added

- List supported regions, site monitoring events and alarm rules by service dimension.

### Changed

- Use `--task-id` to retrieve probe results and update monitoring tasks. Send the probe task ID in the query and group samples by probe point.
- Update the available probe protocols and intervals, and clarify automatic payment.

## 0.1.0-beta.2 - 2026-11-24

### Added

- Add four v4.2 alarm-rule commands and align existing alarm-rule input requirements and types.

## 0.1.0-beta.1 - 2026-10-10

### Added

- Add 169 commands from the published Cloud Monitoring Service API catalog, with Chinese and English help, explicit request bindings and response success checks.
- Include 169 captured response fixtures and require confirmation for state-changing operations; mutations are not retried.
- Add 11 bounded waiters using documented terminal states from resource queries with explicit identity bindings.
- Require core `>=0.5.1 <1.0.0` for the declared response contracts and metadata features.

See `openapi-catalogs/cm/coverage.json` for the waiter assessment and upstream evidence limitations.

### Fixed

- Remove incorrect option and column deprecation warnings from data subscription offline states.
