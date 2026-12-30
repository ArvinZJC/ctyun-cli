# Changelog

## Unreleased

### Added

- Use `--output raw` with `ctyun rds-sqlserver disk-type list` to write the response body without reformatting it.

### Fixed

- Recognise the documented top-level `statusCode` 200 for disk type queries. Earlier versions could reject a successful response.

## 0.1.0-beta.4 - 2026-12-16

### Fixed

- Restore missing category headings in the changelog.

## 0.1.0-beta.3 - 2026-11-24

### Added

- Expose the instance creation ID input and add labels, time zone, enterprise project and VPC fields to instance listing.

## 0.1.0-beta.2 - 2026-10-10

### Added

- Add confirmed, non-retryable billing-conversion commands for pay-as-you-go and prepaid subscriptions, retaining documented query/header inputs without fabricated offline fixtures.

### Changed

- Raise the required core range `>=0.5.0 <1.0.0` → `>=0.5.1 <1.0.0` so explicit header, query and body bindings remain independent.

## 0.1.0-beta.1 - 2026-09-23

### Added

- Add the SQL Server plugin with 114 commands from the 114 APIs captured in the official first-class SQL Server documentation, covering instances, databases, accounts, backups, recovery, parameters, monitoring, logs, tasks, availability, and order queries.
- Include Simplified Chinese, British English, and American English help, captured response fixtures, and six bounded waiters for instance readiness, backup completion, recovery, object-storage recovery, tasks, and parameter-template application.
- Preserve header-based region resolution, typed request values, policy-specific ordinary recovery prerequisites with the recycle-bin exception, option enums, dangerous-operation confirmation, and explicit success checks for SQL Server's alternative response envelopes.

### Changed

- Require CTyun core 0.5.0 or later for explicit response contracts and identity-selected waiters.

### Known limitations

- The extended event report download follows the documented binary response contract; upstream supplies no response body, so this command has no offline fixture. Live interoperability remains unverified.
- Three malformed upstream JSON examples require recorded syntax repairs. Captured originals, response-shape contradictions, and the exact coverage boundary remain in the tracked OpenAPI catalog evidence.
