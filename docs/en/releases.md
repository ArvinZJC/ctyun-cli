# Preparing and verifying a release

[Project home](../../README-EN.md) · [简体中文](../zh-CN/releases.md)

## Decide what to version

Compare the core with its previous `releases/core/<version>` tag. Compare each plugin directory with its own `releases/plugins/<name>/<version>` tag, including new files, the manifest fingerprint and `CHANGELOG.md`. The plugin archive includes its changelog, so even a change confined to that file requires a fresh plugin version. Check that each proposed tag is unused.

Update the [core changelog](../../CHANGELOG.md) only when the shipped executable changes, including changes to how it is built. Each plugin has its own changelog, such as the [Region changelog](../../plugins/region/CHANGELOG.md). A plugin update, a documentation edit or a change to repository tools alone does not require a core release. Update the affected manifests, compatibility requirements, examples and both [plugin catalogues](catalogue.md).

## Write the changelog

We adapt [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) to independently versioned components. Write in British English. Describe what users or plugin authors need to know since the previous release of the same component, including pre-releases. Combine related commits into one entry that explains the effect of the final change.

- Put required upgrade steps first. For a breaking change, identify the affected command, option or behaviour and explain how to migrate. If there is no replacement, say so.
- Group entries under `### Added`, `### Changed`, `### Deprecated`, `### Removed`, `### Fixed` or `### Security`. Omit empty groups. Use `### Known limitations` for new restrictions that affect use of that release.
- Under `### Changed`, show dependency, toolchain and compatibility updates as `<old_version> → <new_version>`. When a plugin's core requirement changes, give both the previous and new version ranges.
- Start `## Unreleased` at the top with the first pending change. At release time, replace it with `## <version> - <YYYY-MM-DD>` using the release date. Keep the newest release first and retain earlier versions and dates.

Check the entries against the changes since the previous tag. Verify the heading against the version being released and check any migration examples. Never replace a published plugin archive to correct its changelog. Include the correction in a new version of the bundle.

## Validating the installers

From the repository root, run the fixture test on each target OS or on a matching CI runner (for example, `ubuntu-latest`, `macos-latest`, or `windows-latest` in GitHub Actions). The tests serve release archives over local HTTP and install into temporary directories.

```sh
go test -count=1 -v -run '^(TestBashInstallerSelection|TestWindowsInstallerLiteralPaths)$' ./tools/release
```

On macOS, Linux or WSL, check that `TestBashInstallerSelection` passes. It covers compact and indented indexes, channel selection and failure diagnostics. On Windows, `TestWindowsInstallerLiteralPaths` checks that Windows PowerShell reads non-ASCII archive names from a UTF-8 index and handles installation paths containing spaces and brackets.

To test the checkout's Bash script with a published Linux binary, run this from Bash or Zsh with a local Docker Engine configured for Linux containers. The Alpine-based Bash image exercises BusyBox `awk` without a separate JSON parser. The container runs as an unprivileged user and mounts the script read-only. Its default installation directory is removed with the container.

```sh
docker run --rm --user 65534:65534 -e HOME=/tmp -v "$PWD/install.sh:/work/install.sh:ro" \
  bash:5.2 bash -ec '
    bash /work/install.sh
    "$HOME/.local/bin/ctyun" --version
    "$HOME/.local/bin/ctyun" --help'
```

Compare the installed version with the installer's success message. To test a specific mirror, add `-e CTYUN_INSTALL_SOURCE=github` or `-e CTYUN_INSTALL_SOURCE=gitee` before the image name. For a published-release check on macOS or Windows, use the appropriate command in the [installation guide](installation.md) with `CTYUN_INSTALL_DIR` set to a fresh temporary directory, then run that directory's executable with `--version` and `--help`.

## Packaging and releases

The release packaging tool writes core binary archives, `core-index.json`, `core-index.sig`, installation scripts, plugin archives, `index.json` and `index.sig`. Tests use local HTTP sources to verify signature and download behaviour.

Each directory under `plugins/` must match the `name` in its manifest. The packager accepts only `reviewed` or `curated` plugins on the `stable` channel. Use `alpha` or `beta` for a plugin whose quality is still `generated`.

