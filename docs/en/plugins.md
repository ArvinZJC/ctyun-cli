# Finding and managing plugins

[Project home](../../README-EN.md) · [简体中文](../zh-CN/plugins.md)

A fresh `ctyun` installation includes the core commands. You can browse and install product plugins before configuring cloud credentials.

## Choose the plugin and channel

Look up the product's command prefix and channel in the [product catalogue](catalogue.md). For example, Region is on `stable`, while HPKV is on `beta`. To see what is published on the selected mirror, run `ctyun plugin list --available --channel all`. To see what this user already has installed, run `ctyun plugin list`. Installed bundles normally live in `~/.ctyun/plugins`.

If an installed preview has moved to `stable` in the [catalogue](catalogue.md), update that plugin without specifying a channel. For example, run `ctyun plugin update vpc` to move VPC from beta to stable.

## Install, repair or update a plugin

```sh
ctyun plugin search hpkv --source auto --channel beta
ctyun plugin list --available --source auto
ctyun --lang en-GB plugin list --available --cols Plugin,Quality,Status --filter Status=available --source auto
ctyun plugin install region --source auto
ctyun plugin install hpkv --source auto --channel beta
ctyun plugin list
```

### Sources, channels and search

- You can specify `--source` and `--channel` when searching for plugins, listing available plugins, installing or reinstalling plugins, checking for updates or applying them. Omit either option to use its default. An empty value is an error.
- `ctyun plugin list` shows installed plugins across all channels. To see only installed beta plugins, use `ctyun plugin list --filter channel=beta`. The `--channel` option selects a registry channel for `--available` or `--updates`.
- The default channel is `stable`. Select a preview with `--channel beta` or `--channel alpha`. Only `ctyun plugin list --available` and `ctyun plugin search` accept `--channel all`.
- `ctyun plugin list --available` shows the plugins on the selected mirror and their local installation status.
- `ctyun plugin search` supports fuzzy matching and follows the table/JSON output controls.

### How installation and updates differ

- `ctyun plugin install` skips plugins that are already installed.
- `ctyun plugin reinstall` replaces an installed plugin with the version from the selected source and channel, even if that version is the same or older. With `--all`, it attempts to reinstall every installed plugin and reports a failure for each one missing from that channel. If your plugins come from different channels, name the plugins to reinstall in each channel.
- `ctyun plugin update` installs only versions with higher SemVer precedence.
- Install, reinstall, update, removal, and core upgrade show progress on stderr in an interactive terminal, then write one summary to stdout; redirected and piped runs emit no progress control sequences.

```sh
ctyun plugin reinstall region --source auto
ctyun plugin reinstall hpkv --source auto --channel beta
ctyun plugin update --all --source auto
ctyun plugin update --all --source auto --channel beta
```

To install every absent plugin on the selected channel, use `ctyun plugin install --all` with that channel. To remove selected plugins, run `ctyun plugin remove hpkv region` and confirm at the prompt. Add `--yes` in a script when removal is intended.

## Check updates or diagnose a missing command

- Run `ctyun plugin list --updates --channel beta` to check installed plugins for newer beta versions. Apply an individual update with `ctyun plugin update hpkv --channel beta`.
- By default, `ctyun plugin list --updates` prints one notice per update and nothing if the selected channel offers no updates. Use `--output json` for an array of updates (`[]` if none match). Use `--output table` or a table control such as `--cols plugin,installed_version,version` for a table. The column keys match those of `ctyun plugin list --available`.
- If a product is missing from search, repeat the search with `--channel all`. If its command is missing from help, check the local plugin list and install the product from the channel shown in the catalogue.
- If installation reports a core compatibility error, check `ctyun --version` and `ctyun update --check`. If fetching the index fails, run `ctyun doctor network --source github` or select `gitee` to test that mirror.
