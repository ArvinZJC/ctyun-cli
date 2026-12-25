# Changelog

## 0.1.0 - 2026-12-25

### Changed

- Move from the beta channel to stable with reviewed plugin metadata.

## 0.1.0-beta.4 - 2026-12-16

### Fixed

- Restore missing category headings in the changelog.

## 0.1.0-beta.3 - 2026-11-24

### Added

- Wait for a network path analysis to finish or report an error on either supported detail query.

## 0.1.0-beta.2 - 2026-10-10

### Changed

- Align documented DNS and state meanings and decode the current destination-port field in traffic-mirror filter results.

### Added

- Add 14 shared network commands for resource tags, log projects and units, delegation roles, and billing conversion or termination, with captured response fixtures and explicit URI scope.
- Document the delegated-product default and distinguish scheduled conversion at expiry from immediate conversion.

## 0.1.0-beta.1 - 2026-09-23

### Added

- Add 193 VPC commands covering networks, subnets, security groups, interfaces, virtual IPs, routing, ACLs, peering, DHCP option sets, prefix lists, flow logs, traffic mirrors, network path analysis, and layer 2 and IP gateways.
- Include captured official examples, Simplified Chinese and English help, typed request inputs, documented conditional requirements, deprecation warnings, mutation confirmation, and eight bounded waiters using documented states and exact resource identities.
- Require core 0.5.0 or later for explicit response contracts, conditional alternatives, and identity-selected waiters.

### Known limitations

- Missing lifecycle evidence and request constraints that depend on undeclared inputs, resource-pool class, or nested mutually exclusive inputs remain recorded in the coverage inventory. Address-allocation exclusivity and batch partial-success behaviour remain documented in command help.
- Preserve original upstream examples alongside recorded punctuation repairs; no response values are invented.
