# Changelog

## 0.1.0-beta.3 - 2026-12-16

### Changed

- Clarify the host UUID and custom identifier requirements for host group creation. Limit host group types to the two documented values.

## 0.1.0-beta.2 - 2026-11-24

### Added

- Accept the unit code when retrieving download URLs.

## 0.1.0-beta.1 - 2026-10-10

### Added

- Add 171 commands from the published Log Service API catalog, with Chinese and English help, explicit request bindings and response success checks.
- Include 168 captured response fixtures and require confirmation for state-changing operations; mutations are not retried.
- Add 15 bounded waiters using documented terminal states from resource queries with explicit identity bindings.
- Require core `>=0.5.1 <1.0.0` for the declared response contracts and metadata features.

### Known limitations

- `lts log search`: No parseable successful JSON response example is published; no success fixture is fabricated.
- `lts host-group connected-host list`: No parseable successful JSON response example is published; no success fixture is fabricated.
- `lts collection-rule host-group list`: No parseable successful JSON response example is published; no success fixture is fabricated.

See `openapi-catalogs/lts/coverage.json` for the waiter assessment and upstream evidence limitations.
