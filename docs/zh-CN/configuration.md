# 凭据、配置档案与诊断

[项目首页](../../README.md) · [English](../en/configuration.md)

调用天翼云 OpenAPI 时，`ctyun` 优先从进程环境读取各项凭据。[原生存储命令](storage.md)使用独立的凭据。

```sh
export CTYUN_AK=...
export CTYUN_SK=...
```

如果某个凭据环境变量缺失，`ctyun` 会先从所选配置档案读取对应的 `ak` 或 `sk`，再回退到全局配置。实时请求只要使用了配置中的任一凭据，`ctyun` 就会向标准错误输出（stderr）写入提醒。设置 `CTYUN_WARN_CONFIG_CREDENTIALS=0` 可关闭当前进程的提醒。要默认关闭提醒，请运行 `ctyun config set warn_config_credentials false`。如果某个配置档案显式开启了提醒，可在该命令末尾加上 `--profile <name>` 来修改该档案的设置。

## 配置与配置档案

CLI 优先使用 `--config` 指定的路径。省略该选项时，CLI 会读取 `CTYUN_CONFIG`。如果这个环境变量未设置或为空，CLI 会使用 `~/.ctyun/config.json`。可以运行 `ctyun config path` 核对实际使用的路径。

请使用普通文件保存配置。在 macOS 和 Linux 上，如果配置路径指向没有写入端的命名管道，需要读取配置的命令会报错并退出。

手动编辑 JSON 文件时，请以 UTF-8 编码保存。如果 Unicode 转义序列中有未配对的代理项，请将其替换为原本要输入的字符。请将凭据字段 `ak` 和 `sk` 放在顶层或直接放在某个配置档案中。CLI 会拒绝 `a_k`、`s_k` 等写法。请先在文件中更正字段名，再重试。

`--profile` 优先于 `active_profile`。两者都未设置时，如果仅有一个配置档案，CLI 会自动选用它。如果有多个，请用 `--profile` 指定一个，或设置当前配置档案。要使用默认路径或配置档案，请省略相应的选项。如果为 `--config` 或 `--profile` 传入空值，命令会报错并停止执行。

默认资源池、自定义 API 端点和请求超时来自选定的配置档案。要查看某项设置的实际来源，请运行 `ctyun config explain {key}`。

常用环境变量：

| 变量                            | 用途                                                               |
|---------------------------------|--------------------------------------------------------------------|
| `CTYUN_CONFIG`                  | 覆盖配置文件路径                                                   |
| `CTYUN_AK`                      | 实时请求使用的天翼云 AK                                            |
| `CTYUN_SK`                      | 实时请求使用的天翼云 SK                                            |
| `CTYUN_LANGUAGE`                | 覆盖界面语言，可设为 `zh-CN`、`en-US` 或 `en-GB`                   |
| `CTYUN_WARN_CONFIG_CREDENTIALS` | 设为 `0` 可关闭使用配置中 AK/SK 时的提醒                           |
| `CTYUN_WARN_DEPRECATED`         | 设为 `0` 可关闭使用已弃用命令、选项或输出字段时的提醒              |
| `CTYUN_PLUGIN_SOURCE`           | 插件安装、搜索和更新的默认来源，可设为 `auto`、`github` 或 `gitee` |
| `CTYUN_UPGRADE_SOURCE`          | 核心更新的默认来源，可设为 `auto`、`github` 或 `gitee`             |

安全建议：

- 优先使用环境变量传入 AK/SK；如果写入配置文件，请不要提交到仓库，并限制文件权限。
- 不要把 AK/SK 写入脚本、命令历史或日志。
- 为 `ctyun` 使用最小权限的 IAM 用户 AK/SK，并定期轮换。
- 避免在共享机器或 CI 日志中暴露环境变量。
- 分享日志前请先检查内容。CLI 会在 `--debug` 输出的 HTTP 诊断信息和错误详情中遮蔽已知的凭据字段、PEM 格式的私钥和 KMS 明文。其他字段和自由文本中仍可能含有敏感信息。命令的 JSON 输出保持不变。

下表列出各配置键的适用范围。运行 `ctyun config set --help` 可查看可用值和固定默认值。

| 适用范围 | 配置键 |
|---|---|
| 仅限全局 | `active_profile` |
| 仅限配置档案 | `region`、`language`、`endpoint_url`、`timeout_seconds` |
| 全局或配置档案 | `ak`、`sk`、`warn_config_credentials`、`warn_deprecated` |

在测试或私有环境中，可通过 `endpoint_url` 自定义 API 端点。该设置对使用此配置档案的所有 OpenAPI 请求生效。请填写包含主机名的 HTTP 或 HTTPS 基础 URL，可保留路径前缀，例如 `https://api.example.test/gateway`。为便于 CLI 追加各操作的路径，URL 中不得包含查询字符串或片段。即使本地测试使用 HTTP，`ctyun doctor local` 和 `ctyun doctor network` 仍要求该端点使用 HTTPS 才能通过检查。原生存储命令使用独立的端点。

