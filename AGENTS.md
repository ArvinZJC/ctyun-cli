# AGENTS.md

## Repository Architecture

### Names and entry points

- This repo is `ctyun-cli`; the shipped command name is `ctyun`. Use `ctyun-cli` for repository/package context and `ctyun` for command examples, binaries, and help text.
- `cmd/ctyun/main.go` is intentionally tiny. Most behaviour enters through `internal/cli.Run`/`Execute`, which parses global flags, loads config/profile state, resolves language, loads plugin bundles, and dispatches either core commands or metadata-defined product commands.
- Product commands must come from plugin bundle metadata, not hardcoded product branches in `internal/cli/cli.go`. Existing bundles under `plugins/` define `plugin.json`, `commands.json`, `apis.json`, `tables.json`, `waiters.json`, fixtures, and `i18n/*.json`.
- Live API execution flows through `internal/client` and `internal/signing`: command metadata resolves profile values, path args, and flags into request query/body/header fields, then signs with CTyun EOP headers.

### Package ownership

- `internal/output` owns table rendering and raw JSON output.
- `internal/distribution` owns hosted source resolution, index/artefact fetching, checksum verification, signature verification, and shared artefact URL/path safety.
- `internal/registry` owns plugin registry metadata validation and search.
- `internal/plugin/install.go` owns local plugin bundle install safety: safe plugin names, compatibility checks, `.tar.gz` extraction, and traversal/symlink rejection.
- `internal/cli/completion.go` owns shell script generation and the hidden `__complete` resolver.
- `internal/openapipipeline` owns the dev-only OpenAPI catalogue pipeline, and `tools/openapi` is only a repository-local maintenance entrypoint.
- `tools/plugincheck` owns repo-local plugin release verification. Keep real plugin fixture/offline smoke coverage there instead of adding product-specific command tests under `internal/cli`; core CLI tests must use independently constructed synthetic plugin metadata for command-engine, help, and completion behaviour instead of loading or copying shipped product bundles.

## CLI and Command Behaviour

### Parsing and declarations

- Keep command parsing, help usage, option help, applicability, and completion driven by shared command/option declarations rather than parallel command-specific lists. Completion must expose the same applicable options for both an empty token and a partially typed option.
- A valid command group with no child renders that group's help and exits zero.
- At a command boundary, classify an undeclared option-shaped token as generic `unknown option` and an unknown word as generic `unknown command` with the visible command path.
- After a complete leaf, classify an extra positional token as `unexpected argument`, and classify a missing positional token as `missing required argument`.
- Do not add redundant subjects such as `config profile subcommand`, `upgrade option`, `plugin list option`, or `doctor network option`.
- Use `{name}` for positional placeholders and `<name>` for option values.
- When an option has a fixed default value, expose it through the shared option-help metadata/formatter instead of hand-writing default text in individual descriptions.
- When changing core commands, plugin subcommands, global flags, metadata-defined command paths, parameter-allowed values, table column keys, waiters, or supported shells, keep completion behaviour and tests in sync.

### Development-only options

- Development-only options are command-owned rather than global and must use long names only.
- `--offline` and `--fixture` are accepted only after a complete metadata-defined product command path; `--bundled` is accepted only by its supported plugin-management commands.
- Do not add or preserve short aliases such as `-O`.
- Released builds must treat these spellings like ordinary unknown options and must not expose development-option help, completion, or special diagnostics.

### Help shape

- Core and plugin command help should follow one grouped-command shape: a concise sentence description, `Usage`, `Subcommands` when applicable, `Arguments` for positional placeholders, `Command Options` only for options owned by that command, and shared `Global Options`.
- Usage lines should include `[global options]`, show required command options without brackets, and show optional command options in brackets; conditionally required plugin options stay optional in usage and carry the condition in option help.
- Keep command option value placeholders as `<value>` or `<A|B|C>` without repeating the same value set in prose.
- Keep compact command, subcommand, argument, and option list descriptions punctuation-free; render page-leading standalone descriptions as sentences.
- Sort non-positional help rows for stable scanning, but preserve argument order.
- For plugin table selectors, render `Columns` or `Fields` one selector per line and put default markers in a separate right-side description column.
- Do not add flags that only change formatting unless they have a distinct semantic purpose.

## User-Facing Text and Localisation

### Localisation boundaries

