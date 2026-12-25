# Changelog

## 0.1.0-beta.4 - 2026-12-25

### Fixed

- Require `--replicas` when scaling an application manually.

## 0.1.0-beta.3 - 2026-12-16

### Fixed

- Restore missing category headings in the changelog.

## 0.1.0-beta.2 - 2026-11-24

### Removed

- Remove network name inputs from application creation after their removal from the request contract.

## 0.1.0-beta.1 - 2026-10-10

### Added

- Add 44 commands from the published Cloud Application Engine API catalog, with Chinese and English help, explicit request bindings and response success checks.
- Include 44 captured response fixtures and require confirmation for state-changing operations; mutations are not retried.
- Require core `>=0.5.1 <1.0.0` for response contracts, metadata support and independent request bindings.

See `openapi-catalogs/cae/coverage.json` for the waiter assessment and upstream evidence limitations.
