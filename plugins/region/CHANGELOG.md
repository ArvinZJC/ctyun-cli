# Changelog

## 0.4.0 - 2026-12-25

### Added

- Accept `SSD-genric`, `FAST-SSD` and `XSSD-0` through `XSSD-2` on demand checks. Clarify that `--flavor-id` takes precedence over `--spec-name`.

## 0.3.2 - 2026-09-23

### Changed

- Aligned the five resource-pool query command titles with the current official OpenAPI documentation.

## 0.3.1 - 2026-07-21

### Changed

- Normalized technical spacing in Simplified Chinese table and help labels.
- Kept source-backed command examples free of formatting-only options and generated integer value types for numeric demand inputs.
- Removed the list example that only repeated the visible command path.

## 0.3.0 - 2026-07-11

### Changed

- Declared the Region plugin API scope as all official Region APIs whose URI starts with `/v4/region/`, keeping the curated surface boundary machine-readable in both the OpenAPI catalog evidence and plugin manifest.
- Commands with trailing `{region_id}` can now omit the positional argument when the selected profile supplies `region`.
- Required core range `>=0.2.0 <1.0.0` → `>=0.3.1 <1.0.0` for generated-region and accepted-status validation behaviour.

## 0.2.0 - 2026-07-05

### Added

- Customer resource and quota summary commands from the official resource-pool API documentation.

### Changed

- Expanded product, resource, and quota table coverage with top-level returned objects, keeping default field subsets for easier single-resource scanning.
- Refined single-resource table defaults to concise drilled summary fields and disambiguated resource summary labels such as Cloud Backup (CBR) and Volume Backup (VBS).
- Demand-check metadata now treats only guarded `900` responses with `returnObj.satisfied` as accepted, keeps EIP amount optional, and documents ECS/EBS conditional options in help.
- Promoted metadata quality to `curated`.
- Required core range `>=0.1.0 <1.0.0` → `>=0.2.0 <1.0.0` for the new metadata and output behaviours.

## 0.1.0 - 2026-07-04

### Added

- Region summary and zone-list command metadata.
- Region product-info and demand-check command metadata.
- Additional table columns from the official resource-pool responses.

### Changed

- Promoted metadata quality to `reviewed` and channel to `stable`.

## 0.1.0-alpha.1 - 2026-06-21

### Added

- Region list command metadata.
- Table definitions, localized help text, and offline fixtures.
- Live CTyun API mapping for region queries.
