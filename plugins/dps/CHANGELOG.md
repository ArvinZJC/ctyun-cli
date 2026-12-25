# Changelog

## 0.1.0-beta.7 - 2026-12-25

### Added

- Select a non-Windows login account with `--username` for creation, rebuilds and password changes. Control deletion of secondary network interfaces from other orders with `--delete-secondary-net` on elastic bare metal instances. Show deletion protection in instance details and lists.

### Fixed

- Read instance metadata from `returnObj.metadata` and check for status code 800. Remove the empty offline response because the published example covers only the metadata field.

## 0.1.0-beta.6 - 2026-12-16

### Fixed

- Restore missing category headings in the changelog.

## 0.1.0-beta.5 - 2026-11-24

### Added

- Add enterprise-project filtering and project IDs to image listing and refresh instance input descriptions.

## 0.1.0-beta.4 - 2026-10-10

### Added

- Added subscription physical-server batch renewal with documented inputs, confirmation, and no automatic retries.

## 0.1.0-beta.3 - 2026-09-23

### Added

- Added batch tag binding/unbinding and recovery of unsubscribed subscription physical servers.
- Added physical super-node stock lookup and subscription physical-server `instance auto-renew show|update` commands from the current official documentation.
- Added running and stopped waits for dedicated physical server details using the documented uppercase states.

### Changed

- Required core range `>=0.4.0 <1.0.0` → `>=0.5.0 <1.0.0` for command-bound waiter metadata.

### Removed

- Removed the eight CPU, memory, disk, and network-interface monitoring commands whose APIs are no longer published in the official inventory.

## 0.1.0-beta.2 - 2026-07-21

### Changed

- Normalized generated technical casing, units, and Simplified Chinese table and help labels against the tracked OpenAPI source.
- Required core range `>=0.3.1 <1.0.0` → `>=0.4.0 <1.0.0` because typed request-body options rely on non-string JSON serialization introduced in core 0.4.0.

## 0.1.0-beta.1 - 2026-07-17

### Added

- Added the initial generated Dedicated Physical Server plugin with all 62 first-class-node APIs from the selected public portal revision.
- Added physical-server, flavour, stock, image, RAID, volume, interface, security-group, monitoring, metadata, billing, operating-system, private-image, and disk-type commands with profile-region overrides and confirmations for state-changing operations.
- Added localized help, typed request inputs, source-backed command examples, official response fixtures, and table metadata for all commands.
- Added normalized source and promoted baseline evidence for reproducible API inventory and provenance checks.
