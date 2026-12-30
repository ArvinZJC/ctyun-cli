# Storage credentials and file transfers

[Project home](../../README-EN.md) · [简体中文](../zh-CN/storage.md)

## Native storage credentials

The `media-storage` and `classic-object-storage` plugins require core `>=0.5.0 <1.0.0`. Their header-signed `native` commands use `CTYUN_STORAGE_ENDPOINT` (an HTTPS service endpoint without a bucket or path), `CTYUN_STORAGE_AK`, and `CTYUN_STORAGE_SK`. Set `CTYUN_STORAGE_REGION` to the signing region in the service documentation, not an OpenAPI resource-pool ID. `CTYUN_STORAGE_SIGNATURE_VERSION` defaults to `v4`; `v2` does not require a signing region. Use `CTYUN_STORAGE_SECURITY_TOKEN` for temporary credentials in header-signed requests. EOP profile endpoints and credentials are not reused. Media uses path-style bucket addressing; classic uses virtual-host addressing.

For classic storage, `native statistics` uses signing service `s3` and a region such as `cn-mg`; `native tracking` uses `cloudtrail`, and `native iam` uses `sts`, both with a region such as `cn`. Select the endpoint and signing region from the corresponding service documentation. Tracking and IAM require V4. IAM `--tags` accepts a JSON array of `Key`/`Value` objects, and `--tag-keys` accepts a JSON string array. Supply form values unencoded; the CLI URL-encodes them.

## Policy-based uploads

For `ctyun media-storage object post {bucket_name}`, provide `--key` and `--file`. Storage authentication also requires `--storage-access-key` and a Base64-encoded JSON object in `--policy`; supply `--signature` or set `CTYUN_STORAGE_SK` for local V2 signing. If you omit all three storage signing options, the service treats the storage upload as anonymous. This requires a bucket that permits public writes. Gateway requests still use the normal [EOP credentials](configuration.md). Native `object post` uses the same V2 policy inputs and only `CTYUN_STORAGE_ENDPOINT` for routing; `CTYUN_STORAGE_SIGNATURE_VERSION` does not change its policy algorithm. Pass temporary storage credentials with `--security-token`. Both commands accept `--success-action-status` and `--success-action-redirect`. The CLI sends hyphenated names in the gateway form and `success_action_status` and `success_action_redirect` in the native form. Successful redirects are reported without being followed.

## File input and output

Use `--file` or `--document-file` only on commands that declare file inputs. Ordinary values beginning with `@` are not read as files. Native uploads offer `--content-type` and, where supported, `--metadata` as a JSON map of metadata names to string values. Uploads require temporary disk space. The 16 MiB limit applies to XML input documents and to non-binary responses decoded under an explicit transport policy. Binary downloads have no such limit.

Command help lists the available output formats. Use `--output raw` to write the exact response bytes to standard output. You cannot combine it with table controls or waiters.

For binary downloads, choose either `--output raw` or `--output-file <path>`. With `--output-file`, the CLI writes to a temporary file in the destination directory and puts it in place only after the download completes. To replace an existing regular file, add `--overwrite`. The CLI refuses to replace a symbolic link.

## Pagination and waiters

For native Media Storage commands, read the continuation markers with `--output raw` or `--output json` and pass them to the next request. The object availability waiter recognises valid restored objects and non-archived objects. Tracking waiters check whether logging is enabled or disabled, not whether log delivery is healthy.

## List objects and download one file

Install the Media Storage plugin with `ctyun plugin install media-storage`. Set the native endpoint, storage credentials and signing region described above. Replace `{object_name}` with an existing object key and quote it if it contains spaces.

Replace `{bucket}` and sample names such as `testBucket` in command help with a bucket you can read. Native commands require 3 to 63 characters drawn from lower-case ASCII letters, digits, hyphens and full stops. The name must begin and end with a letter or digit. The CLI rejects IP addresses and names containing `..`, `.-` or `-.`.

```sh
ctyun media-storage native object list {bucket} --max-keys 10
ctyun media-storage native object show {bucket} {object_name} --output-file download.bin
```

The first command requests a page of up to ten keys. The second writes the object bytes to a local file. Choose an unused filename, or pass `--overwrite` when you intend to replace an existing file.
