# Changelog

## 0.1.0-beta.2 - 2026-12-25

### Added

- Group domains by enterprise project with a comma-separated list of IDs in `--ep-id-list`.

## 0.1.0-beta.1 - 2026-10-10

### Added

- Add 94 commands from the published Web Application Firewall (Native Edition) API catalog, with Chinese and English help, explicit request bindings and response success checks.
- Include 94 captured response fixtures and require confirmation for state-changing operations; mutations are not retried.
- Add 3 bounded waiters using documented terminal states from resource queries with explicit identity bindings.
- Require core `>=0.5.1 <1.0.0` for response contracts, metadata support and independent request bindings.

See `openapi-catalogs/waf/coverage.json` for the waiter assessment and upstream evidence limitations.
