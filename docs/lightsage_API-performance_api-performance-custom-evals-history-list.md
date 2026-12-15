## lightsage API-performance api-performance-custom-evals-history-list

List Custom Eval History

### Synopsis

List custom eval history rows for the organization.

Use `custom_eval_id` to retrieve the evaluated run history for one custom
eval prompt. The public API hides infrastructure-error rows, matching the
non-admin dashboard behavior.

```
lightsage API-performance api-performance-custom-evals-history-list [flags]
```

### Examples

```
  lightsage API-performance api-performance-custom-evals-history-list
```

### Options

```
      --category-id string      string value
      --custom-eval-id string   Optional custom eval ID to filter history rows.
  -h, --help                    help for api-performance-custom-evals-history-list
  -l, --limit int               integer value (default 25)
      --offset int              integer value
  -r, --result-filter string    options: all, passed, failed (default "all")
      --search string           string value
      --sort-by string          options: time, use_case, target, result, score, tool_calls, latency (default "time")
      --sort-dir string         options: asc, desc (default "desc")
  -t, --target-key string       string value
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

* [lightsage API-performance](lightsage_API-performance.md)	 - Operations for API-performance
