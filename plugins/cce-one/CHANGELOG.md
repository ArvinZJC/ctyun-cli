# Changelog

## 0.1.0-beta.3 - 2026-12-16

### Changed

- Use `--fleet-alias` instead of `--fleet-name` when updating a fleet. Clarify the naming rules for clusters and federations.

### Removed

- Remove `--instance-type` from `ctyun cce-one instance unsubscribe`.

## 0.1.0-beta.2 - 2026-11-24

### Changed

- Accept cluster label maps and update fleet, IPv6 and channel inputs.

## 0.1.0-beta.1 - 2026-10-10

### Added

- Add 41 commands from the published CCE One API catalog, with Chinese and English help, explicit request bindings and response success checks.
- Include 39 captured response fixtures and require confirmation for state-changing operations; mutations are not retried.
- Add 6 bounded waiters using documented terminal states from resource detail queries.
- Require core `>=0.5.1 <1.0.0` for response contracts, metadata support and independent request bindings.

### Known limitations

- `cce-one federation kubeconfig temporary show {federation_id}`: No parseable successful JSON response example is published; no success fixture is fabricated.
- `cce-one cluster kubeconfig temporary show {cluster_id}`: No parseable successful JSON response example is published; no success fixture is fabricated.

See `openapi-catalogs/cce-one/coverage.json` for the waiter assessment and upstream evidence limitations.
