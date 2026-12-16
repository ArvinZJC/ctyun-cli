# Changelog

## 0.5.3 - 2026-12-16

### Fixed

#### Commands and table output

- Reject explicitly empty positional arguments in product commands before sending a request. Omitting an optional region still selects the profile region.
- Validate table columns, filters and sort keys before asking for confirmation or sending a product request. A display error could previously hide a successful operation and lead to a duplicate submission.
- Reject an empty `--wait` value instead of silently skipping polling.
- Report the first inapplicable global option in argument order, preserving its spelling even when a later option requests unsupported raw output.
- Keep table borders aligned with their rows and within the terminal width when box-drawing characters occupy two cells.

#### Help and shell completion

- Show both output choices for binary downloads in command help and include a destination in each download example.
- Localise quoted column lists, filters and sort keys in command examples without changing literal filter values, spaces or line breaks in arguments.
- Stop suggesting `--all` after a plugin name and exclude incompatible combinations of source, download, table and waiter options.
- Suggest column keys for `--cols`, `--filter` and `--sort` on `config explain`, `doctor local` and `doctor network`.
- Preserve the current word in Fish completion when it matches the preceding argument.

#### Configuration and credentials

- Reject empty `--config` and `--profile` values so a script cannot accidentally reset the default file or edit global settings.
- Preserve saved profile credentials when `config profile set-secret` receives no input or only line endings.
- Keep profile names unchanged in Chinese `config explain` tables when they match a built-in configuration path description.

#### Installation, updates and plugins

- Reject core and plugin archives with a missing or corrupt gzip trailer before replacing the executable or installing a plugin.
- Reject empty `--source` and `--channel` values before a command can use an unintended mirror or release channel.
- Reject a plugin name alongside `plugin update --all` or `plugin upgrade --all` even when a shell variable expands to an empty string.
- Honour explicit JSON and table controls in `ctyun plugin list --updates` while retaining the default update notices. Show the valid channels for each listing mode in help and completion, and suggest the applicable column keys.
- Report an error when a regular file occupies the plugin directory. On Windows, update checks and removal could otherwise treat the directory as empty.

## 0.5.2 - 2026-11-26

### Fixed

#### Commands, help and completion

- Report the first unknown command or option, including in help requests with trailing arguments. Show the correct help for product command groups that follow a positional argument and for commands invoked with declared options and arguments.
- Offer the same applicable options when completing an empty token or a partially typed option. This also works after a defaulted region, an argument beginning with a hyphen, a separate `--output-file` value, or a development fixture switch. Omit unsupported inline short options and stop suggesting completions after an extra plugin-management argument.
- Complete Bash values such as `--output=j` without repeating the option name. Preserve empty and quoted arguments in PowerShell's legacy argument-passing mode. Read the plugin catalog once per completion request.
- Make `ctyun doctor network` check origins independently even when their hostnames differ only by a dot or hyphen. Return a failure if any origin is unreachable and identify certificate hostname mismatches as TLS errors.
- Cancel a prompted operation if an I/O error interrupts the answer, even after the user has typed `y`.

#### Configuration and diagnostics

- Make `ctyun config path` print the selected path without reading its contents. Allow local diagnostic help to return when the configuration path is a named pipe. Accept profile names such as `ak` and `secrets-team`.
- Prevent simultaneous backups from overwriting each other. Publish new configuration files only when complete, restore the previous contents after a partial overwrite, and report any restoration failure. Reject a stale save or reset if another command has changed the file.
- Make `ctyun config explain` report the warning settings actually used when a warning environment variable contains only whitespace.
- Preserve the original arguments when parsing inline global options. Report a later option error in the language selected up to that point, including through a profile. Use the same configuration snapshot for diagnostics and credential redaction, and report argument errors without blocking on a named pipe.

#### Installation, updates and plugins