- Before adding or changing user-facing CLI text, check the language-support statement in `README.md`/`README-EN.md` for the public localisation scope.
- Use `helpText`/`helpf` only for help pages, help labels, option descriptions, and help-only hints.
- Use `messageText`/`messagef` for runtime warnings, notices, status lines, diagnostics, and error templates.
- Use `commonText` only for shared formatting tokens that are neither help nor runtime copy.
- Lower-level packages that cannot know the active language should return diagnostic message keys and arguments instead of hard-coded English templates.
- Implement covered plugin text through plugin i18n/table metadata, and avoid hard-coded English-only output in runtime paths.
- Do not add new `if language == "zh-CN" { ... } else { ... }` branches for user-facing text; add catalogue entries instead.

### Message and example style

- Keep `internal/cli/messages.go` style category-based: `error.*` entries should be diagnostic fragments without terminal punctuation, standalone warnings/notices/status messages should be sentence style with terminal punctuation, usage strings should keep `Usage:` syntax without a final period, and enum/status tokens should stay compact labels without punctuation.
- In runtime messages, quote dynamic or user-provided values with `%q`, but do not quote static command or option syntax written as guidance.
- Prefer a separate command line or a clear `Run:` lead-in for complete suggested commands.
- In Markdown documentation, wrap commands and options in backticks.
- Do not expose internal command IDs such as `job.info` or `ecs.instance.list` in common-user-facing help, warnings, errors, examples, or runtime diagnostics. Use the visible command path, visible option/argument names, plugin/product names, or a generic "plugin command" subject instead.
- Metadata files, plugin lint diagnostics, tests, and dev-only OpenAPI review output may mention command or operation IDs when they are specifically reporting catalogue metadata.
- Treat generated shell completion scripts, command syntax/examples, raw JSON, CTyun OpenAPI request/response fields, checksums, keys, paths, and other machine-oriented data as data rather than prose; do not translate those values.
- Table-control selector values inside user-facing examples are the exception: render declared table keys as visible localised column labels when help output can resolve the command table.
- Translate the surrounding help, status, warning, diagnostic, and error prose that explains machine-oriented values.

## Output and Tables

- The shared renderer owns Unicode terminal-cell width arithmetic and word-aware wrapping for every table style.
- Table definitions use stable column keys such as `instance_id` or `region_id`, while user-facing table controls (`--cols`, `--filter`, `--sort`) should accept visible localised column labels as well as stable keys.
- Column selection, filtering, and sorting should operate on what table users see; when row values are localised for display, filter and sort against those localised values.
- Never treat raw CTyun OpenAPI field names as table-control names unless they are also declared table keys.
- All user-facing CLI table call sites must go through `internal/cli.renderTableOutput` so interactive output is constrained to the detected terminal display width while redirected or piped output keeps its natural width.
- Do not add command-specific padding, byte/rune-count display-width calculations, or formatting-only truncation and wrapping.
- Keep shared coverage for Chinese, English, emoji, long prose, common machine-token separators, every table style, and interactive/non-interactive width policy.
- Treat font-fallback or glyph-advance defects isolated to one terminal emulator as renderer defects rather than adding per-command width exceptions.
- `tables.json` defines display row paths and stable column keys. If a command flag maps to a table column target, fixture output is locally filtered the same way the live request is parameterised.

## Plugins and OpenAPI

### Product and manifest conventions

- Keep product coverage within the README scope: customer-side APIs for self-operated pools (first-class nodes). Product-specific Type I/II catalogue labels are separate classifications and must not be used alone to include or exclude an API.
- Choose help and table labels from each operation's documented meaning. Identical API field names can describe different resources; do not reuse another product's label solely because the field name matches.

