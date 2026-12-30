# Credentials, profiles and diagnostics

[Project home](../../README-EN.md) · [简体中文](../zh-CN/configuration.md)

For CTyun OpenAPI requests, `ctyun` first checks the process environment for each credential. [Native storage commands](storage.md) use separate credentials.

```sh
export CTYUN_AK=...
export CTYUN_SK=...
```

For each missing environment value, `ctyun` reads the corresponding `ak` or `sk` from the selected profile, then from the top-level config. If a live request uses either stored credential, `ctyun` warns on stderr. Set `CTYUN_WARN_CONFIG_CREDENTIALS=0` to suppress the warning for the process. To disable it by default, run `ctyun config set warn_config_credentials false`. If a profile enables the warning, add `--profile <name>` to change the setting in that profile.

## Configuration and profiles

The CLI uses the path in `--config` if supplied. Otherwise, it reads `CTYUN_CONFIG`. If that variable is unset or empty, the CLI uses `~/.ctyun/config.json`. Run `ctyun config path` to check which file the CLI will use.

Use a regular file for your configuration. On macOS and Linux, a command that needs to read the configuration fails if the path points to a named pipe with no writer.

If you edit the JSON file by hand, save it as UTF-8. If a Unicode escape contains an unpaired surrogate, replace it with the intended character. Use `ak` and `sk` at the top level or directly inside a profile. The CLI rejects variants such as `a_k` and `s_k`. Correct them in the file before retrying.

The `--profile` option overrides `active_profile`. If neither is set and only one profile exists, the CLI selects it automatically. If several profiles exist, choose one with `--profile` or set an active profile. To use the default path or profile, omit the corresponding option. Passing an empty value to `--config` or `--profile` stops the command with an error.

The base region, endpoint override, and request timeout come from the selected profile. To see which source supplies a setting, run `ctyun config explain {key}`.

Common environment variables:

| Variable                        | Purpose                                                                                      |
|---------------------------------|----------------------------------------------------------------------------------------------|
| `CTYUN_CONFIG`                  | Override the config file path                                                                |
| `CTYUN_AK`                      | CTyun AK for live requests                                                                   |
| `CTYUN_SK`                      | CTyun SK for live requests                                                                   |
| `CTYUN_LANGUAGE`                | Override the interface language with `zh-CN`, `en-US`, or `en-GB`                            |
| `CTYUN_WARN_CONFIG_CREDENTIALS` | Set to `0` to disable the warning when AK/SK come from config                                |
| `CTYUN_WARN_DEPRECATED`         | Set to `0` to disable warnings when deprecated commands, options, or output fields are used  |
| `CTYUN_PLUGIN_SOURCE`           | Default source for plugin installation, search, and update; use `auto`, `github`, or `gitee` |
| `CTYUN_UPGRADE_SOURCE`          | Default source for core updates; use `auto`, `github`, or `gitee`                            |

Security recommendations:

- Prefer environment variables for AK/SK; if you store them in config, keep the file out of repositories and restrict its permissions.
- Do not store AK/SK in scripts, shell history, or logs.
- Use least-privilege IAM user AK/SK for `ctyun` and rotate them regularly.
- Avoid exposing environment variables on shared machines or in CI logs.
- Review logs before sharing them. The CLI masks known credential fields, PEM private keys and KMS plaintext in `--debug` HTTP traces and error details. Other fields and free text can still contain sensitive information. The command's JSON output remains unchanged.

Use the table to check where to set each key. Run `ctyun config set --help` to see accepted values and fixed defaults.

| Scope | Keys |
|---|---|
| Global only | `active_profile` |
| Profile only | `region`, `language`, `endpoint_url`, `timeout_seconds` |
| Global or per profile | `ak`, `sk`, `warn_config_credentials`, `warn_deprecated` |

Use `endpoint_url` to override the API endpoint for all OpenAPI requests made with a profile, for example in a test or private environment. Supply an HTTP or HTTPS base URL with a host and an optional path prefix, such as `https://api.example.test/gateway`. Omit any query string or fragment so the CLI can append each operation's path. Both `ctyun doctor local` and `ctyun doctor network` require HTTPS for this check, even if you use HTTP for local testing. Native storage commands use their own endpoint.

