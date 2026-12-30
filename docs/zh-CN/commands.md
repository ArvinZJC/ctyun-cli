# 运行产品命令

[项目首页](../../README.md) · [English](../en/commands.md)

## 检查安装结果

安装产品插件之前，就可以检查版本、查看帮助、生成补全脚本和运行诊断。

```sh
ctyun --version
ctyun help
ctyun help config
ctyun completion zsh
ctyun doctor local
ctyun doctor network
```

运行下方的资源池示例前，请先执行 `ctyun plugin install region` 安装[资源池插件](plugins.md)。

## 查看当前安装版本的帮助

运行 `ctyun region` 查看子命令，再运行 `ctyun region list --help` 查看这条查询支持的选项和列名。用法中的 `{name}` 表示位置参数，`<value>` 表示选项值，方括号内的输入可以省略。

从 `ctyun region list` 的结果中选择资源池 ID。不同命令指定 ID 的方式有所不同。

- **位置参数**：直接运行 `ctyun region show` 会使用配置档案中保存的 ID。产品命令的位置参数不能为空，因此在 Bash 中运行 `ctyun region show ""` 会报错。
- **覆盖配置档案中的设置**：对于 `ctyun ecs instance list` 等命令，可使用 `--region <id>` 为本次操作指定资源池。传入空值（`--region=`）时仍会使用配置档案中保存的 ID。如果脚本必须在指定资源池中执行操作，请在运行命令前检查 ID 是否为空。

要在当前 Bash 会话启用补全，运行 `source <(ctyun completion bash)`。Fish 用户可运行 `ctyun completion fish | source`。Zsh 用户可将 `ctyun completion zsh` 的输出保存为 `fpath` 目录下的 `_ctyun` 文件，再调用 `compinit`。PowerShell 用户可运行 `ctyun completion powershell | Out-String | Invoke-Expression` 加载生成的脚本。产品命令的补全候选项取决于当前可用的插件。

## 产品命令

命令提示确认时，输入 `y` 或 `yes` 继续，直接按回车则取消操作。脚本中如需跳过确认，可使用 `--yes` 或 `-y`。

运行 ECS 示例前，请执行 `ctyun plugin install ecs` 安装插件，并在[配置档案](configuration.md)中保存资源池 ID。请将示例中的实例 ID 换成当前账号查询到的 ID。

```sh
ctyun region list
ctyun --lang zh-CN region list --name 华东1 --cols "资源池 ID,资源池名称,地域编号"
ctyun --lang zh-CN ecs instance list --cols "实例 ID,名称,状态"
ctyun ecs instance list --name api-test01
ctyun ecs instance show c5a7966a-88e7-362b-6e11-c2d8fbfc07ca
```

## 输出与筛选

- `--cols`、`--filter` 和 `--sort` 可使用表格中看到的列名，也兼容稳定列键。列名有歧义时，可使用帮助中显示的完整列名或稳定列键。
- Shell 补全会根据当前命令提示可用的稳定列键。例如，`doctor network` 的补全候选项包含 `duration`，而 `doctor local` 没有这一列。
- 使用表格输出时，CLI 会在请求确认或发送请求前检查列名、筛选语法和排序键。
- 列名含空格或筛选表达式含 shell 特殊字符时，请加引号。例如，`--filter '名称=*'` 匹配名称显示值为字面字符 `*` 的行。

```sh
ctyun ecs instance list --output json
ctyun ecs instance list --table compact
ctyun ecs instance list --table plain
ctyun ecs instance list --no-header
ctyun --lang zh-CN ecs instance list --filter 状态=running --sort "-实例 ID"
```

交互式表格按汉字、英文、Emoji 等内容在终端中的实际显示宽度计算列宽。换行时优先在空白处或常见分隔符（如路径中的斜杠）处断行。输出重定向或通过管道传递时，表格保留自然宽度。

`bordered`、`compact` 和 `plain` 样式共用同一套排版规则。单元格内的 CRLF、LF 和 CR 均表示一次换行。每行从单元格左侧起，每隔 8 个显示列设一个制表位。制表符会展开为空格，直至下一个制表位。这些规则不影响 JSON 或原始输出。

使用 `--output json` 输出格式化的 JSON。如果命令帮助列出的输出格式中包含 `raw`，可使用 `--output raw` 将未经重新格式化的响应正文写入标准输出。此模式不能与表格选项或 `--wait` 同时使用。

下载二进制内容时，使用 `--output raw` 输出字节流，或使用 `--output-file download.bin` 将其保存到新文件。要替换已有的常规文件，请在指定输出文件时加上 `--overwrite`。

## 等待资源或任务状态

等待器需要核心版本 `>=0.5.0 <1.0.0`。在查询命令中使用 `--wait <waiter>`，轮询直到观察到文档定义的目标状态。命令帮助会列出适用的等待器，Shell 补全提供相同选项。如果等待器名称为空、等待器不适用于当前命令，或操作未声明安全轮询元数据，CLI 会在发送请求前报错。轮询会重复执行查询命令，因此应使用之前变更操作返回的资源或任务标识。

```sh
ctyun ecs instance show {instance_id} --wait ecs.instance.running
ctyun vbs backup show --backup-id <backup_id> --wait vbs.backup.available
ctyun hpfs dataflow-task show --task-id <task_id> --wait hpfs.dataflow-task.completed
ctyun evs snapshot list --snapshot-id <snapshot_id> --wait evs.snapshot.available
ctyun ims image show {image_id} --wait ims.image.active
```

等待集合中的单个资源时，必须提供命令帮助要求的资源标识。每次响应都按该标识精确匹配：找不到资源时继续等待，匹配到多个资源时报告错误。

首次响应计为一次轮询。每个等待器规定轮询次数上限和两次轮询之间的等待时间。状态值为 `null` 或未知时，等待器会继续轮询，直到达到上限。一次轮询中的查询可能因重试发出多个 HTTP 请求，每个请求单独计算超时。在 64 位平台上，轮询间隔和单次请求超时的上限均为 9,223,372,036 秒。

CLI 先输出首次响应，再报告等待器的最终状态。表格模式下，两者都写入标准输出。指定 `--output json` 时，标准输出中只有首次响应，等待器状态写入标准错误。最终状态为“失败”或“超时”时，命令退出码保持不变。

## 在脚本中使用查询结果

例如，`ctyun region list` 的 `--name` 选项会将查询参数发送给服务端。表格选项则处理本次请求返回的行。在中文界面中，`--filter '资源池名称=保定'` 按显示值精确匹配，`--filter '资源池名称!=保定'` 排除匹配行。排序按显示字符串比较，在列名前加 `-` 可倒序排列。需要跨界面语言运行的脚本可使用该列的稳定键 `region_name`。

JSON 保留 API 的响应字段。安装资源池插件、配置好凭据并安装 `jq` 后，以下 Bash 管道逐行输出资源池 ID 和名称：

```bash
set -o pipefail
ctyun region list --output json | jq -r '.returnObj.regionList[] | [.regionID, .regionName] | @tsv'
```

如果脚本的后续操作依赖资源就绪，请先检查命令退出码和等待器的最终状态。可以指定 `--lang en-GB`，让不同机器统一输出英文状态标签。
