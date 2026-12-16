# Changelog

## 0.1.0-beta.3 - 2026-12-16

### Added

- Show spot pricing, metadata and deletion protection settings in instance tables.

### Fixed

- Read instance details directly from `returnObj`.

## 0.1.0-beta.2 - 2026-11-24

### Added

- Expose host status, flavor, architecture and sorting inputs and host allocation fields.

## 0.1.0-beta.1 - 2026-10-10

### Added

- Add 9 commands from the published Dedicated Cloud (Dedicated Computing) API catalog, with Chinese and English help, explicit request bindings and response success checks.
- Include 9 captured response fixtures and require confirmation for state-changing operations; mutations are not retried.
- Require core `>=0.5.0 <1.0.0` for response contracts and metadata support.

See `openapi-catalogs/dec/coverage.json` for the waiter assessment and upstream evidence limitations.
