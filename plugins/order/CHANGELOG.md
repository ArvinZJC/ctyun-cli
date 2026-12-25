# Changelog

## 0.3.0 - 2026-12-25

### Added

- Expose the success flag on price queries and the discounted price on renewal queries. Document subscription, capacity and bandwidth limits for new orders and upgrades.

### Fixed

- Read resource UUIDs from `returnObj.resourceUUID` while preserving the `resource_uuids` column key.

## 0.2.1 - 2026-12-16

### Changed

- Document the renewal price query limits of 1–36 months or 1–3 years.

## 0.2.0 - 2026-09-23

### Added

- Added optional spot-instance pricing to both current and legacy new-order price commands.
- Added order completion polling with documented failure and cancellation outcomes.

### Changed

- Required core range `>=0.4.0 <1.0.0` → `>=0.5.0 <1.0.0` for command-bound waiter metadata.

## 0.1.1 - 2026-07-21

### Changed

- Required core range `>=0.3.1 <1.0.0` → `>=0.4.0 <1.0.0` because typed request-body options rely on non-string JSON serialization introduced in core 0.4.0.

## 0.1.0 - 2026-07-17

### Added

- Curated seven Order quotation and order-resource lookup commands selected from the official online ECS-section documentation.
- Tracked normalized source and promoted baseline evidence for the selected `/v4/order/`, `/v4/new-order/`, `/v4/renew-order/`, and `/v4/upgrade-order/` API scopes.
- Added localized command help, typed request options, documented response tables, offline fixtures, and profile-region support with command-level overrides.