- Add product coverage by adding/reviewing plugin metadata and tests, not by adding `case "ecs"`-style dispatch. Command paths may use simple words and `{argument}` placeholders.
- `plugin.json` requires `stable|beta|alpha` channels, `generated|reviewed|curated` quality, CTyun version constraints, product metadata, and an HTTPS `api.endpoint_url` when live execution is supported.
- Choose the highest truthful quality level; use the bilingual plugin catalogues in `docs/{en,zh-CN}/catalogue.md` for the public meaning of each quality value.
- Record official product-title style in each OpenAPI catalogue's `product.display_name_policy`: use `descriptive` when the published title has no displayed short token, `abbreviation` with the official token when Chinese ends with that abbreviation and English expands it, and `brand` with the official token when English uses the brand itself. Do not derive a display abbreviation mechanically from the plugin ID.
- Keep all three `product.display_name` locales consistent with that policy. Chinese abbreviation and brand titles end with the official token after a space; English abbreviation titles do not repeat or append the abbreviation.
- In plugin and OpenAPI catalogue metadata, `api.ctyun_product_id` / `product.ctyun_product_id` comes from the CTyun OpenAPI docs `sid` query parameter, while `api.source_revision` / `product.source_revision` comes from `vid` when upstream exposes it. Treat `source_revision` as weak provenance.
- Future generated plugins should start from tracked normalised source catalogues under `openapi-catalogs/<name>/source.json`; promote generated-quality drafts only when `generated` is the truthful release quality, and promote beyond `generated` only when the manifest `source_fingerprint` matches that tracked source evidence.
- OpenAPI-maintained plugins should declare their upstream API selection boundary with `product.api_scope` in `openapi-catalogs/<name>/source.json` and `api.api_scope` in `plugins/<name>/plugin.json`, for example URI prefixes such as `/v4/ecs/` or `/v4/region/`.
- Do not silently generate, review, promote, or release APIs outside the declared scope; if a plugin needs multiple upstream ranges, list each prefix explicitly.

### Catalogue lifecycle and provenance

- Start each upstream review from CTyun's product/service catalogue index. For each service, enumerate every entry returned by `ctapiDocumOut/queryByserviceId/{serviceId}`, fetch its menu, and record its exact upstream label, ID, URL, and operation count. Compare promoted API IDs against the union of the ordinary API entries across all relevant menus, including secondary catalogues and documented cross-product ownership.
- Classify an operation as unlisted only when all relevant menus were retrieved successfully and the operation is absent from their union. Record an unreadable or incomplete menu as unverified. Keep menu absence distinct from deprecation and service availability. Describe portal selector visibility only after checking the portal UI.

- The pipeline works from normalised catalogues under `openapi-catalogs/<name>/`, keeps generated drafts separate from promoted plugin metadata, and advances `baseline.json` when a review-ready draft is promoted, including generated-quality drafts when that is the truthful quality level.
- Track durable evidence (`source.json` and promoted `baseline.json`).
- Validate promoted plugin provenance against `baseline.json`, not a potentially newer `source.json`, because source drift can intentionally await review and promotion.
- Leave reproducible local review outputs (`draft/`, `changes.md`, and `review.md`) ignored and regenerate them when reviewing.
- Keep durable API review evidence and coverage blockers in the machine-readable catalogue records. Summarise shipped changes in the appropriate changelog and keep both language editions of the affected documentation current; do not add a standalone prose API-review report unless explicitly requested.
- Review the runnable draft bundle and compare its API execution contract, command bindings, and manifest provenance against the tracked source before promotion. Drift reports must expose changes to request validation, safety metadata, and response presentation as well as operation paths.
- Do not expose this pipeline as a public `ctyun` command or package OpenAPI catalogue artefacts into core/plugin release outputs.

### Commands, requests, and examples

- `commands.json` binds a command ID/path to an operation, table, optional flags, fixture, docs URL, examples, and dangerous confirmation.
- Product commands use one canonical path; aliases are not part of the metadata model.
- Dangerous commands prompt for confirmation by default; `--yes`/`-y` skips the prompt.
- `apis.json` maps `$profile.region`, `$arg.<name>`, and `$param.<name>` into request fields. Resolve API path placeholders from declared command arguments and escape each substituted value as one URL path segment; reject unresolved placeholders before requests.
- Retrieval operations may set `retryable`; state-changing operations should not unless metadata explicitly opts in.
- Accepted non-800 CTyun status metadata must be guarded by a response path that proves the response still contains useful command result data, such as `returnObj.satisfied`; never use normal error-envelope fields such as `error` or `errorCode` as accepted-status guards.
- Treat API `regionID` as a source-resolved request field, not as a product resource identity, except where the Region plugin itself exposes a resource-pool command.
- Generated plugin commands that map `regionID` from `$profile.region` must expose an optional `--region` command option targeting `regionID`; the local requirement check should fail only when neither profile `region` nor the exposed command input provides it.
- Commands that expose `{region_id}` must not also expose a duplicate `--region` option.
- Region commands may keep trailing `{region_id}` for compatibility and allow profile fallback when that trailing argument is omitted.
- Add localised help text under plugin `i18n/*.json` and table labels under `tables.json`; do not localise CTyun OpenAPI field names or payload values in plugin metadata.
- User-facing plugin examples should come from captured official OpenAPI examples; when an example includes a path placeholder, fill it from captured upstream example data instead of inventing values.
- Omit an example when it only repeats the visible command path, including an unresolved path-placeholder form already shown by Usage.
- Keep an unresolved placeholder only when the example otherwise adds useful arguments, options, structured values, or behaviour not shown by Usage.

