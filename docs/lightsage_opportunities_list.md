## lightsage opportunities list

List Opportunities

### Synopsis

List prompt opportunities with execution prompts.

Returns pre-computed opportunities from Lightsage's prompt visibility analysis.
Each opportunity includes an `execution_prompt` with the context an AI agent
needs to address it. This endpoint reads existing analysis; it does not run
prompts or generate new opportunities.

```
lightsage opportunities list [flags]
```

### Examples

```
  lightsage opportunities list
```

### Options

```
  -c, --category string           Filter opportunities to a high-level category. (options: quick_wins, growth, refresh, citations)
  -e, --end-date string           Inclusive analysis end date (YYYY-MM-DD). Defaults to today.
  -h, --help                      help for list
  -l, --limit int                 Maximum number of ranked opportunities to return. (default 50)
      --opportunity-type string   Filter opportunities to a specific opportunity type. (options: almost_winning, negative_sentiment, lost_wins, competitor_gaps, untapped_topics, platform_blind_spots, content_gaps, declining_visibility, volatile_visibility, citation_gaps, high_citation_sources, listicle_targets)
      --since string              Relative or absolute start date for opportunity analysis, such as 30d, 72h, or 2026-06-01. Ignored when start_date is provided.
      --start-date string         Inclusive analysis start date (YYYY-MM-DD).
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

* [lightsage opportunities](lightsage_opportunities.md)	 - Operations for opportunities
