# 查找与管理插件

[项目首页](../../README.md) · [English](../en/plugins.md)

新安装的 `ctyun` 包含核心命令。你可以在配置云凭据之前浏览并安装所需的产品插件。

## 选择插件与通道

在[产品插件目录](catalogue.md)中查找产品对应的命令前缀和发布通道。例如，资源池插件使用 `stable`，HPKV 插件使用 `beta`。运行 `ctyun plugin list --available --channel all` 可查看所选镜像已发布的插件，运行 `ctyun plugin list` 可查看当前用户已经安装的插件。默认安装目录为 `~/.ctyun/plugins`。

如果已安装的预发布插件在[产品插件目录](catalogue.md)中已转为 `stable`，请单独更新该插件，省略通道选项。例如，运行 `ctyun plugin update vpc` 可将 VPC 从测试版更新至稳定版。

## 安装、修复或更新插件

```sh
ctyun plugin search hpkv --source auto --channel beta
ctyun plugin list --available --source auto
ctyun --lang zh-CN plugin list --available --cols 插件,质量,状态 --filter 状态=可安装 --source auto
ctyun plugin install region --source auto
ctyun plugin install hpkv --source auto --channel beta
ctyun plugin list
```

### 发布源、通道与搜索

- 搜索插件、列出可用插件、安装、重装、检查更新和更新插件时，均可指定 `--source` 和 `--channel`。要使用默认设置，请省略相应的选项。显式传入空值会报错。
- `ctyun plugin list` 会列出所有通道中已安装的插件。要只查看已安装的 beta 版插件，请运行 `ctyun plugin list --filter channel=beta`。使用 `--available` 或 `--updates` 时，`--channel` 用于选择要查询的插件源通道。
- 默认通道为 `stable`。如需预发布版，请指定 `--channel beta` 或 `--channel alpha`。只有 `ctyun plugin list --available` 和 `ctyun plugin search` 支持 `--channel all`。
- `ctyun plugin list --available` 会列出所选镜像中的插件及其本地安装状态。
- `ctyun plugin search` 支持模糊搜索，并遵循表格/JSON 输出控制。

### 安装、重装与更新的区别

- `ctyun plugin install` 会跳过已安装的插件。
- `ctyun plugin reinstall` 使用所选来源和通道中的版本重装已安装的插件，即使该版本与当前版本相同或更低。同一条命令中，插件按名称首次出现的顺序重装，重复的名称只处理一次。指定 `--all` 时，命令会尝试重装所有已安装插件，在所选通道中找不到的插件会逐个计为失败。如果已安装的插件来自不同通道，请按通道分别指定要重装的插件名。
- `ctyun plugin update` 只安装 SemVer 优先级更高的版本。如果所选通道没有指定插件的发布版本，按名称更新会报错。使用 `--all` 时，命令会保留这类插件，并将其计入“已是最新”的数量。请分别检查你使用的各个通道。

插件安装、重装、更新、删除以及核心升级完成后，命令会向 stdout 输出一条汇总。仅当 stderr 连接到终端时，命令才会显示进度。只将 stdout 接入管道时，终端仍会显示进度。将 stderr 重定向到文件或接入管道即可关闭进度显示。

```sh
ctyun plugin reinstall region --source auto
ctyun plugin reinstall hpkv --source auto --channel beta
ctyun plugin update --all --source auto
ctyun plugin update --all --source auto --channel beta
```

要安装所选通道中所有尚未安装的插件，使用 `ctyun plugin install --all` 并指定通道。要移除指定插件，运行 `ctyun plugin remove hpkv region` 并按提示确认。在脚本中已明确需要移除时，可加 `--yes`。

### 修复无法加载的插件

`ctyun plugin update` 和 `ctyun plugin reinstall` 都需要先加载已安装的插件。如果插件命令无法加载，但插件清单有效且名称与目录名一致，请先备份本地改动，再移除插件并从相应通道重新安装。

以下两个插件的早期测试版使用了核心保留的选项名。如果仍在使用核心 `0.5.3`，请在升级核心前运行表中对应的更新命令。如果核心已拒绝加载插件，请运行 `ctyun plugin remove cloud-assistant` 或 `ctyun plugin remove ecs`，确认移除后再运行对应的安装命令。

| 受影响的插件版本 | 升级核心前更新 | 移除后安装 |
|---|---|---|
| `cloud-assistant` `0.1.0-beta.1` 至 `0.1.0-beta.3` | `ctyun plugin update cloud-assistant --channel beta` | `ctyun plugin install cloud-assistant --channel beta` |
| `ecs` `0.1.0-beta.1` 至 `0.1.0-beta.4` | `ctyun plugin update ecs` | `ctyun plugin install ecs` |

在脚本中，请用 `--execution-timeout` 设置云助手命令的执行时限，用 `--request-sort` 指定 ECS 实例和专属宿主机列表的服务端排序字段。HTTP 请求超时仍用 `--timeout` 设置，本地表格排序仍用 `--sort`。

无论按名称移除插件，还是运行 `ctyun plugin remove --all`，CLI 都会逐个检查插件清单。如果清单缺失、无效或其中的插件名与目录名不一致，命令会保留该目录，报告失败并继续处理其他插件。请先检查目录内容，再将其移出插件安装目录。

检查通过后，`ctyun` 会先将插件移出已安装插件列表，再删除文件。如果移除或替换插件时清理文件失败，请运行 `ctyun plugin list` 查看当前安装的插件及其版本。错误信息可能会提到类似 `.region-old-123` 的目录。请等待其他插件操作结束，检查该目录的内容后再删除残留文件。

## 检查更新或排查找不到命令的问题

- 运行 `ctyun plugin list --updates --channel beta` 检查已安装的插件是否有更新的 beta 版本。要仅更新 HPKV 插件，运行 `ctyun plugin update hpkv --channel beta`。
- 默认情况下，`ctyun plugin list --updates` 为每个有更新的插件输出一条提示，所选通道没有可用更新时不输出任何内容。指定 `--output json` 可获取更新列表，没有匹配项时返回空数组 `[]`。指定 `--output table` 或使用 `--cols plugin,installed_version,version` 等表格选项可输出表格。列键与 `ctyun plugin list --available` 相同。
- 搜索不到产品时，使用 `--channel all` 再查一次。如果帮助中找不到产品命令，先核对本地插件列表，再按目录所列通道安装相应插件。
- 如果插件安装路径已被文件或符号链接占用，`ctyun` 会保留原有文件或链接，即使按名称运行 `ctyun plugin remove` 也不会删除它。请先检查文件内容或链接目标，确认安全后再将其移到其他位置并重试。
- 安装时提示核心版本不兼容，可运行 `ctyun --version` 和 `ctyun update --check` 检查版本与更新。无法获取索引时，运行 `ctyun doctor network --source github` 检查该镜像的连通性，或指定 `gitee` 检查另一镜像。