### Waiter coverage

- Assess waiter coverage whenever adding or reviewing asynchronous operations or resource lifecycle queries. Add a waiter when a safe retrieval command exposes documented terminal states; record missing state evidence, array-selection needs, or other blockers rather than inventing readiness from a successful API envelope.
- Keep reviewed definitions in catalogue `waiters`, with upstream evidence, explicit command bindings, response paths, terminal values, and bounded polling. Generate `waiters.json` from those declarations and preserve them through review, promotion, and baseline provenance; do not hardcode product-specific inference in the generator.
- Bind waiters only to non-dangerous retrieval commands whose API operations are explicitly retryable. Polling repeats the selected command; it must never resubmit a state-changing operation. Check response shape against captured examples, including nested objects and arrays.
- Cover every documented success/failure outcome relevant to the wait, keep intermediate states pending, and leave unknown states bounded by the polling limit. Do not fabricate a failure state when upstream documents none.
- For collection responses, declare an exact identity selector sourced from an existing scalar command input and require that input before requests. Never select the first row, infer completion from an empty collection, or treat CSV/array inputs as one identity. Preserve numeric identity precision and canonicalise typed inputs; duplicate matches are errors. Use the same response decoding rules for runtime, catalogue review, and fixture checks; compare JSON numbers without rounding distinct identities or treating equivalent numeric spellings as different values.
- Preserve documented state types, case, and meaning per operation: similarly named fields can have different enums, and preparation is not completion. Keep null states pending. Correct inconsistent fixtures only from captured upstream examples, and preserve unrelated source/baseline drift when promoting waiter changes.
- Raise the plugin minimum core requirement when waiter metadata depends on a newer core schema; ensure regeneration and release checks cannot advertise compatibility with cores that silently ignore those fields.
- Keep waiter help, completion, plugin changelogs, and `tools/plugincheck` coverage aligned. Verify real bundle bindings and response paths, plus shared tests for pending, terminal, timeout, and rejection before requests.

### Deprecation and recommendations

- If official online docs still publish an API, command option, or response field but mark it as deprecated, obsolete, or planned for shutdown, keep the corresponding command, parameter, or table column in plugin metadata.
- Record `deprecation` metadata on the operation, command, parameter, or table column so help can mark it and runtime use can warn.
- If deprecation applies only to a documented context that runtime metadata cannot safely distinguish, preserve the exact scope and notice in localised command help instead of marking the whole command deprecated or emitting unconditional warnings. Keep replacement guidance limited to that same context.
- Preserve upstream notices and upstream API replacement hints in metadata when useful, but show replacement guidance to users only when metadata names a CLI-facing command or option replacement.
- Treat upstream API recommendations without deprecation or shutdown wording as recommendation-only guidance, not `deprecation`.
- Preserve the upstream target API identity in tracked OpenAPI catalogue evidence, but generate help metadata only for a verified visible `ctyun` command.
- Recommendation-only guidance is help-only, must resolve against loaded plugins, must not emit runtime warnings or use `warn_deprecated`, and must never fall back to a raw API URI, documentation URL, upstream notice text, or internal operation ID in user-facing output.
- Keep cross-plugin command references soft while loading separately distributed bundles.
- Once a reference is promoted in repository plugin metadata, require `tools/plugincheck` release checks to resolve it to the exact non-deprecated target command and reject recommendation cycles.

## Development and Verification

### Go version policy

- Keep the public Go support policy and current minimum in the development guides in `docs/{en,zh-CN}/development.md`. Use the two release families supported by upstream Go as the default support window, normally selecting the older family's `.0` release as the minimum.
- Raise the minimum when language features, standard-library APIs, dependencies, or a required compiler/runtime fix need a newer version. Prefer maintained dependencies and supported Go releases over preserving compatibility with end-of-life Go versions.
- Treat the `go` directive in `go.mod` as the minimum requirement. A newer local installation alone does not require changing it or adding a `toolchain` directive. Use the latest stable patched toolchain for development and release builds; add a toolchain preference only for a documented project need.
- When reviewing Go or dependency updates, check upstream support status and dependency Go requirements, keep `go.mod`, `go.sum`, both development guides, and the applicable changelog aligned, and state which toolchain versions were actually tested.

