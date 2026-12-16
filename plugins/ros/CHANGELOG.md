# Changelog

## 0.1.0-beta.2 - 2026-12-16

### Added

- Add `ctyun ros template validate` for Base64-encoded ZIP templates and `ctyun ros provider latest-version` to query the latest provider version.

## 0.1.0-beta.1 - 2026-10-10

### Added

- Add 40 commands from the published Resource Orchestration Service API catalog, with Chinese and English help, explicit request bindings and response success checks.
- Include 39 captured response fixtures and require confirmation for state-changing operations; mutations are not retried.
- Add 5 bounded waiters using documented terminal states from resource queries with explicit identity bindings.
- Require core `>=0.5.1 <1.0.0` for response contracts, metadata support and independent request bindings.

### Known limitations

- `ros import changes show`: No parseable successful JSON response example is published; no success fixture is fabricated.

See `openapi-catalogs/ros/coverage.json` for the waiter assessment and upstream evidence limitations.