```json
{
  "profiles": {
    "prod": {
      "region": "81f7728662dd11ec810800155d307d5b"
    }
  }
}
```

可通过非交互命令查看和更新配置：

```sh
ctyun config path
ctyun config show
ctyun config explain
ctyun config explain region --output json
ctyun config set region 81f7728662dd11ec810800155d307d5b --profile prod
ctyun config profile use prod
```

如需将凭据保存到该配置档案，使用标准输入传入密钥。以下命令会将当前终端环境中已有的凭据写入配置文件。

```sh
printf '%s\n' "$CTYUN_AK" | ctyun config profile set-secret prod ak --from-stdin
printf '%s\n' "$CTYUN_SK" | ctyun config profile set-secret prod sk --from-stdin
```

`set-secret` 会去掉输入末尾的换行符。如果剩余内容为空或含有无效的 UTF-8 字节序列，命令会报错并保留原有配置。要删除已保存的凭据，请使用 `ctyun config profile unset prod ak` 或 `ctyun config profile unset prod sk`。删除后，全局配置中的对应凭据可能会生效。

`ctyun config show` 以 JSON 格式显示文件中 CLI 能识别的配置项，省略未设置的值。已保存的 AK/SK 会以 `aa*****dd` 这样的掩码形式显示。如果凭据长度不超过四个字节，或掩码会截断 UTF-8 字符，CLI 就只显示 `*****`。`ctyun config explain` 显示生效的设置及其来源。对于 AK/SK，该命令只显示各项凭据是否已配置及其来源，不显示凭据值的任何部分。

如果你在 JSON 文件中添加了 `notes` 等元数据字段，CLI 会在修改配置或切换配置档案时保留这些字段。`ctyun config show` 不显示这些额外字段。删除配置档案时，该档案的元数据也会一并删除。

使用 `ctyun doctor local` 检查配置、凭据、资源池设置和已安装插件，不访问网络或修改本地状态。它会输出所有独立检查结果；存在失败项时退出码为 1，只有警告或跳过项时为 0。使用 `ctyun doctor network` 检查在线下载源和 API 端点。

要删除单个配置档案，请运行 `ctyun config profile reset {name}`。其他配置档案和全局设置会保留。如果删除的是当前启用的配置档案，CLI 会清除 `active_profile`。

即使指定了 `--profile`，`ctyun config reset` 也会重置**整个配置文件**。确认后，CLI 会在配置文件所在目录创建备份，再删除原文件。备份依次尝试 `.bak`、`.bak.2`、`.bak.3` 等后缀，使用第一个未被占用的名称。两条重置命令都可以用 `--yes` 或 `-y` 跳过确认。

备份保留原文件的全部内容，包括已保存的凭据。请像保护当前配置文件一样保护备份。

保存或重置期间，如果配置文件被修改或所在目录被移动，命令可能会提示冲突。重置时，如果备份在原文件删除前被修改，命令也可能会提示冲突。重试前，请先运行 `ctyun config path` 核对路径，再用 `ctyun config show` 查看已保存的配置，并检查同一目录中是否有备份。

## 语言

支持的语言为 `zh-CN`、`en-US` 和 `en-GB`。语言选择顺序为 `--lang`、`CTYUN_LANGUAGE`、配置档案中的 `language`、系统语言；无法匹配时默认 `zh-CN`。

## 切换不同环境的配置档案

经常使用多个资源池或环境时，可以分别建立配置档案。请将示例 ID 换成当前账号可见的资源池 ID。以下命令创建或修改名为 `staging` 的档案，仅在一次检查中指定该档案，最后再将其设为后续命令的默认档案。

```sh
ctyun config profile set staging region 81f7728662dd11ec810800155d307d5b
ctyun config profile list
ctyun --profile staging config explain region
ctyun config profile use staging
```

切换档案后若仍像在使用另一个账号，运行 `ctyun --profile staging config explain ak`，再将键换为 `sk` 查询来源。环境变量的优先级仍高于档案配置。Windows PowerShell 使用 `$env:CTYUN_AK` 和 `$env:CTYUN_SK` 访问环境变量，凭据可通过当前终端或 CI 作业的密钥管理方式注入。

## 根据现象排查

| 现象 | 检查方法 |
|---|---|
| 生效的资源池、配置档案或文件与预期不符 | 在运行命令的同一个终端执行 `ctyun config path` 和 `ctyun config explain` |
| 本地设置或已安装插件异常 | 运行 `ctyun doctor local`，逐项查看失败的检查 |
| 插件源或 API 端点无法访问 | 运行 `ctyun doctor network`，使用 `--source github` 或 `--source gitee` 可单独检查镜像 |
| 服务可达，但拒绝查询 | 核对凭据来源、账号对该操作的权限，以及服务在该资源池的可用性 |
