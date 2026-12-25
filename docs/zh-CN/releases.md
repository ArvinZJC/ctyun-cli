# 准备与验证发布

[项目首页](../../README.md) · [English](../en/releases.md)

## 确定需要更新的版本

将核心与上一个 `releases/core/<version>` 标签对照。逐个将插件目录与各自的 `releases/plugins/<name>/<version>` 标签对照，检查新增文件、清单指纹和 `CHANGELOG.md`。插件归档包含变更日志，因此即使只修改该文件，也需要使用新的插件版本号。确认每个拟用的版本标签均未被占用。

仅在发布的可执行文件发生变化时更新[核心变更日志](../../CHANGELOG.md)。插件、文档和仓库工具的变更可以独立发布。各插件独立维护英文变更日志，可参考[资源池插件变更日志](../../plugins/region/CHANGELOG.md)。开发期间在 `## Unreleased` 下用 `### Added`、`### Changed`、`### Fixed` 等小标题将变更分类。准备发布时，将 `## Unreleased` 替换为 `## <version> - <YYYY-MM-DD>`。按影响范围更新清单、兼容要求、示例以及两种语言的[产品插件目录](catalogue.md)。

## 验证安装脚本

在仓库根目录运行以下测试。可使用目标操作系统或对应的 CI 运行器，例如 GitHub Actions 的 `ubuntu-latest`、`macos-latest` 或 `windows-latest`。测试通过本地 HTTP 服务提供归档，并将文件安装到临时目录。

```sh
go test -count=1 -v -run '^(TestBashInstallerSelection|TestWindowsInstallerLiteralPaths)$' ./tools/release
```

在 macOS、Linux 或 WSL 上，确认 `TestBashInstallerSelection` 通过。该测试覆盖紧凑和缩进两种索引格式、通道选择和失败诊断。在 Windows 上，`TestWindowsInstallerLiteralPaths` 使用 Windows PowerShell 验证含空格和方括号的路径。

要用已发布的 Linux 二进制文件验证当前工作区的 Bash 脚本，可在 Bash 或 Zsh 中运行以下命令。本机的 Docker 引擎需使用 Linux 容器。基于 Alpine 的 Bash 镜像使用 BusyBox 的 `awk` 解析索引，无需额外安装 JSON 解析器。容器以普通用户身份运行，只读挂载安装脚本，默认安装目录随容器一起删除。

```sh
docker run --rm --user 65534:65534 -e HOME=/tmp -v "$PWD/install.sh:/work/install.sh:ro" \
  bash:5.2 bash -ec '
    bash /work/install.sh
    "$HOME/.local/bin/ctyun" --version
    "$HOME/.local/bin/ctyun" --help'
```

核对可执行文件输出的版本与安装成功提示是否一致。要单独验证某个发布源，可在容器镜像名称前加入 `-e CTYUN_INSTALL_SOURCE=github` 或 `-e CTYUN_INSTALL_SOURCE=gitee`。要在 macOS 或 Windows 上验证已发布的安装脚本，可将 `CTYUN_INSTALL_DIR` 指向新建的临时目录，运行[安装指南](installation.md)中对应平台的命令，再用该目录中的可执行文件运行 `--version` 和 `--help`。

## 打包与发布

发布打包工具会生成核心二进制归档、`core-index.json`、`core-index.sig`、安装脚本、插件归档、`index.json` 和 `index.sig`。开发阶段可通过测试中的假 HTTP 源验证签名和下载逻辑；正式发布资产服务于上面的安装、核心更新和插件更新流程。