```json
{
  "profiles": {
    "prod": {
      "region": "81f7728662dd11ec810800155d307d5b"
    }
  }
}
```

Use non-interactive commands to inspect and update config:

```sh
ctyun config path
ctyun config show
ctyun config explain
ctyun config explain region --output json
ctyun config set region 81f7728662dd11ec810800155d307d5b --profile prod
ctyun config profile use prod
```

If you intend to keep credentials in this profile, read each secret from standard input. These commands copy values already present in the current shell into the configuration file.

```sh
printf '%s\n' "$CTYUN_AK" | ctyun config profile set-secret prod ak --from-stdin
printf '%s\n' "$CTYUN_SK" | ctyun config profile set-secret prod sk --from-stdin
```

`set-secret` removes trailing line endings. If the remaining input is empty or contains invalid UTF-8, the command fails and leaves the configuration unchanged. To remove a saved credential, use `ctyun config profile unset prod ak` or `ctyun config profile unset prod sk`. The corresponding top-level credential can then take effect.

`ctyun config show` displays the recognised settings saved in the file as JSON. It omits unset values and masks saved AK/SK values (for example, `aa*****dd`). The CLI shows only `*****` for credentials of up to four bytes and whenever a partial mask would split a UTF-8 character. `ctyun config explain` reports the effective settings and their sources. For AK/SK, it shows whether each credential is configured and where it came from, without displaying any part of the value.

If you add metadata such as a `notes` field to the JSON file, the CLI preserves it when you edit settings or switch profiles. `ctyun config show` omits these extra fields. Removing a profile also removes its metadata.

Use `ctyun doctor local` to check configuration, credentials, resource pool settings, and installed plugins without network requests or local changes. It reports all independent findings and exits with status 1 if any check fails; warnings and skipped checks exit with status 0. Use `ctyun doctor network` for online source and API endpoint diagnostics.

To remove one profile, run `ctyun config profile reset {name}`. The other profiles and global settings remain in place. If you remove the active profile, the CLI clears `active_profile`.

`ctyun config reset` affects the **entire configuration file**, even when you specify `--profile`. After confirmation, it saves a backup beside the file, then deletes the original. It uses the first available suffix in the sequence `.bak`, `.bak.2`, `.bak.3` and so on. Both reset commands accept `--yes` or `-y` to skip confirmation.

Backups preserve the full contents of the original file, including any saved credentials. Protect them as you would the active configuration file.

If the configuration file changes or its directory moves during a save or reset, the command may report a conflict. A reset can also report a conflict if the backup changes before the original is removed. Before retrying, check the path with `ctyun config path`, review the stored settings with `ctyun config show` and check for a backup in the same directory.

## Language

Supported languages are `zh-CN`, `en-US`, and `en-GB`. Language resolution is `--lang`, then `CTYUN_LANGUAGE`, then profile `language`, then the OS locale. If nothing matches, `zh-CN` is used.

## Switch between profiles

Use a separate profile for each resource pool or environment you regularly address. Substitute a region ID visible to your account. These commands create or edit the named profile, select it for a single inspection, then make it the default for subsequent commands.

```sh
ctyun config profile set staging region 81f7728662dd11ec810800155d307d5b
ctyun config profile list
ctyun --profile staging config explain region
ctyun config profile use staging
```

If the credentials appear to belong to a different account after switching profiles, run `ctyun --profile staging config explain ak` and repeat for `sk`. An environment value still takes precedence over a profile value. For Windows PowerShell the environment syntax is `$env:CTYUN_AK` and `$env:CTYUN_SK`. Provision secrets through the mechanism you use for the shell or CI job.

## Troubleshooting

| Symptom | What to check |
|---|---|
| Unexpected region, profile or config file | Run `ctyun config path` and `ctyun config explain` in the shell that runs the failing command |
| Local settings or an installed bundle are invalid | Run `ctyun doctor local` and inspect each failed check |
| The registry or API endpoint cannot be reached | Run `ctyun doctor network`. Use `--source github` or `--source gitee` to isolate a mirror |
| The service responds but denies a query | Confirm the credential source, the account's permission for the operation and the service's availability in that resource pool |