- Maintain exactly two GitHub Release pages. Publish core installers, the core index, its signature and core archives under `core`, and the plugin index, signature and archives under `plugins`. Create ordinary version tags without attaching GitHub Releases or assets to them.
- The Gitee `core` Release keeps the same layout. Because Gitee limits attachments per Release, its fixed `plugins` Release stores only `index.json` and `index.sig`. Each plugin archive is uploaded to a separate Gitee Release for its existing `releases/plugins/<name>/<version>` tag. The signed Gitee index uses absolute URLs for those archives, so clients still download only the selected plugin.
- Actual versions and channels are selected by the signed `core-index.json` and `index.json`; version-specific change history is recorded in the canonical root and plugin changelogs.
- Use the archive filenames in the signed indexes. If the usual filename would exceed 255 bytes, the packager uses `ctyun-<digest>.tar.gz`. Here `<digest>` is the SHA-256 hash of the full original filename. Use the checksum in the index to verify the archive contents.
- When reusing an output directory, the packager advances each core operating system and architecture pair independently within its channel. A partial release keeps the previous build available for each omitted platform until its replacement is published. The signed core index lists releases in descending SemVer order so installers select the newest available build for their platform. When two versions differ only in build metadata, the newly published build takes precedence for the platforms it supplies.
- Rebuilding an indexed core or plugin version refreshes that entry. A previously unindexed older core version can supply a platform that has no newer build. Packaging an older plugin version preserves the newer version advertised for that plugin and channel. For each plugin being packaged, both signed indexes omit alpha and beta versions older than its highest indexed stable version. This also prevents a delayed build from restoring a retired preview. Later previews and entries for unrelated plugins remain available.
- Each core version and each version of a given plugin belongs to one channel. The packager rejects a merged index that assigns the same version tag to multiple channels.
- Use `--out dist` for persistent local release builds. Reuse the current published indexes and plugin archives there so unchanged plugins retain their original compressed bytes and checksums across Go toolchain updates. The packager verifies the new core, GitHub plugin and Gitee plugin indexes, then removes superseded local archives whose names and SHA-256 checksums match the previous signed indexes. It keeps the archives needed for every indexed platform and channel. Finish uploading a release to both hosts before reusing its output directory for the next release.
- Keep the indexes, signatures and plugin archives you reuse in the output directory as regular files. The packager rejects symbolic links and named pipes in their place. A linked archive could become unavailable when you move the release files to another machine.
- Let the packager create the `gitee` subdirectory or use an existing directory. A symbolic link back to the output root would make both mirrors share the same `index.json` and `index.sig`, so the packager rejects links in place of this directory.
- When cleaning up the fixed Release pages, keep the signed indexes, their signatures, the core installation scripts and every archive still referenced by an index, including previews. Remove only superseded archives from those pages.

The plugin index and archives at the output root are for GitHub. Use `gitee/index.json` and `gitee/index.sig` to replace the same-named files on Gitee's fixed `plugins` Release. `gitee/releases.json` is a publication manifest, not a user download: it records each archive's plugin, version, channel, target tag, checksum, and expected download URL. Verify existing Gitee version Releases and archives against the manifest and publish any missing ones before replacing the fixed `plugins` index. Never change the contents of an archive under an existing version tag.

After publication, verify the index signatures and downloads on both hosts and confirm that both plugin indexes match the manifest. Remove a superseded Gitee plugin Release and its archive only if neither index nor the manifest lists the version and the page has no other attachments. Preserve the Git tag. Recheck the remaining downloads and compare tags across hosts.

Core and plugin versions must follow Semantic Versioning 2.0.0. Do not prefix release versions with `v`. Use versions like `0.1.0-alpha.1` with the `alpha`/`beta` channels for pre-releases, and versions like `0.1.0` with the `stable` channel for stable releases. The defaults in `internal/version/version.go` only identify unpackaged development builds, and release packaging overrides the actual version and channel.

Signed indexes also include a `versions` map derived from the final merged entries: `versions.<channel>` for core and `versions.<name>.<channel>` for plugins, each containing the highest semantic version for that channel. The README and plugin catalogue badges read these maps; the CLI continues to select downloads from the existing arrays.

Environment variables for packaging and distribution testing:

| Variable                    | Purpose                                                                                                                    |
|-----------------------------|----------------------------------------------------------------------------------------------------------------------------|
| `CTYUN_INSTALL_BASE_URL`    | Override the release root read by installation scripts for local or temporary release-asset validation                     |
| `CTYUN_RELEASE_PRIVATE_KEY` | Private key used by the release packaging tool to sign indexes                                                             |
| `CTYUN_RELEASE_PUBLIC_KEY`  | Overrides the embedded public key for core and plugin index verification whenever set, including in release builds |

For a local rehearsal, generate a temporary signing key and package the current platform into a fresh directory. The packager derives the public key from the private key and embeds it in the binary. For an existing distribution, use the private key whose public key is already trusted by installed clients.

```sh
go run ./tools/release --generate-key
release_dir=$(mktemp -d) &&
  CTYUN_RELEASE_PRIVATE_KEY="<private key from previous output>" \
  go run ./tools/release --version 0.5.3 --channel stable --out "$release_dir" --gitee-plugin-download-root "https://gitee.com/ArvinZJC/ctyun-cli/releases/download" --platform "$(go env GOOS)/$(go env GOARCH)"
```

For real releases, GitHub remains the canonical source and CI artefact authority, while Gitee is the synchronised mirror for more reliable access from mainland China. The installed `ctyun` verifies hosted core and plugin indexes using the signing public key and checks archive SHA-256 hashes; the bootstrap scripts use the [bootstrap trust model](installation.md).
