# Authoring and reviewing plugins

[Project home](../../README-EN.md) · [简体中文](../zh-CN/plugin-authoring.md)

## Trace a command through its bundle

Use `ctyun region list --name 保定` to see how a command reaches the API. To add another product command, follow the same links between metadata files.

| File in the Region bundle | What the command uses |
|---|---|
| [plugin.json](../../plugins/region/plugin.json) | Declares the plugin name, release channel, quality, supported core range, API endpoint, URI scope and fingerprint of the promoted source |
| [commands.json](../../plugins/region/commands.json) | Binds the visible words `region list` to an operation and table, maps `--name` to parameter `regionName` and names its fixture |
| [apis.json](../../plugins/region/apis.json) | Declares a retryable `GET /v4/region/list-regions`; the query field `regionName` receives `$param.regionName` |
| [tables.json](../../plugins/region/tables.json) | Reads `returnObj.regionList`. Each row's `regionID` becomes the stable column `region_id`, displayed as "Region ID" in English |
| [i18n](../../plugins/region/i18n) | Supplies descriptions of the command and its parameter in each supported language |
| [fixture](../../plugins/region/fixtures/region-list.json) | Supplies the recorded envelope and rows for offline verification |
| [waiters.json](../../plugins/region/waiters.json) | Holds polling definitions for commands with documented terminal states. Region has none |

From the repository root, run the same lookup in table and JSON modes. In the fixture table, the parameter selects the matching row. JSON exposes the recorded envelope, including the other row. For a live call, the service receives the query parameter.

```sh
go run ./cmd/ctyun plugin lint ./plugins/region
go run ./cmd/ctyun region list --offline --name 保定
go run ./cmd/ctyun region list --offline --name 保定 --output json
```

In `plugin.json`, set `requires.ctyun` to a space-separated list of version bounds, such as `>=0.5.0 <1.0.0`. Use `>=` for an inclusive minimum and `<` for an exclusive upper bound. Give each bound a full semantic version.

Give each command a distinct path. Renaming a placeholder from `{id}` to `{name}` does not distinguish two paths. For paths of equal length, the first match wins. Declare `sample list` before `sample {id}` so the latter does not capture `list` as an ID. The loader rejects a path if an earlier command already matches every possible value of its arguments.

Check `ctyun --help` for built-in command names, global options and their aliases. A product command cannot start with a built-in command name or alias. Plugin flags cannot reuse global options, their aliases or the development options `--offline`, `--fixture` and `--bundled`.

Within a command, keep positional argument names unique and give each option its own parameter name and flag. A flag cannot contain `=`, which separates an option from its value. For example, to send a request field named `filter`, keep the parameter name `filter` and set `flag` to `server-filter`. This leaves `--filter` available for local table filtering.

For live OpenAPI calls, set `api.endpoint_url` in the manifest to an HTTPS base URL with a host and an optional path prefix. Omit query strings and fragments. Use `{name}` for a matching argument in an HTTP path and `$arg.<name>` to reference it in request fields. The core escapes each substituted value as one path segment.

For a request field bound to `$profile.region`, expose the optional `--region` override. Set its `target` to the field name, including the part name for a multipart form. If the command already takes `{region_id}`, omit `--region`.

A trailing `{region_id}` can default to the profile when a query parameter, header or body field uses `$arg.region_id` and the HTTP path does not require it. If omitting the argument selects another complete command, that command takes precedence. Supply the region ID to select the longer command.

Keep request keys and payload values as published. Declare each field once per request location. The same name can appear in both the query and the body. Check that each `$arg.<name>` or `$param.<name>` reference in a request map matches an argument or parameter declared by a command for that operation.

The CLI ignores case when checking for duplicate header names or multipart field names. It checks names produced by expanding a map, including native storage metadata, when it builds the request. Leave headers such as `Host`, `Content-Length` and `Eop-Authorization` to the HTTP client. When using `request.encoding`, use `content_type` for any media type override and let the encoder set the `Content-Type` header.

For a form submission, set `request.encoding` as well as `content_type`. The CLI otherwise encodes mapped body fields as JSON. Use `form` for URL-encoded fields or `multipart` with ordered `request.parts` for multipart data. The encoder adds the multipart boundary. Check the outgoing request with a test transport because a response fixture alone cannot verify the encoding.