### Source changes

- When touching Go code, add or improve Go doc comments for all package-level functions, types, interfaces, variables, constants, and package-level behaviour. Keep comments factual and useful; avoid filler comments on obvious implementation steps.
- When reducing duplication, extract shared behaviour into the package that owns the abstraction and have callers use it directly.
- Avoid one-line proxy functions whose body only forwards to another function; keep a wrapper only when it adds package-specific behaviour, preserves a deliberate public API, or documents an intentional test seam.
- Keep each Go code file, including tests, under 1000 lines. Split helpers, command groups, or package modules before a file crosses that boundary.

### Required verification

- Keep development, debug, test, coverage, plugin-lint, and line-limit commands in the development guides in `docs/{en,zh-CN}/development.md`; do not duplicate those command lists here.
- After every source or test change, run the formatting, `go vet`, source-file line-limit, and coverage checks from the development guides before handoff. Treat all four as required source-change verification steps.
- Follow the build-cache workflow in the development guides for bulk verification, cross-platform builds, or a read-only shared Go cache. Remove task-owned temporary caches after the run.
- For docs-only or config-only changes, run lightweight checks such as `git diff --check` unless the change affects runtime behaviour or developer commands.
- Require 100% statement coverage from the unfiltered Go coverage profile for the current platform. Do not add file or line exclusions or accept rounded percentages that conceal uncovered statements. Exercise meaningful success, failure, cleanup, and process-status behaviour through tests.
- Cross-compilation checks must pass `-o` with an artefact path under a temporary directory created with `mktemp -d`, then clean that directory after the check.
- Do not let `go build` leave `ctyun`, `ctyun.exe`, or other build artefacts in the repository root.

## Documentation, Releases, and Git

### Documentation

- Keep the project scope, installation commands, first query and links by audience in the two root READMEs. Maintain detailed public guidance in paired topic files under `docs/zh-CN/` and `docs/en/`. Write end-user guides for people using the released CLI. Put development-only options, internal metadata, verification commands and release procedures in the contributor guides.
- `README.md` is Simplified Chinese and `README-EN.md` is the English counterpart; keep the README pair and each pair of topic guides semantically in sync. Use relative repository links and include a route to the online guides for readers of packaged READMEs.
- When the user asks for detailed user, developer, or plugin-author documentation, create it under the project-root `docs/` directory unless they specify another tracked path. Do not use ignored planning folders for public docs unless explicitly asked.
- Write prose as natural Markdown paragraphs and list items.
- Do not hard-wrap prose at a fixed column; preserve line breaks only where Markdown structure or readability requires them, such as headings, lists, tables, block quotes, and code blocks.
- Do not store local absolute directories in docs or code. Use repo-relative paths or `$PWD`; if an absolute path is truly required and the session does not expose a valid repo root, ask the user for the path first.

### Releases and changelogs