- Keep the existing executable if the Bash installer cannot finish copying its replacement. Verify downloaded archives correctly when the temporary path contains a backslash.
- Allow the Windows PowerShell installer to download and verify archives when the temporary directory contains square brackets. Direct users on other operating systems to the Bash installer.
- Allow a renamed executable to upgrade from the standard platform archive. On Windows, replace a running executable and rotate its verified backup on the next upgrade. Report both errors if a core upgrade or plugin reinstall fails and its rollback also fails.
- Stream core and plugin archives to disk to bound memory use. Apply a five-minute deadline to each hosted index, signature, and archive request so a stalled source can time out and mirror fallback can proceed.
- Keep a complete plugin inventory visible during concurrent installs, reinstalls, updates, and removals. Skip duplicate install targets, reject stale replacements, and count each installed plugin only once when removing it.
- Report unreadable plugin inventories in management commands. Detect directory names that disagree with their manifests during discovery, installation, and local diagnostics. Honor the selected channel for development-bundled installs, reinstalls, and updates.
- Show localized plugin names in registry listings and accept those names in searches before installation.

#### Requests and table output

- Honor an explicit resource pool in form requests. Check required region values separately in headers, query parameters, and request bodies.
- Reject request timeouts and waiter polling intervals that exceed the supported duration. Reject a non-success API status when its required result field is `null`, while accepting `false` as a valid result.
- Preserve fuzzy matches returned by the live service. When filtering fixtures, prefer the exact response field and accept a spelling with extra whitespace only when the table declares a single unambiguous alternative.
- Distinguish overlapping localized column labels in tables, help, and examples. Accept labels containing commas in column lists or equals signs in filters. Preserve literal `=` and `!=` inside filter values.
- Size multiline columns to their widest displayed line and keep combining marks with their characters when wrapping. Avoid repeatedly measuring the rest of a long cell after each line break.

## 0.5.1 - 2026-10-10

### Fixed

- Describe conditional alternative options as requiring at least one choice, and preserve the correct selector and value order in Chinese help.
- Use action-neutral Chinese wording for scoped command recommendations, including deletion alternatives.
- Keep runtime plugin table labels in the runtime translation catalog, localize unsafe-redirect diagnostics, quote dynamic values consistently in diagnostics and status messages, and present warning recovery commands on separate lines.
- Preserve explicit parameter bindings independently across request headers, query parameters and body fields, including typed values and distinct inputs sharing a wire name.
- Use the CTyun service name consistently in localized API errors while retaining compatibility with older diagnostic text.

## 0.5.0 - 2026-09-23

### Added

- Native storage commands can use isolated storage credentials, V2/V4 authorisation with per-operation version restrictions, explicit signing regions, path or virtual-host bucket addressing, and exact object-key paths.
- Metadata-defined commands can now send XML, form (including explicitly declared JSON fields and indexed member lists), multipart (including metadata maps and independent V2 POST policy signing), and file bodies; validate explicit HTTP and application success policies; render namespace-aware XML or header-only results and explicitly declared POST success redirects; and write exact response bytes to stdout or a completed output file with explicit overwrite control.

### Changed

- Use typed Go 1.26 error matching for CLI diagnostics and network failure classification.
- Update `go-runewidth` 0.0.24 → 0.0.30, `golang.org/x/term` 0.45.0 → 0.46.0, and `golang.org/x/sys` 0.47.0 → 0.48.0; minimum Go version 1.25.0 → 1.26.0.
- Waiters now support exact resource selection in collections, namespace-aware scalar XML states, and multiple terminal values, reject incompatible or unsafe commands before sending a request, and appear in command-specific help and completion.
- Config writes now omit unset values, config mutation help lists supported global and profile keys, and `endpoint_url` is identified as an advanced profile-wide override.

### Fixed

