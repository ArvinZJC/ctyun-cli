# Changelog

## 0.1.0-beta.3 - 2026-12-16

### Added

- Create, list and delete dedicated spaces.
- Support dedicated pool selection, idle capacity, dataset mounts, storage providers and the image project ID.

### Changed

- Update the queue, specification, storage and development machine tables.

## 0.1.0-beta.2 - 2026-11-24

### Added

- Add development-machine storage updates and SSH configuration for computing jobs.

## 0.1.0-beta.1 - 2026-10-10

### Added

- Add 47 commands from the published Research Assistant API catalog, with Chinese and English help, explicit request bindings and response success checks.
- Include 44 captured response fixtures and require confirmation for state-changing operations; mutations are not retried.
- Add 3 bounded waiters using documented terminal states from resource queries with explicit identity bindings.
- Require core `>=0.5.0 <1.0.0` for response contracts and metadata support.

### Known limitations

- `research-assistant queue create`: The published example omits the statusCode/returnObj envelope required by the response schema; no enclosing success fixture is fabricated.
- `research-assistant resource usage show`: The published example omits the statusCode/returnObj envelope required by the response schema; no enclosing success fixture is fabricated.
- `research-assistant resource instance-quota show`: The published example omits the statusCode/returnObj envelope required by the response schema; no enclosing success fixture is fabricated.

See `openapi-catalogs/research-assistant/coverage.json` for the waiter assessment and upstream evidence limitations.
