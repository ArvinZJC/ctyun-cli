# Changelog

## 0.1.0 - 2026-12-25

### Changed

- Move from the beta channel to stable with reviewed plugin metadata.

## 0.1.0-beta.3 - 2026-09-23

### Added

- Added eleven Application Cloud Server commands for instance listing and details, lifecycle operations, password reset, renewal, web console access, and data-volume creation and deletion.
- Added running and stopped waiters bound to the instance-detail query and based on its documented states.

### Changed

- Required core range `>=0.4.0 <1.0.0` → `>=0.5.0 <1.0.0` for command-bound waiter metadata.

### Removed

- Removed the four legacy Light Cloud Host commands after their APIs disappeared from the current official OpenAPI inventory; the Application Cloud Server command surface remains available.

## 0.1.0-beta.2 - 2026-07-22

### Changed

- Aligned the Simplified Chinese product name with the official title `应用云主机 ACS`.
- Required core range `>=0.3.1 <1.0.0` → `>=0.4.0 <1.0.0` because typed request-body options rely on non-string JSON serialization introduced in core 0.4.0.

## 0.1.0-beta.1 - 2026-07-17

### Added

- Generated eight first-class-node Application Cloud Server commands from the official public OpenAPI records, retaining four legacy Light Cloud Host APIs under `lite-instance` and `lite-flavor` alongside four successor commands under `instance` and `flavor`.
- Tracked normalized `source.json` evidence and a semantically identical promoted `baseline.json` snapshot for the complete `/v4/ecs/lite/` API scope, including the official legacy shutdown and successor mappings.
- Added natural Simplified Chinese, American English, and British English command and option help, typed scalar and structured inputs, and official offline response fixtures.
- Commands that use `regionID` read the selected profile region by default and expose an optional `--region` override.
- Added confirmation requirements for all create, rebuild, and package-upgrade operations while keeping package-list retrieval retryable and omitting unguarded accepted error statuses.
