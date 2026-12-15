## lightsage API-performance api-performance-diagnose

Diagnose Eval Runs

### Synopsis

Diagnose Eval Runs

```
lightsage API-performance api-performance-diagnose [flags]
```

### Examples

```
  lightsage API-performance api-performance-diagnose
```

### Options

```
      --body string           Request body as JSON (alternative to individual flags). Can also be provided via stdin.
  -f, --format-param string   Report format to include in the response. (options: json, markdown, md) (default "json")
  -h, --help                  help for api-performance-diagnose
  -i, --include-examples      boolean flag (default true)
  -m, --max-examples int      integer value (default 10)
  -s, --since string          Lookback window, such as 20d, 72h, or an ISO timestamp. (default "20d")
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
