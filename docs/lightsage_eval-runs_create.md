## lightsage eval-runs create

Create Eval Run

### Synopsis

Start a durable eval run and return the parent job ID to poll.

For prompt evals, provide explicit `targets` to override the configured
prompt targets, or omit `targets` to use the organization's configured
scheduled prompt targets. For API Performance evals, explicit `targets` or
`models` override the stored configuration; when omitted, Lightsage uses
configured scheduled targets or legacy configured models. Custom eval runs
use `custom_eval_ids` when provided, otherwise the configured custom eval
set for the organization.

For API Performance source types backed by a source (`rest_api`, `sdk`, or
`cli`), provide `source_id` from `api-performance sources list`, or omit it
when `operation_ids`, `eval_ids`, or the requested `source_type` identify a
single source. `operation_ids` are Lightsage API Performance operation IDs,
not OpenAPI operationId strings.

Every run is queued through the durable job queue. The response `id` is the
`eval_run_id` to pass to `GET /v1/eval-runs/{eval_run_id}`. When Lightsage can
determine the runnable work, the response also includes `dispatch_id` and
initial queued progress for the child jobs.

```
lightsage eval-runs create [flags]
```

### Examples

```
  lightsage eval-runs create --request '{"type":"api_performance","source_type":"cli"}'
```

### Options

```
  -h, --help             help for create
      --request string   Request body as JSON [required]. Can also be provided via stdin.
```

### Options inherited from parent commands

```
      --agent-mode                      Enable structured errors and default TOON output for AI coding agents. Automatically enabled when a known agent environment is detected (CLAUDE_CODE, CURSOR_AGENT, etc.). Use --agent-mode=false to disable.
      --color string                    Control colored output: auto (color when output is a TTY), always, or never. Respects NO_COLOR and FORCE_COLOR env vars. (default "auto")
  -d, --debug                           Log request and response diagnostics to stderr
      --dry-run                         Preview the request that would be sent without executing it (output to stderr)
  -H, --header stringArray              Set a custom HTTP request header (format: "Key: Value"). Can be specified multiple times.
      --include-headers                 Include HTTP response headers in the output
  -q, --jq string                       Filter and transform output using a jq expression (e.g., '.name', '.items[] | .id')
      --lightsage-api-key-auth string   API Key
      --no-interactive                  Disable all interactive features (auto-prompting, explorer auto-launch, TUI forms)
  -o, --output-format string            Specify the output format. Options: pretty, json, yaml, table, toon. (default "pretty")
      --server string                   Select a server by index (for indexed servers) or name (for named servers)
      --server-url string               Override the default server URL
      --timeout string                  HTTP request timeout (e.g., 30s, 5m, 100ms)
      --usage                           Print the CLI Usage schema in KDL format
```

### SEE ALSO

* [lightsage eval-runs](lightsage_eval-runs.md)	 - Operations for eval-runs
