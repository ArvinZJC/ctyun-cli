# Changelog

## 0.1.0 - 2026-12-16

### Changed

- Move from the beta channel to stable.
- Restrict bucket and object retention to `COMPLIANCE`. Require `--bypass-governance-retention false` when setting object retention. Update the retention examples and fixture.

## 0.1.0-beta.4 - 2026-11-24

### Changed

- Refresh bucket, replication, retention and multipart upload input guidance.

## 0.1.0-beta.3 - 2026-10-10

### Added

- Added migration rate-limit and consistency-check options, with conditional Global/Period inputs, the documented global rate range, and matching migration detail columns.
- Added the migration history object-list error-line column.

### Changed

- Explain when legacy object-storage credential queries return no keys and direct affected regions to IAM access-key management.
- Updated assessment, migration, and agent help to include North China 2 support.
- Documented Regex and File_list source migration modes, destination prefix constraints, semi-managed rate-limit policies, and the CRC64 fallback; refreshed captured migration details and history responses.

## 0.1.0-beta.2 - 2026-09-23

### Added

- Added service activation, assessment completion, migration completion, and bucket-replication completion waits with documented failure outcomes.

### Changed

- Required core range `>=0.4.0 <1.0.0` → `>=0.5.0 <1.0.0` for command-bound waiter metadata.

## 0.1.0-beta.1 - 2026-07-22

### Added

- Added the initial 106-command ZOS surface across the documented `/v4/oss/` object-storage APIs and `/v4/zms/` assessment, migration, and semi-managed migration-agent APIs.
- Added source-faithful Simplified Chinese, American English, and British English command help and table labels with canonical object-storage technical tokens, typed request inputs, documented finite values, fixed defaults, patterns, cross-field rules, and resource-pool boundaries.
- Added source-backed command examples, official response fixtures, and output tables for every command, including captured ACL alternatives, bucket quotas, cross-region replication, and migration requests.
- Commands read request-scoping `regionID` from the selected profile by default and expose the shared optional `--region` override; source, destination, and target region inputs remain explicit resource fields.
- Added retryability for all 45 GET operations and the three read-only POST operations that generate temporary object links or quote resource-package prices; all 58 state-changing POST operations require confirmation and remain non-retryable.
- Preserved multipart, empty-bucket deletion, object-lock, retention, statistics, replication, role-policy, and ZMS state, quota, agent, and worker prerequisites as localized help without inventing unsupported lifecycle metadata.
- Set the required core range to `>=0.4.0 <1.0.0` so typed request-body options use non-string JSON serialization.

### Changed

- Aligned the Simplified Chinese product name with the official title `对象存储 ZOS` and expanded the English display name to `Zettabyte Object Storage`.
