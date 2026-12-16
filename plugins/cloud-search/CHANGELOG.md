# Changelog

## 0.1.0-beta.3 - 2026-12-16

### Fixed

- Restore missing category headings in the changelog.

## 0.1.0-beta.2 - 2026-11-24

### Added

- Expose automatic renewal status during instance creation.

## 0.1.0-beta.1 - 2026-10-10

### Added

- Add 7 commands from the published Cloud Search Service API catalog, with Chinese and English help, explicit request bindings and response success checks.
- Include 6 captured response fixtures and require confirmation for state-changing operations; mutations are not retried.
- Require core `>=0.5.0 <1.0.0` for response contracts and metadata support.

### Known limitations

- `cloud-search logstash list`: Published success example contains only the nested page result; response schema documents statusCode 200 and returnObj. No complete wire fixture is fabricated.

See `openapi-catalogs/cloud-search/coverage.json` for the waiter assessment and upstream evidence limitations.
