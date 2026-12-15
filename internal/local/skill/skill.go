package skill

import (
	_ "embed"
)

const Name = "lightsage-cli"

//go:embed lightsage-cli-local.md
var LocalSection string

const frontmatter = `---
name: lightsage-cli
description: Use the lightsage CLI to test and improve how coding agents and answer engines find, choose and use a product. Use when the user wants to check their product's agent discovery, preference or experience, write or fix lightsage.yaml, run or add evals for their CLI, API, SDK, MCP server, Skill or docs, compare runs after a fix, judge run transcripts, or read their Lightsage visibility, prompts, evals and tasks.
---

# Lightsage CLI

` + "`lightsage`" + ` has hosted commands (visibility, prompts, evals, tasks; they need ` + "`lightsage auth login`" + `)
and local commands that need no account. Run ` + "`lightsage --help`" + ` for the hosted ones.

`

// SKILL is the SKILL.md that install-skill writes.
func SKILL() string { return frontmatter + LocalSection }