When a header carries a JSON object, set the option's `value_type` to `json`. The CLI removes formatting whitespace from multiline JSON before sending it as a single header value. Header values cannot contain line breaks or other ASCII control characters except horizontal tabs.

If an operation can return useful data with `statusCode` 900, set `required_path` in its `accepted_statuses` rule to the path of a result field. For example, the [Region demand check](../../plugins/region/apis.json) requires `returnObj.satisfied`. Both `true` and `false` answer the query. A missing or null field fails the check. The loader rejects paths such as `statusCode`, `success`, `message` and `httpresult.statusCode` because an error response can contain them even when it has no result.

Choose the table key and localised labels according to what the field means in that operation. Mark state-changing commands that require confirmation in the command metadata.

## OpenAPI catalogue workflow

The OpenAPI catalogue pipeline is a developer tool. It is not exposed as a user command and is not included in core or plugin release artefacts. It starts from normalised JSON input and stores upstream evidence in `openapi-catalogs/<name>/source.json`:

```sh
go run ./tools/openapi harvest <name> --input path/to/normalized-source.json
go run ./tools/openapi normalize-labels <name>
go run ./tools/openapi diff <name>
go run ./tools/openapi generate <name>
go run ./tools/openapi review <name>
```

The [product coverage inventory](../../openapi-catalogs/product-coverage.json) compares promoted commands with the official product catalogue, including cross-product references, reviewed equivalent APIs, excluded APIs, and confirmed documentation blockers. Equivalent coverage uses the target product endpoint and response contract; it does not claim support for the older catalogue's response shape. The [official API review](../../openapi-catalogs/official-review.json) records the latest full-plugin check, evidence-backed updates, retained documentation gaps, and endpoint blockers.

Product-level records detail API gaps, source corrections or waiter limitations for [EIP](../../openapi-catalogs/eip/coverage.json), [PostgreSQL](../../openapi-catalogs/rds-postgresql/coverage.json), [Redis](../../openapi-catalogs/redis/coverage.json) and [MongoDB](../../openapi-catalogs/mongodb/coverage.json).

Update plugins in four stages: prepare the evidence, review the generated draft, check lifecycle waiters, then promote the accepted result.

### 1. Update the source evidence

Keep these files under `openapi-catalogs/<name>/`:

| File                                | Purpose                                                       | Git policy                     |
|-------------------------------------|---------------------------------------------------------------|--------------------------------|
| `source.json`                       | Current upstream evidence, API scope and metadata to generate | Track                          |
| `baseline.json`                     | Last accepted snapshot used to validate the promoted plugin   | Track; updated by promotion    |
| `draft/`, `changes.md`, `review.md` | Generated bundle, change report and review results            | Ignore; regenerate when needed |

Each catalogue file must contain a single JSON object whose `product.plugin_name` matches `<name>`. A newer `source.json` may differ from `baseline.json` while changes await review. Until promotion, validate the existing plugin's source fingerprint and API scope against `baseline.json`. Git records the change history.

Start with the CTyun product and service index. For each service, enumerate every entry in `ctapiDocumOut/queryByserviceId/{serviceId}` and fetch each menu. Record its upstream label, ID, URL and operation count. Compare the promoted API IDs with the union of relevant menus, including secondary catalogues and operations owned by another product. Record a failed fetch as unverified. Mark an operation unlisted only after every relevant menu has been checked. Record deprecation separately, using the published notice and its exact scope.

Use the documentation URL's `sid` for `product.ctyun_product_id` and its `vid`, when present, for `product.source_revision`. A revision identifier is a provenance hint. Compare the captured request and response contracts even when that identifier stays the same.

When updating `source.json`:

- Declare the supported API URI ranges in `product.api_scope`. Generation, review and promotion must stay within those ranges.
- Capture complete request examples in `request_example` and individual parameter values in `example`. If upstream provides no usable example, confirm that gap during review and record `example_unavailable`.
- Preserve the evidence for recommended alternative APIs. A recommendation without deprecation or shutdown wording must not become a deprecation warning.

### 2. Generate and review the draft

Run `diff`, `generate` and `review` to rebuild the local outputs. The `normalize-labels` command corrects the capitalisation of known technical terms and applies reviewed phrases in `source.json`. Resolve any remaining label findings before promotion.

Run the draft and compare its behaviour with the source catalogue. Check the API contract, command bindings, help, examples and fixtures.