- GitHub 只维护两个固定发布页。`core` 存放核心安装脚本、索引、签名和归档，`plugins` 存放插件索引、签名和归档。普通版本标签照常创建，不单独创建 GitHub 发布页或上传发布资产。
- Gitee 的 `core` 发布页保持相同结构；受单个发布页附件数量限制，Gitee 的固定 `plugins` 发布页只存放 `index.json` 和 `index.sig`，每个插件归档则上传到其已有 `releases/plugins/<name>/<version>` 标签对应的独立 Gitee 发布页。Gitee 签名索引使用这些归档的绝对下载 URL，仍然只下载用户选择的插件。
- 实际版本和通道分别由签名的 `core-index.json` 与 `index.json` 决定；版本级变更历史记录在根目录及各插件的规范变更日志中。
- 复用输出目录时，打包工具按核心发布通道分别更新各操作系统和架构组合。新版本只发布部分平台时，其余平台仍可安装原版本，直到各自的新构建发布。签名核心索引按语义版本从高到低排列，安装脚本据此选择适合当前平台的最新版本。两个版本若仅构建元数据不同，新发布的构建在其覆盖的平台上优先。
- 重新打包已列入索引的核心或插件版本时，会更新该版本的条目。尚未列入索引的核心旧版本可以补充没有更高版本构建的平台。打包较旧的插件版本时，该插件在同一通道已发布的更高版本仍然保留。工具会逐一检查本次打包的插件。若合并后的索引包含该插件的稳定版，两份签名索引都会移除版本号低于其最高稳定版的 alpha 和 beta 条目。即使较旧的预发布版稍后才完成构建，也不会重新出现在索引中。更高版本的预发布条目及其他插件的条目不受影响。
- 每个核心版本以及每个插件的各个版本都只属于一个通道。合并后的索引若将同一版本标签分配到多个通道，打包工具会报错。
- 需要保留的本地发布构建使用 `--out dist`。在该目录复用当前已发布的索引和插件归档，这样即使 Go 工具链更新，内容未变的插件也能保留原有的压缩字节和校验和。打包工具验证新的核心索引、GitHub 插件索引和 Gitee 插件索引的签名后，会自动清理文件名和 SHA-256 校验和均与上一批签名索引匹配的过期本地归档，并保留各平台、各通道仍需的归档。请先完成本次发布在 GitHub 和 Gitee 上的上传，再复用该目录打包下一次发布。
- 清理固定发布页时，请保留索引及其签名、核心安装脚本和索引仍引用的所有归档，包括预发布版。仅从这些页面移除不再被引用的旧归档。

输出目录根部的插件索引和归档用于 GitHub；`gitee/index.json` 与 `gitee/index.sig` 用于覆盖 Gitee 固定 `plugins` 发布页上的同名文件。`gitee/releases.json` 是发布操作清单，记录每个归档的插件名、版本、通道、目标标签、校验和及预期下载 URL，不作为用户下载资产上传。先对照清单核验已有的 Gitee 版本发布页和归档，补齐缺少的发布页和归档，再更新固定 `plugins` 发布页的签名索引。不得更改已有版本标签对应的归档内容。

发布后，验证两个平台的索引签名和下载文件，确认两份插件索引均与清单一致。只有在两份索引和清单均不再引用某个旧版本，且其 Gitee 发布页仅附有预期的插件归档时，才删除该发布页及归档，并保留 Git 标签。清理后，重新检查其余下载文件，核对两个平台的 Git 标签。

核心和插件版本必须遵循 Semantic Versioning 2.0.0。发布版本不要加 `v` 前缀。预发布版本使用 `0.1.0-alpha.1` 一类版本号和 `alpha`/`beta` 通道；稳定发布使用 `0.1.0` 一类版本号和 `stable` 通道。`internal/version/version.go` 中的默认值只用于未打包的开发构建，发布打包会覆盖实际版本和通道。

签名索引还包含由最终合并条目生成的 `versions` 映射：核心使用 `versions.<channel>`，插件使用 `versions.<name>.<channel>`，每个值均为对应通道的最高语义版本。README 和产品插件目录中的动态徽章读取这些映射；CLI 仍通过原有数组选择下载产物。

打包与分发验证使用的环境变量：

| 变量                        | 用途                                                     |
|-----------------------------|----------------------------------------------------------|
| `CTYUN_INSTALL_BASE_URL`    | 覆盖安装脚本读取的发布根地址，用于本地或临时发布资产验证 |
| `CTYUN_RELEASE_PRIVATE_KEY` | 发布打包工具签名索引使用的私钥                           |
| `CTYUN_RELEASE_PUBLIC_KEY`  | 设置后将覆盖内置公钥，用于验证核心和插件索引；发布版也会读取该变量 |

本地演练时，可生成临时签名密钥，将当前平台的发布包写入新建的临时目录。打包工具会从私钥派生公钥，并将公钥嵌入二进制文件。为已有发布渠道打包时，请使用已安装客户端所信任公钥对应的发布私钥。

```sh
go run ./tools/release --generate-key
release_dir=$(mktemp -d) &&
  CTYUN_RELEASE_PRIVATE_KEY="<上一步输出的私钥>" \
  go run ./tools/release --version 0.5.3 --channel stable --out "$release_dir" --gitee-plugin-download-root "https://gitee.com/ArvinZJC/ctyun-cli/releases/download" --platform "$(go env GOOS)/$(go env GOARCH)"
```

正式发布时，GitHub 仍是源码和 CI 产物的权威来源，Gitee 作为同步镜像提供更稳的国内访问路径。已安装的 `ctyun` 使用签名公钥验证托管的核心及插件索引，并检查归档 SHA-256；引导安装脚本采用[安装指南](installation.md)中说明的信任方式。
