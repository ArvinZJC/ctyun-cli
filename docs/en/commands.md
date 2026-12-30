# Running product commands

[Project home](../../README-EN.md) · [简体中文](../zh-CN/commands.md)

## Check the installation

You can check the version, read help, generate a completion script and run diagnostics before installing any product plugins.

```sh
ctyun --version
ctyun help
ctyun help config
ctyun completion zsh
ctyun doctor local
ctyun doctor network
```

Install the [Region plugin](plugins.md) with `ctyun plugin install region` before trying the Region examples below.

## Read the help for the installed version

Run `ctyun region` to see its subcommands, then `ctyun region list --help` to see the options and columns for that query. In usage lines, replace `{name}` with a positional argument and `<value>` with an option value. Square brackets mark optional inputs.

Choose a resource pool ID from `ctyun region list`. How you supply it depends on the command.

- **Positional argument** — Run `ctyun region show` to use the ID saved in your profile. Product commands reject empty positional arguments, so `ctyun region show ""` fails in Bash.
- **Profile override** — On commands such as `ctyun ecs instance list`, `--region <id>` overrides the saved ID. An empty override (`--region=`) still uses the saved ID. If a script must target a specific pool, check that the ID is non-empty before running the command.

To enable completion for the current Bash session, run `source <(ctyun completion bash)`. Fish users can run `ctyun completion fish | source`. For Zsh, save `ctyun completion zsh` as `_ctyun` in a directory on `fpath` before calling `compinit`. PowerShell users can load the generated script with `ctyun completion powershell | Out-String | Invoke-Expression`. Product suggestions reflect the plugins available to the CLI.

## Product commands

When a command asks for confirmation, enter `y` or `yes` to proceed. Pressing Enter cancels the operation. Use `--yes` or `-y` in scripts only when you intend to skip confirmation.

For the ECS examples, install the plugin with `ctyun plugin install ecs` and save the resource pool ID in your [profile](configuration.md). Replace the example instance ID with one returned for your account.

```sh
ctyun region list
ctyun --lang en-GB region list --name 华东1 --cols "Region ID,Region Name,Region Code"
ctyun --lang en-GB ecs instance list --cols "Instance ID,Name,Status"
ctyun ecs instance list --name api-test01
ctyun ecs instance show c5a7966a-88e7-362b-6e11-c2d8fbfc07ca
```

## Output and filtering

- `--cols`, `--filter`, and `--sort` accept the column labels shown in the table, while stable column keys remain supported. When labels overlap, use the qualified label shown in help or the stable key.
- Shell completion suggests stable column keys for the selected command. For example, `doctor network` offers `duration`, which is absent from `doctor local`.
- In table mode, the CLI checks column names, filter syntax and sort keys before asking for confirmation or sending the request.
- Quote column labels that contain spaces and filter expressions that contain shell metacharacters. For example, `--filter 'Name=*'` matches a displayed name whose literal value is `*`.

```sh
ctyun ecs instance list --output json
ctyun ecs instance list --table compact
ctyun ecs instance list --table plain
ctyun ecs instance list --no-header
ctyun --lang en-GB ecs instance list --filter Status=running --sort "-Instance ID"
```

Interactive tables measure text by its display width in the terminal, including Chinese characters and emoji. Where possible, lines wrap at whitespace or common separators in values such as paths. Redirected or piped output retains its natural width.

The `bordered`, `compact` and `plain` styles use the same layout rules. Within a cell, CRLF, LF and CR each start a new line. Tabs expand to the next tab stop, every eight display cells from the start of each line. These rules do not affect JSON or raw output.

Use `--output json` for formatted JSON. When the command help lists `raw` as an output format, `--output raw` writes the response body to standard output without reformatting it. You cannot combine raw output with table options or `--wait`.

For binary downloads, use `--output raw` to stream the bytes or `--output-file download.bin` to save them to a new file. To replace an existing regular file, use `--overwrite` with `--output-file`.

## Waiting for resource or task state

Waiters require core `>=0.5.0 <1.0.0`. Use a retrieval command with `--wait <waiter>` to poll until its documented target state is observed. Command help lists applicable waiters, and shell completion offers the same choices. Before sending a request, the CLI rejects an empty waiter name, a waiter for a different command or an operation without safe polling metadata. Polling repeats the retrieval command, so use the resource or task identifier returned by the earlier mutation.

```sh
ctyun ecs instance show {instance_id} --wait ecs.instance.running
ctyun vbs backup show --backup-id <backup_id> --wait vbs.backup.available
ctyun hpfs dataflow-task show --task-id <task_id> --wait hpfs.dataflow-task.completed
ctyun evs snapshot list --snapshot-id <snapshot_id> --wait evs.snapshot.available
ctyun ims image show {image_id} --wait ims.image.active
```

For waits on a collection, provide the resource identifier required by command help. On each poll, the waiter checks the state of the one resource with that exact identifier. It keeps polling if no resource matches and reports an error if multiple resources match.

The first response counts as one poll. Each waiter sets a maximum number of polls and a delay between them. Null and unknown states keep the waiter polling until it reaches the limit. A poll can involve several HTTP requests if the CLI retries the query. The timeout applies to each request separately. On 64-bit platforms, the polling interval and request timeout each support up to 9,223,372,036 whole seconds.

The CLI prints the first response, then reports the final waiter state. In table mode, both go to stdout. With `--output json`, stdout contains only the first response and the waiter state goes to stderr. A final state of `failure` or `timeout` does not change the exit status.

## Use the result in a script

A product option such as `--name` on `ctyun region list` sends a query parameter to the service. Table controls work on the rows returned by that request. In English, use `--filter 'Region Name=保定'` for an exact match or `--filter 'Region Name!=保定'` to exclude that value. Sorting compares displayed strings and a leading `-` reverses their order. For a script that runs in several interface languages, the same column has the stable key `region_name`.

JSON preserves the response fields. For example, with the Region plugin installed and credentials configured, this Bash pipeline prints an ID and a name per row. It also requires `jq`.

```bash
set -o pipefail
ctyun region list --output json | jq -r '.returnObj.regionList[] | [.regionID, .regionName] | @tsv'
```

If a script depends on the resource being ready, check the exit status and the final waiter state before continuing. Use `--lang en-GB` for consistent English state labels across machines.
