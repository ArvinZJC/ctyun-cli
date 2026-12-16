# Changelog

## 0.1.0-beta.3 - 2026-12-16

### Fixed

- Restore missing category headings in the changelog.

## 0.1.0-beta.2 - 2026-11-24

### Fixed

- Require the documented region code when listing environments.

## 0.1.0-beta.1 - 2026-10-10

### Added

- Add 157 commands from the published Microservice Cloud Application Platform API catalog, with Chinese and English help, explicit request bindings and response success checks.
- Include 157 captured response fixtures and require confirmation for state-changing operations; mutations are not retried.
- Add 2 bounded waiters using documented terminal states from resource queries with explicit identity bindings.
- Require core `>=0.5.1 <1.0.0` for the declared response contracts and metadata features.

See `openapi-catalogs/msap/coverage.json` for the waiter assessment and upstream evidence limitations.