- The release guides in `docs/{en,zh-CN}/releases.md` are authoritative for public versioning and publication policies. Keep release tooling, core and plugin metadata, and examples aligned with them.
- Core release badges in the READMEs and plugin badges in the catalogues must use Shields.io dynamic JSON badges backed by the published signed indexes: `versions.<channel>` in `core-index.json` and `versions.<name>.<channel>` in the plugin `index.json`. Match each plugin badge to its table channel, use blue for `stable` and orange for `alpha`/`beta`, and link to the corresponding fixed Release page. Keep both language editions aligned. Avoid tag-filter badges, JSONPath filters, and array positions; tag lookups are limited and Shields disables filter expressions. Generate version maps from the final merged index entries using the highest semantic version per channel, and re-sign indexes whenever their bytes change.
- Preserve the mirror-specific physical layout documented in the release guides: GitHub keeps the two fixed Release pages, while Gitee's fixed `plugins` Release carries only its signed index and plugin archives live on immutable version-tag Releases referenced by absolute index URLs. Treat `gitee/releases.json` as a publication manifest rather than a downloadable release asset.
- Verify installer behaviour on its target operating system using the installer validation commands in the release guides. A Linux container exercises the Linux Bash path. Use Windows PowerShell on a Windows host, guest, or CI runner for `install.ps1`, and a macOS host or runner for macOS-specific behaviour. Record the OS, architecture, and whether you used fixture or published archives. Report cross-builds, archive checks, and non-native shell runs separately from target-OS execution. Keep workstation-specific VM instructions local.
- Before preparing versions, compare each shipped bundle with its existing version tag, including new files and manifest provenance. Assign a fresh version to each changed bundle and verify that its target tag is unused. Check shipped core changes independently.
- Maintain canonical changelogs in this repo. Use the root `CHANGELOG.md` for core `ctyun` releases, and plugin-local `plugins/<name>/CHANGELOG.md` files for independently tracked plugin release history.
- Write all changelog headings and prose in English, including core, plugin, and archived changelogs. Preserve original-language names or quoted text only when needed to describe the change accurately.
- During active development, collect changes under `## Unreleased` without a version or date. When preparing a release, replace that heading with the release version and date; do not retain an empty `Unreleased` section, and add a new one only when subsequent development begins.
- Add a root changelog entry or make a core release only when a change alters the shipped `ctyun` binary, including its runtime behaviour or binary build properties. Do not do so solely for repo-local OpenAPI/catalogue tooling, plugin checks, documentation, plugin-bundle-only metadata, or release-index maintenance that does not alter the binary.
- If a changelog grows too large, move older entries into versioned archive files such as `changelogs/1.x.md` and link them from the active changelog.
- Each `Unreleased` or version section must describe changes relative to the immediately preceding release of that core or plugin; do not restate cumulative capabilities or unchanged behaviour.
- Describe version updates in changelog entries as `<old_version> → <new_version>`, naming the affected dependency, toolchain, or compatibility requirement. For successive updates before a release, use the immediately preceding release's version as the old value and the final unreleased version as the new value. Keep release headings in their existing version/date format.
- Consolidate successive edits to the same unreleased feature into one final entry under the existing change categories. Put compatibility increases under `Changed`, avoid duplicate feature summaries, and describe only metadata features that the affected plugin actually uses. Do not describe an earlier unreleased iteration as an already released capability.
- When core or plugin release metadata changes, update the matching changelog and affected public catalogue rows and documentation examples in the same pass.
- For plugin manifest or command-surface changes, keep `plugins/<name>/plugin.json`, `plugins/<name>/CHANGELOG.md`, and the bilingual plugin catalogues' channel, quality, command count, and operation count aligned.
- For core version changes, keep `internal/version/version.go`, `CHANGELOG.md`, release-tool examples, and compatibility-sensitive tests aligned.

### Git-facing text

- Keep GitHub-facing text such as pull request descriptions, release notes, issue comments, and review replies free of local absolute paths, user directories, temporary file paths, secrets, tokens, and machine-specific details.
- Use repo-relative paths, public URLs, version or tag names, and command examples instead.
- Commit subjects must use one of these prefixes only: `feat:`, `fix:`, `docs:`, `style:`, `build:`, `refactor:`, `revert:`, `test:`, `perf:`, `ci:`, or `chore:`.
- Use a single concise subject line in a non-sentence style without trailing punctuation. Do not add a commit description or body.

## Safety, Credentials, and Live Calls

- Consult `configuration.md` for auth, profiles and language, `plugins.md` for registry and installation behaviour, and `development.md` for fixture/offline modes in the bilingual documentation directories before related changes.
- Live verification should stay on safe retrieval paths such as `region list` or ECS list/show, using ephemeral credentials when possible.
- Use `--offline` or `--fixture` when testing bundled fixtures.
- `--debug` writes redacted HTTP diagnostics to stderr; preserve the existing redaction path for AK/SK, request IDs, and signatures. Generate request metadata once so redaction uses the identifiers actually sent on the wire.
- Bind a downloaded plugin archive to the selected signed registry entry by manifest name, version, channel, and quality before replacing installed files; a valid checksum alone does not establish that identity.

## File Headers

- DTD, Go, HCL, HTML, shell script, SQL, SVG, XHTML, and XML source headers are generated by GoLand copyright profiles.
- Preserve existing generated year ranges instead of hand-normalising them.
- Preserve required leading interpreter or document declaration lines such as shell shebangs and XML declarations; the generated header should sit in the language-appropriate comment position after those required lines.
- Use this header template when a source file needs the generated copyright header:

```text
Copyright (c) $originalComment.match("Copyright \(c\) (\d+)", 1, "-", "$today.year")$today.year IsArvin.
This file is part of $project.name. Please refer to the LICENCE file for licence information.
```
