# Changelog

## 0.1.0-beta.2 - 2026-12-25

### Changed

- Require an explicit `--contract` choice when resizing a cluster or cancelling its subscription. Send the choice as a JSON boolean for resizing and as a query string for cancellation.

## 0.1.0-beta.1 - 2026-10-10

### Added

- Add 13 commands from the published MapReduce API catalog, with Chinese and English help, explicit request bindings and response success checks.
- Include 13 captured response fixtures and require confirmation for state-changing operations; mutations are not retried.
- Require core `>=0.5.0 <1.0.0` for response contracts and metadata support.

See `openapi-catalogs/emr/coverage.json` for the waiter assessment and upstream evidence limitations.
