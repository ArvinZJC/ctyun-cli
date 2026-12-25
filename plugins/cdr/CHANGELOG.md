# Changelog

## 0.1.0 - 2026-12-25

### Changed

- Move from the beta channel to stable with reviewed plugin metadata.

## 0.1.0-beta.5 - 2026-12-16

### Fixed

- Restore missing category headings in the changelog.

## 0.1.0-beta.4 - 2026-11-24

### Fixed

- Send the disaster recovery server detail identifiers as query parameters and read records from the top-level returnObj array.

## 0.1.0-beta.3 - 2026-09-23

### Added

- Added disaster-recovery task completion waits for task details and filtered task listings.

### Changed

- Required core range `>=0.4.0 <1.0.0` → `>=0.5.0 <1.0.0` for command-bound waiter metadata.

## 0.1.0-beta.2 - 2026-07-21

### Changed

- Replaced portal-oriented and mixed-language generated labels with concise source-backed Simplified Chinese table labels.
- Required core range `>=0.3.1 <1.0.0` → `>=0.4.0 <1.0.0` because typed request-body options rely on non-string JSON serialization introduced in core 0.4.0.

## 0.1.0-beta.1 - 2026-07-17

### Added

- Added the initial generated Cloud Disaster Recovery plugin with all 31 first-class-node APIs published by the selected upstream documentation version.
- Covered service activation, protection groups, protected cloud servers, replication and reverse replication, drills, failover, recovery points, tasks, network monitoring, and client lifecycle operations.
- Preserved reviewed source and promoted baseline evidence, typed request inputs, profile-region resolution, official response fixtures, localized help and table metadata, and confirmation for state-changing commands.
