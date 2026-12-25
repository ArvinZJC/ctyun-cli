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
- `ctyun plugin reinstall` 使用所选来源和通道中的版本重装已安装的插件，即使该版本与当前版本相同或更低。指定 `--all` 时，命令会尝试重装所有已安装插件，在所选通道中找不到的插件会逐个计为失败。如果已安装的插件来自不同通道，请按通道分别指定要重装的插件名。
- `ctyun plugin update` 只安装 SemVer 优先级更高的版本。
- 安装、重装、更新、删除和核心升级在交互式终端中通过 stderr 显示进度，完成后只向 stdout 输出一条汇总；重定向或管道场景不会输出进度控制字符。

```sh
ctyun plugin reinstall region --source auto
ctyun plugin reinstall hpkv --source auto --channel beta
ctyun plugin update --all --source auto
ctyun plugin update --all --source auto --channel beta
```

要安装所选通道中所有尚未安装的插件，使用 `ctyun plugin install --all` 并指定通道。要移除指定插件，运行 `ctyun plugin remove hpkv region` 并按提示确认。在脚本中已明确需要移除时，可加 `--yes`。

## 检查更新或排查找不到命令的问题

- 运行 `ctyun plugin list --updates --channel beta` 检查已安装的插件是否有更新的 beta 版本。要仅更新 HPKV 插件，运行 `ctyun plugin update hpkv --channel beta`。
- 默认情况下，`ctyun plugin list --updates` 为每个有更新的插件输出一条提示，所选通道没有可用更新时不输出任何内容。指定 `--output json` 可获取更新列表，没有匹配项时返回空数组 `[]`。指定 `--output table` 或使用 `--cols plugin,installed_version,version` 等表格选项可输出表格。列键与 `ctyun plugin list --available` 相同。
- 搜索不到产品时，使用 `--channel all` 再查一次。如果帮助中找不到产品命令，先核对本地插件列表，再按目录所列通道安装相应插件。
- 安装时提示核心版本不兼容，可运行 `ctyun --version` 和 `ctyun update --check` 检查版本与更新。无法获取索引时，运行 `ctyun doctor network --source github` 检查该镜像的连通性，或指定 `gitee` 检查另一镜像。