- Downloads with a declared response media type now reject unexpected HTTP Content-Type values before saving response bytes.
- Commands with explicit response contracts now report a localised missing-fixture diagnostic when no successful offline example is available.
- Conditional option requirements now support unconditional alternatives and combined selectors, and honour omitted API defaults consistently in command validation and generated examples without adding default fields to outgoing requests.
- Shell completion now preserves separate and quoted arguments in Bash, includes the first command word in Zsh, and ignores arguments after the cursor in Bash, Zsh, and PowerShell.
- Network diagnostics now accept the HTTP and SOCKS proxy schemes supported by normal requests while keeping probe destinations HTTPS-only.
- HTTP diagnostics and error details now redact credential fields in JSON, XML, form, and multipart data, including storage tokens, policy signatures, IAM passwords, and MFA secrets and proof codes.
- Generated request IDs are now redacted consistently from debug output and API/HTTP error details.
- Config option completion now exposes the same applicable options for empty and partial tokens, omits already-used secret-input options, and missing positional arguments use the documented brace notation.
- Hosted plugin installation now checks the archive manifest against the selected signed registry entry before changing installed plugins.
- API path templates now substitute and escape the corresponding command arguments before signing and sending requests.
- Semantic version comparison now preserves ordering for arbitrarily large valid numeric components and prerelease identifiers.
- Live and fixture responses now preserve numeric resource identities without floating-point rounding and handle equivalent integral decimal/exponent spellings consistently in API status checks and waiter selection.
- Plugin help now keeps sentence punctuation on standalone descriptions while omitting it from compact command, argument, and option rows.

## 0.4.0 - 2026-07-17

### Added

- `ctyun config explain` now reports effective base settings and their winning sources without exposing credential or registry public-key material.
- `ctyun doctor local` now performs offline, read-only config and installed-plugin health checks, reports every independent finding, and uses a silent non-zero exit when any finding fails.
- `ctyun doctor network` now performs proxy-aware source, signed-index, and credential-free CTyun endpoint diagnostics with per-check status and timing.
- Plugin install, reinstall, update, and removal, plus applied core updates, now show terminal-aware progress on stderr and emit one localized completion summary on stdout; redirected and piped execution remains control-sequence free.
- Plugin command options can now declare typed boolean, numeric, array, map, and JSON values that are preserved when constructing API requests.
- Plugin command options can now declare integer-array values, preserving JSON integer semantics and large integer precision.
- Plugin metadata can now preserve recommendation-only API alternatives separately from deprecation and show a help-only visible command when the target plugin is loaded.
- Recommendation-only command guidance can now declare a localized applicability qualifier so help limits an alternative to the upstream-documented use case.

### Changed

- Interactive product-command and plugin-management tables now wrap localized text and long machine values to the detected terminal display width; redirected output retains its natural width.
- Command groups now render their help when invoked without a child, command options accept separated and inline values consistently, and invalid input uses generic unknown-option, unknown-command, unexpected-argument, or missing-argument diagnostics instead of command-specific usage errors.
- Development fixture options are now long-only product-command options placed after the complete command path; the former `-O` alias has been removed, and released builds no longer expose special development-option diagnostics.
- Network diagnostics now show transient interactive progress, emit a stable table or JSON report, and return non-zero only when a required capability is unavailable.
- Plugin install now skips plugins that are already installed without downloading or replacing them, including when a selected channel contains a lower version.
- Plugin reinstall now operates only on installed plugins and deliberately permits replacing the current version with the same or a lower version from the selected source and channel.
- Plugin update now installs only versions with strictly higher SemVer precedence.
- Multi-plugin operations preserve explicit argument order, use deterministic ordering for `--all`, continue independent work after individual failures, and return a combined failure after reporting the final result counts.
- Applied core updates now report download, verification, and installation as distinct progress phases; `--check` remains a non-progressing check.

### Fixed

- Development builds now allow hosted release checks with the normal `auto` default while rejecting core update installation before source resolution or mutation.
- Plugin reinstall now reports a localized not-installed diagnostic before reading local plugin metadata instead of exposing a raw missing `plugin.json` path error.
- Product-command tables now render explicit JSON `null` response values as empty cells instead of `<nil>`.

