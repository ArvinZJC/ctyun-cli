# Changelog

## 0.1.0-beta.2 - 2026-12-25

### Added

- Accept `--root-certificate-id` for standard, PKCS#12 and USB key imports. Support `--enc-certificate` and `--cert-enc-private-key` for SM2 encryption certificates.

## 0.1.0-beta.1 - 2026-10-10

### Added

- Add 82 commands from the published Key Management API catalog, with Chinese and English help, explicit request bindings and response success checks.
- Include 82 captured response fixtures and require confirmation for state-changing operations; mutations are not retried.
- Add one bounded waiter using documented terminal states from resource queries with explicit identity bindings.
- Require core `>=0.5.0 <1.0.0` for response contracts and metadata support.

See `openapi-catalogs/kms/coverage.json` for the waiter assessment and upstream evidence limitations.
