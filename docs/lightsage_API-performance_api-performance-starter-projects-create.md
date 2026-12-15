## lightsage API-performance api-performance-starter-projects-create

Create Starter Project

### Synopsis

Create Starter Project

```
lightsage API-performance api-performance-starter-projects-create [flags]
```

### Examples

```
  lightsage API-performance api-performance-starter-projects-create --name <value> --repo-url https://aggressive-procurement.org/
```

### Options

```
      --body string                 Request body as JSON (alternative to individual flags). Can also be provided via stdin.
  -e, --enabled                     boolean flag (default true)
  -f, --framework string            options: fastify, nuxt, express, spa-js, angular, react, fastapi, vite, nextjs, custom (default "custom")
  -h, --help                        help for api-performance-starter-projects-create
  -i, --install-steps stringArray   list of values
  -n, --name string                 [required]
      --ref string                  string value (default "main")
      --repo-url string             [required]
      --source-id string            string value
      --subdir string               string value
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