## 0.3.1 - 2026-07-11

### Fixed

- Plugin metadata validation now rejects accepted CTyun `900` status guards based on error-envelope fields such as `error` or `errorCode`, so API failures surface as API status errors instead of later table-rendering errors.

## 0.3.0 - 2026-07-11

### Added

- Plugin metadata can now record deprecation notices for operations, commands, command options, and table fields while keeping documented surfaces available.
- Help and runtime output now warn when deprecated plugin commands, APIs, options, or displayed fields are used, while showing replacement guidance only for CLI-facing command or option replacements; runtime warnings can be disabled with `CTYUN_WARN_DEPRECATED=0` or `ctyun config set warn_deprecated false`.
- Plugin metadata can record an explicit API URI scope for its upstream ownership boundary.

### Changed

- Development builds now prefer bundled source-tree plugins over installed plugins with the same name when executing product commands.
- Live plugin commands that map request fields from the selected profile region now fail locally when neither profile `region` nor the exposed command input supplies the value.
- Region-style plugin commands with a trailing `{region_id}` argument can now omit that argument when the selected profile supplies `region`, without also exposing a duplicate `--region` option.

## 0.2.0 - 2026-07-05

### Added

- Plugin metadata can declare vertical table layouts, default column subsets, conditional option requirements, and guarded CTyun `900` accepted responses.

### Changed

- Single-object plugin tables can render as localized field/value rows, with default column subsets used when metadata declares them.
- Table selector help and diagnostics now distinguish horizontal columns from vertical fields, list selectors one per line, show declared defaults as separate markers, and keep stable keys available for `--cols`, `--filter`, and `--sort`.
- Object-valued table cells now use a consistent nested `key=value` format.
- Plugin discovery can list or search all registry channels with `--channel all`, while install and update commands validate that a concrete channel was selected.
- Plugin command parameter errors now omit internal command IDs and focus on the actionable flag or condition.
- Plugin help annotates conditionally required options while keeping them optional in usage until their condition applies.
- Top-level help now acknowledges the official CTyun `ctyun-cli` released on 2026-07-02 and positions this project as an unofficial alternative.
- Development builds still discover bundled source-tree plugins, while release builds now load only installed plugin bundles.

### Fixed

- Release packaging now builds with `-trimpath` so binary artifacts do not embed local checkout paths.

## 0.1.0 - 2026-07-04

### Added

- Global `--version` and `-v` flags alongside the existing `ctyun version` command.
- Plugin storefront commands now support installing, reinstalling, updating, listing, and searching hosted or development-bundled plugins.

### Changed

- Refined core and plugin help output so usage lines, argument sections, required options, option value placeholders, allowed values, defaults, and plugin discovery sections use one consistent format.

### Fixed

- Fixed core update and release comparisons to use full SemVer prerelease precedence, so stable `0.1.0` is treated as newer than `0.1.0-alpha.1`.
- Fixed plugin compatibility checks to use the same SemVer prerelease precedence, so a `0.1.0-alpha.1` core no longer accepts plugin constraints such as `>=0.1.0 <1.0.0`.
- Allowed `0.1.0-dev` source builds to satisfy the matching stable base compatibility range while keeping prerelease ordering intact.
- Fixed installer and update channel selection to prefer stable releases before beta and alpha when no channel is pinned.
- Improved table rendering for array and object values so multi-value fields are readable instead of Go's default space-separated formatting.
- Improved localized diagnostics for plugin metadata, registry, distribution, and API error paths.

## 0.1.0-alpha.1 - 2026-06-21

### Added

- Native `ctyun` CLI with localized help, table output by default, and JSON fallback.
- Config and profile commands with environment-variable credential precedence.
- Metadata-driven plugin command loading.
- Offline fixture mode for development and safe command-shape verification.
- Signed core self-upgrade metadata with GitHub and Gitee mirror selection.
- Signed hosted plugin registry metadata with GitHub and Gitee mirror support.