- Ordinary JSON fixtures and HTTP response fixtures must match captured source evidence. Missing or changed fixture data blocks review.
- If a response header occurs more than once, put its values in one array in the order received. Splitting them across keys that differ only in case loses that order and causes the CLI to reject the fixture.
- Keep only the declared response files in `draft/fixtures/` and the three supported language files in `draft/i18n/`. Promotion copies both directories into the plugin. Review rejects unexpected files, including old fixtures and review notes. Keep the empty `fixtures/` directory when no operation has a usable response example.
- Keep table row selectors, column keys and paths, and column deprecation metadata consistent with the source catalogue. You can change the layout and default columns during review.
- Examples must add something beyond the Usage line: concrete arguments, meaningful options, structured values or other behaviour. Examples that only repeat the command path, including unresolved path placeholders, are rejected.
- Check that the draft includes a command description in each supported language. Rewrite mechanically assembled English descriptions. Check examples for missing required options, undeclared options and values that do not match their parameter types.
- Generate recommendation help only when the target resolves to a tracked, promoted CLI command. Otherwise, retain the unresolved evidence in `source.json`. Cross-plugin references are soft dependencies at load time, but release checks require an exact, non-deprecated target and reject recommendation cycles.

If an API has a clear response contract but no usable successful response example, set `fixture_unavailable` with the reason. Keep the command, response validation and original evidence; do not invent a success fixture. The command cannot use `--offline` or `--fixture`, and the missing example cannot serve as waiter evidence. For downloads, declare the documented success `media_type` on the response variant so an HTTP-200 error envelope is not saved as a file.

### 3. Check lifecycle waiters

At each review, assess whether asynchronous operations have a safe retrieval command with documented terminal states. Bind a waiter only to a non-dangerous, explicitly retryable retrieval operation. Record missing state evidence or resource-identifying inputs as gaps instead of guessing when an operation is complete.

Keep waiter definitions and their upstream evidence in the catalogue's `waiters` map. Review rejects waiter definitions that differ from the source catalogue. Promotion preserves accepted definitions. If you change the definitions, regenerate and review the draft before promotion. Test the real bundle offline for response shape, terminal outcomes, and command-specific help and completion.

<details>
<summary>Waiter metadata reference</summary>

| Field                              | Requirement                                                                                                                              |
|------------------------------------|------------------------------------------------------------------------------------------------------------------------------------------|
| `commands`                         | Explicit bindings to exact command IDs                                                                                                   |
| `path` or `xml_path`               | JSON state path, or an absolute namespace-aware XML path selecting exactly one scalar element; XML paths cannot use collection selectors |
| `success`, `failure`               | Documented terminal values; leave both failure fields empty when no failure condition is documented                                              |
| `success_values`, `failure_values` | Additional documented terminal values when needed                                                                                        |
| `max_attempts`, `interval_seconds` | Positive attempt limit and polling interval in seconds                                                                                   |
| `evidence`                         | Source and meaning of the documented states                                                                                              |

For collection responses, add a `selector`: `path` locates the collection, `key` identifies each row, and `value` references an existing `$arg.<name>` or scalar string/integer `$param.<name>`. The state path is relative to the selected row. Check every captured row, preserve exact numeric identities, and keep null or unknown states pending. If a unique identity input is unavailable, record the blocker.

</details>

### 4. Promote the accepted draft

Before promotion, confirm that review passes and the declared quality (`generated`, `reviewed` or `curated`) accurately describes the plugin.

Generation derives `source_fingerprint` from `source.json`. For existing plugins, it preserves the promoted version, channel, quality and core compatibility range, raising the minimum core version when required:

| Metadata feature | Minimum core version |
|------------------|----------------------|
| Basic generated bundle | `0.3.1` |
| Non-string request-body parameters | `0.4.0` |
| Waiters, explicit transport policies, native storage, downloads or XML response tables | `0.5.0` |
| Independent request-header, query and body bindings | `0.5.1` |

Promote the reviewed draft to update the plugin metadata and save the accepted catalogue in `baseline.json`. The tool serialises the catalogue again, so empty or optional fields can differ from their representation in `source.json`.

```sh
go run ./tools/openapi promote <name>
```

Use regular files and directories for the draft and promotion targets. If copying the plugin or writing the baseline fails, the tool tries to restore the previous plugin. If restoration also fails, the error identifies the backup directory. Recover the affected files from there and check the plugin against `baseline.json` before retrying.
