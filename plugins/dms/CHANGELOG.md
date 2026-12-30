# Changelog

## Unreleased

### Fixed

- Send the organisation ID and name as multipart form fields in `ctyun dms organization update`. The previous request had a JSON body and no multipart boundary, so a form parser could not read the fields.

## 0.1.0-beta.3 - 2026-12-16

### Fixed

- Restore missing category headings in the changelog.

## 0.1.0-beta.2 - 2026-11-24

### Added

- Expose the documented ID input for the MySQL permission query.

## 0.1.0-beta.1 - 2026-10-10

### Added

- Add 78 commands from the published Data Management Service API catalog, with Chinese and English help, explicit request bindings and response success checks.
- Include 77 captured response fixtures and require confirmation for state-changing operations; mutations are not retried.
- Add 4 bounded waiters using documented terminal states from resource queries with explicit identity bindings.
- Require core `>=0.5.1 <1.0.0` for response contracts, metadata support and independent request bindings.

### Known limitations

- `dms organization instance list`: The published example uses status_code while the explicit schema declares statusCode; preserve the documented statusCode 200 contract without fabricating a matching fixture.

See `openapi-catalogs/dms/coverage.json` for the waiter assessment and upstream evidence limitations.
