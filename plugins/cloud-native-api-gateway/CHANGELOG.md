# Changelog

## 0.1.0-beta.3 - 2026-12-16

### Fixed

- Restore missing category headings in the changelog.

## 0.1.0-beta.2 - 2026-11-24

### Changed

- Update the source fingerprint for revised upstream guidance on deleting load balancers and public IPs during instance unsubscription. The command interface is unchanged.

## 0.1.0-beta.1 - 2026-10-10

### Added

- Add 186 commands from the published Cloud Native API Gateway API catalog, with Chinese and English help, explicit request bindings and response success checks.
- Include 186 captured response fixtures and require confirmation for state-changing operations; mutations are not retried.
- Add 13 bounded waiters using documented terminal states from resource queries with explicit identity bindings.
- Require core `>=0.5.1 <1.0.0` for the declared response contracts and metadata features.

See `openapi-catalogs/cloud-native-api-gateway/coverage.json` for the waiter assessment and upstream evidence limitations.
