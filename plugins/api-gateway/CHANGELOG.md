# Changelog

## Unreleased

### Fixed

- Fix `ctyun api-gateway order on-demand create` rejecting JSON objects before sending the request. The command now serialises `--order-detail-json` as a single form field.
- Correct the Chinese JSON examples in option help. Some examples failed local validation or contained invalid JSON in a text field. Where the examples disagree with the parameter tables, the help now explains the fields or identifies the source of the example.
- Fix the example for `ctyun api-gateway security-group rule create` in all languages. It now uses `iptype` for self-operated pools and shows valid values for the IP version and direction.
- Clarify the parameters for stopping desktops, updating NAT gateways and creating SNAT rules. The previous Chinese descriptions referred to different actions.

## 0.1.0-beta.2 - 2026-11-26

### Added

- Add `ctyun api-gateway vm order price` to look up the purchase price of a self-operated VM.

### Changed

- Encode structured order details as JSON in form requests. Update the order options and the fields shown in order and resource results.

### Fixed

- Remove incorrect deprecation markers and warnings from the status and availability-zone columns in `ctyun api-gateway flavor list`. The value `abandon` describes availability.

## 0.1.0-beta.1 - 2026-10-10

### Added

- Add 161 commands from the published API Gateway API catalog, with Chinese and English help, explicit request bindings and response success checks.
- Include 156 captured response fixtures and require confirmation for state-changing operations; mutations are not retried.
- Add 8 bounded waiters using documented terminal states from resource queries with explicit identity bindings.
- Require core `>=0.5.0 <1.0.0` for the declared response contracts and metadata features.

### Known limitations

- `api-gateway order downgrade`: No parseable successful JSON response example is published; no success fixture is fabricated.
- `api-gateway load-balancer listener update`: No parseable successful JSON response example is published; no success fixture is fabricated.
- `api-gateway order on-demand update`: No parseable successful JSON response example is published; no success fixture is fabricated.
- `api-gateway cloud-pc service activate`: No parseable successful JSON response example is published; no success fixture is fabricated.
- `api-gateway project list`: The published response example describes joint-operation projects; the self-operated response schema is retained without fabricating a fixture.

See `openapi-catalogs/api-gateway/coverage.json` for the waiter assessment and upstream evidence limitations.
