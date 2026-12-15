## lightsage API-performance api-performance-custom-evals-update

Update Custom Eval

### Synopsis

Update Custom Eval

```
lightsage API-performance api-performance-custom-evals-update [flags]
```

### Examples

```
  lightsage API-performance api-performance-custom-evals-update --custom-eval-id <id>
```

### Options

```
      --body string                      Request body as JSON (alternative to individual flags). Can also be provided via stdin.
      --category-name string             string value
      --competitor string                string value
      --custom-eval-id string            [required]
      --description string               string value
  -e, --eval string                      JSON object
  -h, --help                             help for api-performance-custom-evals-update
      --prompt string                    string value
      --prompt-competitor-group string   string value
      --prompt-template string           Optional template used to render prompt before storing. Available variables: Company name { {company_name} }; Company domain { {company_domain} }.
  -t, --tag string                       Optional display tag for this custom eval.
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
