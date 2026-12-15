## lightsage content generate-final

Generate Content Final

### Synopsis

Polish an existing draft into final, publish-ready content.

Rewrites the referenced draft into a finalized article, updates its status
to `final`, and returns the updated content. Costs credits.

```
lightsage content generate-final [flags]
```

### Examples

```
  lightsage content generate-final --content-id <id>
```

### Options

```
      --body string         Request body as JSON (alternative to individual flags). Can also be provided via stdin.
  -c, --content-id string   Id of the draft content to finalize. [required]
  -h, --help                help for generate-final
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

* [lightsage content](lightsage_content.md)	 - Operations for content
