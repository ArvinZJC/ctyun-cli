# Changelog

This changelog records notable changes to the `ctyun` core. It adapts [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) for a project whose plugins are released independently. Core and plugin versions follow [Semantic Versioning](https://semver.org/spec/v2.0.0.html). Before version 1.0.0, even a minor release can require changes to scripts.

Select a plugin ID in the [product catalogue](docs/en/catalogue.md#plugins-by-product) to read its changelog.

## Unreleased

**Update early Cloud Assistant and ECS betas before upgrading the core.** The new loader rejects plugins that reuse global option names. With core `0.5.3`, run `ctyun plugin update cloud-assistant --channel beta` for `0.1.0-beta.1` to `0.1.0-beta.3` and `ctyun plugin update ecs` for `0.1.0-beta.1` to `0.1.0-beta.4`. If you have already upgraded, [remove and install the affected plugin again](docs/en/plugins.md#repair-a-plugin-that-fails-to-load).

### Fixed

- Show every condition that makes a command option mandatory or one of a set of required alternatives. Help previously showed only the first applicable rule.
- Enforce conditional requirements for equivalent numeric inputs. For example, `ctyun cdn report-subscription create` could send a one-off report request without its start and end times if the value of `--send-frequency` contained spaces around `1`.
- Reject plugin commands that use built-in names and plugin flags that conflict with global or development options or contain `=`. The CLI could run a built-in command or send a request without the intended parameter. Plugin authors should rename the conflicting command or flag and update their examples. The API field name can stay the same.
- Reject plugin rules that accept a `900` response based only on the presence of fields such as `statusCode`, `success` or `message`. These rules could make a failed request exit successfully. Set `required_path` to a result field such as `returnObj.satisfied` or remove the rule if the operation never returns useful data with that status.
- Prefer a complete command over another command that would supply a missing region ID from the profile. Previously, the CLI could call a different operation from the one shown in help. Help marks a trailing `{region_id}` as optional only when omitting it still selects the same command and the profile can supply the value.
- Honour the selected resource pool in multipart form fields and stop before sending a request if the region is missing. Custom plugins could send an empty or outdated region ID and apply the override to an unrelated query field with the same name.
- Show the applicable global options when running `ctyun config`, `ctyun config profile`, `ctyun doctor` or `ctyun plugin` without a subcommand, including their plural aliases.
- Keep table columns aligned when a cell contains tabs or line breaks. A carriage return could overwrite text in earlier columns.
- Reject invalid table columns, filters and sort keys before running network diagnostics or fetching plugin listings. A connection error could previously hide the option error in `ctyun doctor network`, `ctyun plugin search`, `ctyun plugin list --available` and `ctyun plugin list --updates`.
- Keep suggesting options in Bash after values containing `=` or `:`, such as `--filter name=ecs`. Reload the script with `source <(ctyun completion bash)` to use the fix in the current session.
- Reject malformed plugin and profile endpoints before sending an OpenAPI request. A query or fragment in the base URL could cause the request to reach the wrong path. Remove the query or fragment and keep any required path prefix.
- Report invalid profile endpoints in `ctyun doctor local` and `ctyun doctor network`. Local diagnostics also omit credentials embedded in the endpoint URL.
- Mask more sensitive values in HTTP diagnostics and error details, including service passwords, private keys, KMS plaintext, task tokens, secret maps and newly issued access keys. Masking covers escaped JSON field names, XML values split by comments or CDATA, and credentials truncated by the error response size limit. The CLI also masks credentials and request IDs in API status values, unexpected `Content-Type` headers and transport errors.
- Omit structured input from option type errors. A malformed JSON value or an entry of the wrong type could expose passwords or an entire secret map on stderr.
- Reject a native storage endpoint that specifies a port without a hostname. With virtual-host addressing, the bucket name alone could become the destination host.
- Keep file and multipart uploads tied to the original copy even if the temporary directory moves or another process reuses the filename. The CLI could upload or delete the replacement and leave the original copy behind. On Windows, the temporary file is also released when the HTTP transport finishes closing the request body after the command returns.
- Stop a pending core upgrade from overwriting an executable replaced by another upgrade. If the executable changed, run `ctyun --version` before retrying.
- Allow `ctyun upgrade` to replace a renamed executable even when adding the usual backup suffix would exceed the filesystem's filename limit.
- Identify faulty plugin metadata by the visible command path or metadata file. Missing operations, invalid parameter conditions and response status rules could produce untranslated errors with internal IDs and Go formatting diagnostics.
- Reject invalid HTTP header values, conflicting request headers, duplicate multipart fields and unresolved input references when loading a plugin. Some declarations previously passed lint but failed when the command ran. Use distinct names even when ignoring case, leave transport and signing headers to the client and check each operation's argument and option names.
- Keep native storage options separate from unrelated request fields in custom plugins. A matching field name could put object metadata in the URL or overwrite a fixed header. The CLI also rejects metadata that would overwrite a header supplied by another binding.
- Accept multiline JSON for options sent in HTTP headers, including `ctyun api-gateway metric query --query-metric-data-info`. The CLI previously rejected valid formatted JSON before sending the request.
- Reject plugin command paths that differ only in placeholder names or that an earlier command always matches. Declare a specific command such as `sample list` before a fallback such as `sample {id}`. The loader also rejects repeated argument or parameter names that could cause one input to overwrite another.
- Keep plugin inputs separate from fixture and download options. Certain parameter names could silently select a fixture or redirect a response to a file.
- In development builds, compare typed JSON options with the original fixture values before formatting the table. Matching arrays and objects could disappear from the results, and JSON null could match the text `"null"`.
- Report service errors inside `httpresult` in wrapped CDR, VBS and ZOS responses. Tables and waiters also recognise the service response without the wrapper. JSON output preserves the original structure.
- Reject malformed core version bounds in plugin manifests. An invalid minimum could allow installation on an unsupported core. Use full semantic versions in `requires.ctyun`, for example `>=0.5.0 <1.0.0`.
- Ignore repeated names in `ctyun plugin reinstall`. If the first reinstall changed the version, the command could report a conflict with its own change and exit with an error.
- Preserve files and symbolic links at a plugin's installation path during installation and removal. A link to a bundle could be counted as installed even though the plugin was missing from the command list. Report broken links in place of the plugin's `i18n` directory.
- Check the plugin manifest before `ctyun plugin remove` deletes a directory, including with `--all`. The command could delete unrelated directories or renamed backups. If the manifest is missing, invalid or names a different plugin, inspect the directory and move it out of the plugin store before retrying.
- Keep partially deleted plugins out of the active list. An interrupted removal could leave a directory without a manifest and block subsequent plugin commands.
- Release downloaded plugin archives earlier and retry cleanup when the system runs out of file handles. Installation could leave temporary copies behind, and reinstallation could report a failure after replacing the plugin.
- Keep staging and backup directory names short. Adding a suffix to a long plugin name could exceed the filesystem's filename limit during installation, replacement or removal.
- Recognise plugin directories whose names end in `.tgz` or `.tar.gz`. Installation could try to unpack them as archives.
- On Windows, reject rooted and drive-relative fixture paths and report a regular file in place of a plugin's `i18n` directory.
- Reject named pipes in place of plugin metadata or fixtures. On macOS and Linux, an unattended pipe could stall plugin discovery, shell completion, local diagnostics or offline commands.
- Avoid waiting indefinitely for a writer when the configuration path is a named pipe on macOS or Linux. If a pipe replaces the file during `ctyun config reset`, the command reports a conflict.
- Finish writing the backup before giving it a `.bak` or numbered name during `ctyun config reset`. If another process took that name, the command could delete the original without saving a usable backup or remove the other process's file after a write failure.
- Preserve extra JSON fields when saving configuration changes. Editing a setting, switching profiles or removing one profile could erase metadata from the rest of the file.
- Reject unsupported credential fields such as `a_k` and `s_k`, even when other configuration metadata contains a very large JSON number. Editing the file could silently remove those fields. Use `ak` and `sk` at the top level or in a profile.
- Reject invalid UTF-8 in configuration files and values, including credentials read from standard input. A settings change could silently alter a credential or merge profiles. Save the JSON file as UTF-8 and replace any unpaired Unicode surrogate escapes with the intended characters.
- Hide the entire credential in `ctyun config show` when a partial mask would split a UTF-8 character and display replacement characters.
- On Windows, save a new configuration to the correct location when a symbolic link points to a path such as `\settings\config.json` without a drive letter. The first save could fail or write to an unrelated directory.
- Respect directory symlinks followed by `..` in configuration and download paths on macOS and Linux. A save could fail or create an unrelated directory, and `ctyun doctor local` could display the wrong path. If `HOME` contained such a path, the CLI could change a different configuration file or remove a plugin from the wrong directory.
- Check the temporary file before publishing a new configuration or download. Moving the directory during a write could leave a temporary file behind or make an incomplete download appear successful. When cleaning up a downloaded core or plugin archive, the CLI could also delete another file that had taken its place.

## 0.5.3 - 2026-12-16

**Check scripts that pass empty arguments.** Use `ctyun region show` to select the region from your profile. Passing `ctyun region show ""` now fails. To use the default configuration file or profile, omit `--config` or `--profile` and its value.

### Fixed

#### Commands and table output

- Reject explicitly empty positional arguments in product commands before sending a request.
- Reject an empty `--wait` value instead of silently skipping polling.
- Validate table columns, filters and sort keys before asking for confirmation or sending a product request. A display error could previously hide a successful operation and lead to a duplicate submission.
- Report the first inapplicable global option in argument order, preserving its spelling even when a later option requests unsupported raw output.
- Keep table borders aligned with their rows and within the terminal width when box-drawing characters occupy two cells.

#### Configuration and credentials

- Reject empty `--config` and `--profile` values so a script cannot accidentally reset the default file or edit global settings.
- Preserve saved credentials when `ctyun config profile set-secret` receives no input or only line endings. To remove a credential, use `ctyun config profile unset {name} ak` or `ctyun config profile unset {name} sk`.
- Preserve profile names in Chinese `ctyun config explain` tables when a name matches a built-in description of the configuration path.

#### Installation, updates and plugins

- Reject core and plugin archives with a missing or corrupt gzip trailer before replacing the executable or installing a plugin.
- Reject empty `--source` and `--channel` values before a command can use an unintended mirror or release channel.
- Reject a plugin name alongside `plugin update --all` or `plugin upgrade --all` even when a shell variable expands to an empty string.
- Honour explicit JSON and table controls in `ctyun plugin list --updates` while retaining the default update notices. Show the valid channels for each listing mode in help and completion, and suggest the applicable column keys.
- Report an error when a regular file occupies the plugin directory. On Windows, update checks and removal could otherwise treat the directory as empty.

#### Help and shell completion

- Show both output choices for binary downloads in command help and include a destination in each download example.
- Localise quoted column lists, filters and sort keys in command examples without changing literal filter values, spaces or line breaks in arguments.
- Stop suggesting `--all` after a plugin name and exclude incompatible combinations of source, download, table and waiter options.
- Suggest column keys for `--cols`, `--filter` and `--sort` on `config explain`, `doctor local` and `doctor network`.
- Preserve the current word in Fish completion when it matches the preceding argument.

## 0.5.2 - 2026-11-26

### Fixed

#### Commands, help and completion

- Report the first unknown command or option, including in help requests with trailing arguments. Show the correct help for product command groups that follow a positional argument and for commands invoked with declared options and arguments.
- Offer the same options when completing an empty token or a partially typed option, including after a defaulted region, an argument beginning with a hyphen, a separate `--output-file` value or a development fixture switch.
- Omit unsupported inline short options and stop suggesting completions after an extra plugin management argument.
- Complete Bash values such as `--output=j` without repeating the option name. Preserve empty and quoted arguments in PowerShell's legacy argument-passing mode. Read the plugin catalogue once per completion request.
- Cancel a prompted operation if an I/O error interrupts the answer, even after the user has typed `y`.

#### Configuration and diagnostics

- Make `ctyun config path` print the selected path without reading its contents. Allow local diagnostic help to return when the configuration path is a named pipe. Accept profile names such as `ak` and `secrets-team`.
- Prevent simultaneous backups from overwriting each other. Publish new configuration files only when complete, restore the previous contents after a partial overwrite and report any restoration failure. Reject a stale save or reset if another command has changed the file.
- Make `ctyun config explain` report the warning settings actually used when a warning environment variable contains only whitespace.
- Preserve the original arguments when parsing inline global options. Report a later option error in the language selected up to that point, including through a profile. Use the same configuration snapshot for diagnostics and credential redaction, and report argument errors without blocking on a named pipe.
- Make `ctyun doctor network` check origins independently even when their hostnames differ only by a dot or hyphen. Return a failure if any origin is unreachable and identify certificate hostname mismatches as TLS errors.

#### Installation, updates and plugins

- Keep the existing executable if the Bash installer cannot finish copying its replacement. Verify downloaded archives correctly when the temporary path contains a backslash.
- Allow the Windows PowerShell installer to download and verify archives when the temporary directory contains square brackets. Direct users on other operating systems to the Bash installer.
- Allow a renamed executable to upgrade from the standard platform archive. On Windows, replace a running executable and rotate its verified backup on the next upgrade. Report both errors if a core upgrade or plugin reinstall fails and its rollback also fails.
- Stream core and plugin archives to disk to bound memory use. Apply a five-minute deadline to each hosted index, signature and archive request so a stalled source can time out and mirror fallback can proceed.
- Keep a complete plugin inventory visible during concurrent installs, reinstalls, updates and removals. Skip duplicate install targets, reject stale replacements and count each installed plugin only once when removing it.
- Report unreadable plugin inventories in management commands. Detect directory names that disagree with their manifests during discovery, installation and local diagnostics.
- Honour the selected channel for installs, reinstalls and updates from bundled plugins in development builds.
- Show localised plugin names in registry listings and accept those names in searches before installation.

#### Requests and table output

- Honour an explicit resource pool in form requests. Check required region values separately in headers, query parameters and request bodies.
- Reject request timeouts and waiter polling intervals that exceed the supported duration.
- Reject a non-success API status when its required result field is `null`, while accepting `false` as a valid result.
- Preserve fuzzy matches returned by the live service. When filtering fixtures, prefer the exact response field and accept a spelling with extra whitespace only when the table declares a single unambiguous alternative.
- Distinguish overlapping localised column labels in tables, help and examples. Accept labels containing commas in column lists or equals signs in filters. Preserve literal `=` and `!=` inside filter values.
- Size multiline columns to their widest displayed line and keep combining marks with their characters when wrapping. Avoid repeatedly measuring the rest of a long cell after each line break.

## 0.5.1 - 2026-10-10

### Fixed

- Preserve explicit parameter bindings independently across request headers, query parameters and body fields, including typed values and distinct inputs sharing a wire name.
- Explain when at least one of several options is required. Preserve the correct selector and value order in Chinese help.
- Use action-neutral Chinese wording for scoped command recommendations, including deletion alternatives.
- Use the runtime translation catalogue for plugin table labels and localise diagnostics for unsafe redirects. Quote dynamic values consistently in diagnostics and status messages and put suggested recovery commands on separate lines.
- Use the CTyun service name consistently in localised API errors while retaining compatibility with older diagnostic text.

## 0.5.0 - 2026-09-23

### Added

- Support separate storage credentials, V2 and V4 authorisation where permitted by the operation, explicit signing regions, path-style and virtual-host bucket addressing, and exact object keys for native storage commands.
- Let plugins send XML, form data, multipart requests and files. Forms support declared JSON fields and indexed lists. Multipart requests support metadata maps and independent V2 POST policy signing.
- Let plugins validate HTTP and application status codes, display XML results with namespaces, read results from headers alone and report declared POST success redirects.
- For binary responses, use `--output raw` to write the exact bytes to standard output or `--output-file` to save them to a file. The CLI creates or replaces the destination file only after the download completes. Use `--overwrite` to replace an existing regular file.

### Changed

- Raise the minimum Go version for source builds (`1.25.0` → `1.26.0`). CLI diagnostics and network failure classification use Go 1.26's typed error matching.
- Update `go-runewidth` 0.0.24 → 0.0.30, `golang.org/x/term` 0.45.0 → 0.46.0 and `golang.org/x/sys` 0.47.0 → 0.48.0.
- Allow waiters to select an exact resource in a collection, read scalar XML states by namespace and recognise multiple terminal values. Reject incompatible or unsafe commands before sending a request and list applicable waiters in command help and completion.
- Omit unset values when saving configuration. Show the supported global and profile keys in help and identify `endpoint_url` as an advanced override for the entire profile.

### Fixed

#### Requests, responses and version checks

- Reject unexpected HTTP `Content-Type` values before saving downloads with a declared response media type.
- Report a localised error when a command with an explicit response contract has no successful offline fixture.
- Apply unconditional alternatives, combined conditions and API defaults consistently when validating options and generating examples. Leave omitted defaults out of the request.
- Substitute command arguments into API paths and escape each value before signing and sending the request.
- Preserve numeric resource IDs without rounding in live and fixture responses. Recognise equivalent decimal and exponent forms of integers when checking API status codes and selecting resources for waiters.
- Compare semantic versions correctly even with arbitrarily large numeric components and pre-release identifiers.

#### Help, completion and diagnostics

- Preserve separate and quoted arguments in Bash completion, include the first command word in Zsh and ignore arguments after the cursor in Bash, Zsh and PowerShell.
- Offer the same configuration options for empty and partial tokens and omit secret input options already used. Use braces for missing positional arguments.
- Accept the HTTP and SOCKS proxy schemes supported by normal requests in network diagnostics while keeping probe destinations HTTPS-only.
- Keep sentence punctuation in standalone plugin help descriptions and omit it from compact command, argument and option lists.

### Security

- Redact credential fields in JSON, XML, form and multipart data from HTTP diagnostics and error details. This includes storage tokens, policy signatures, IAM passwords, MFA secrets and proof codes.
- Redact generated request IDs consistently from debug output and API and HTTP error details.
- Check the downloaded plugin's manifest against the selected signed registry entry before changing installed plugins.

## 0.4.0 - 2026-07-17

### Added

- Use `ctyun config explain` to see effective settings and their sources without exposing credentials or registry public keys.
- Use `ctyun doctor local` for offline, read-only checks of configuration and installed plugins. It reports all independent findings and exits with a non-zero status on failure without printing a second error.
- Use `ctyun doctor network` to check sources, signed indexes and CTyun endpoints without sending cloud credentials. It respects proxy settings and reports the status and duration of each check.
- Show interactive progress on stderr and one localised summary on stdout for plugin installs, reinstalls, updates and removals, and for core upgrades. Redirected progress output contains no terminal control sequences.
- Preserve typed option values in API requests, including booleans, numbers, arrays, maps and JSON. Integer arrays retain the full precision of large integers.
- Let plugins recommend an alternative command in help and explain when it applies in the selected language. Recommendations are independent of deprecation warnings.

### Changed

- Wrap localised text and long values in interactive product and plugin management tables to fit the terminal. Redirected output retains its natural width.
- Show group help when no child command is supplied. Accept separate and inline option values consistently and use common diagnostics for unknown commands and options, unexpected arguments and missing arguments.
- Show transient progress for network diagnostics, provide a stable table or JSON report and return a non-zero status only when a required capability is unavailable.
- Skip already installed plugins during installation without downloading or replacing them.
- Restrict `ctyun plugin reinstall` to installed plugins and allow replacement with the same or an older version from the selected source and channel.
- Install only versions with higher SemVer precedence when running `ctyun plugin update`.
- Process named plugins in argument order and use a deterministic order for `--all`. Continue after individual failures and report a combined failure after the final counts.
- Show separate download, verification and installation phases for core upgrades. Checks with `--check` run without progress output.

### Removed

- Development builds no longer accept `-O`. Use `--offline` or `--fixture` after the complete product command path. Release builds treat these switches as unknown options.

### Fixed

- Allow development builds to check hosted releases with the default `auto` source. These builds reject attempts to install a core upgrade before resolving the source or changing files.
- Report a localised error when reinstalling an absent plugin, without exposing a missing `plugin.json` path.
- Display explicit JSON `null` values as empty table cells in product commands.

## 0.3.1 - 2026-07-11

### Fixed

- Reject plugin metadata that accepts CTyun status `900` based on error fields such as `error` or `errorCode`. API failures now surface as status errors before table rendering.

## 0.3.0 - 2026-07-11

### Added

- Let plugins mark operations, commands, options and table fields as deprecated while keeping them available.
- Show deprecation warnings in help and at runtime for affected commands, APIs, options and displayed fields. Only suggest replacements that name a CLI command or option. Disable runtime warnings with `CTYUN_WARN_DEPRECATED=0` or `ctyun config set warn_deprecated false`.
- Let plugins declare the API URI ranges they cover.

### Changed

- Prefer bundled plugins over installed plugins of the same name when running product commands in development builds.
- Reject live requests that require a region if neither the selected profile nor the command supplies one.
- Allow commands with a trailing `{region_id}` to use the profile region when that argument is omitted, without a duplicate `--region` option.

## 0.2.0 - 2026-07-05

### Added

- Let plugins declare vertical table layouts, default column selections, conditional option requirements and conditions for accepting CTyun status `900`.

### Changed

- Display single objects as localised field/value rows and show the default columns specified by the plugin.
- Distinguish columns from fields in help and diagnostics. List selectors one per line, mark defaults separately and accept stable keys for `--cols`, `--filter` and `--sort`.
- Display nested objects in table cells as `key=value` pairs.
- Use `--channel all` to list or search all registry channels. Installation and updates require a specific channel.
- Identify invalid parameters by flag or condition without exposing internal command IDs. Explain conditional requirements in help and keep those options optional in usage lines.
- Identify this project as an unofficial alternative to the official `ctyun-cli` released on 2026-07-02.
- Load only installed plugins in release builds. Development builds continue to discover bundled plugins.

### Fixed

- Build releases with `-trimpath` to keep local checkout paths out of binary artefacts.

## 0.1.0 - 2026-07-04

### Added

- Check the version with `--version` or `-v` as well as `ctyun version`.
- Install, reinstall, update, list and search plugins from hosted sources or, in development builds, from bundled plugins.

### Changed

- Use a consistent help format for core and plugin commands, including arguments, required options, value placeholders, allowed values, defaults and plugin discovery.

### Fixed

- Apply SemVer pre-release ordering to core updates and plugin compatibility checks. Stable `0.1.0` takes precedence over `0.1.0-alpha.1`, and the latter no longer satisfies `>=0.1.0 <1.0.0`.
- Allow `0.1.0-dev` source builds to satisfy the matching stable base compatibility range while preserving pre-release ordering.
- Prefer stable releases over beta and alpha during installation and update checks when no channel is selected.
- Render arrays and objects in tables in a readable format and improve localised diagnostics for plugin metadata, registries, distribution and API errors.

## 0.1.0-alpha.1 - 2026-06-21

### Added

- Introduce the native `ctyun` CLI with localised help, table output by default and JSON output as a fallback.
- Manage configuration and profiles with environment variables taking precedence for credentials.
- Load commands from plugin metadata and use offline fixtures to check command syntax during development.
- Select GitHub or Gitee as the source for core self-upgrades and hosted plugin discovery. Both use signed indexes.
