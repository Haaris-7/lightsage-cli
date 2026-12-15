## lightsage content generate-draft

Generate Content Draft

### Synopsis

Generate a draft marketing/blog article and save it as draft content.

Writes the AI-generated article (markdown) to a new content record and
returns its id, title, body, slug, and status. Costs credits. Use the
returned id to finalize the draft or to open it for editing.

```
lightsage content generate-draft [flags]
```

### Examples

```
  lightsage content generate-draft --title <value>
```

### Options

```
      --body string                Request body as JSON (alternative to individual flags). Can also be provided via stdin.
      --description string         Optional brief describing angle, audience, or goals.
  -h, --help                       help for generate-draft
  -p, --prompt-texts stringArray   Optional related prompts/questions to ground the article.
      --title string               Article title/headline. [required]
      --topic-name string          Topic or theme; defaults to the title when omitted.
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
