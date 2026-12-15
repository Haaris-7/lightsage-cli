"""Fail when this client is more than a day behind the public API spec.

Compares the operations in the published spec (minus those excluded for this
target) with the ones this repository last generated from
(.speakeasy/out.openapi.yaml). When they differ and the oldest spec change
this repository has not picked up is more than MAX_LAG_HOURS old, it opens or
updates a GitHub issue and exits 1. When they match, it closes that issue.

Environment: SPEC_FILE (openapi.json or openapi.mcp.json), TARGET (cli or mcp),
OPENAPI_REPO, OPENAPI_DOC_AUTH_TOKEN, GH_TOKEN, GITHUB_REPOSITORY, and NOTIFY
(who to mention when the issue opens, such as "@someone").
"""

from __future__ import annotations

import json
import os
import subprocess
import sys
import urllib.request
from datetime import datetime, timedelta, timezone

import yaml

METHODS = {"get", "put", "post", "delete", "patch"}
MAX_LAG_HOURS = int(os.environ.get("MAX_LAG_HOURS", "24"))
ISSUE_TITLE = "Generated client is behind the public API spec"
ISSUE_LABEL = "spec-drift"


def _auth_header() -> str:
    # Generate passes this secret to Speakeasy as the whole Authorization
    # header, so it may already carry its scheme ("token ..." or "Bearer ...").
    secret = os.environ["OPENAPI_DOC_AUTH_TOKEN"].strip()
    if secret.split(" ", 1)[0].lower() in {"token", "bearer", "basic"}:
        return secret
    return f"token {secret}"


def _get(url: str) -> bytes:
    request = urllib.request.Request(
        url,
        headers={
            "Authorization": _auth_header(),
            "Accept": "application/vnd.github+json",
            "User-Agent": "spec-drift-check",
        },
    )
    with urllib.request.urlopen(request, timeout=60) as response:
        return response.read()


def operations(spec: dict, target: str) -> set[str]:
    found = set()
    for path, item in (spec.get("paths") or {}).items():
        for method, operation in (item or {}).items():
            if method not in METHODS or not isinstance(operation, dict):
                continue
            if target in (operation.get("x-lightsage-exclude-targets") or []):
                continue
            found.add(operation.get("operationId") or f"{method.upper()} {path}")
    return found


def _git(*args: str) -> str:
    return subprocess.run(["git", *args], check=True, capture_output=True, text=True).stdout.strip()


def _gh(*args: str) -> str:
    return subprocess.run(["gh", *args], check=True, capture_output=True, text=True).stdout.strip()


def _open_issue() -> str | None:
    found = _gh(
        "issue", "list", "--state", "open", "--label", ISSUE_LABEL,
        "--json", "number", "--jq", ".[0].number // empty",
    )
    return found or None


def main() -> int:
    spec_file = os.environ["SPEC_FILE"]
    target = os.environ["TARGET"]
    repo = os.environ["OPENAPI_REPO"]

    published = json.loads(_get(f"https://raw.githubusercontent.com/{repo}/main/{spec_file}"))
    with open(".speakeasy/out.openapi.yaml") as handle:
        generated = yaml.safe_load(handle)

    missing = sorted(operations(published, target) - operations(generated, target))
    removed = sorted(operations(generated, target) - operations(published, target))
    issue = _open_issue()

    if not missing and not removed:
        print("The generated client matches the published spec.")
        if issue:
            _gh("issue", "close", issue, "--comment", "The generated client matches the spec again.")
        return 0

    # When this repository last regenerated, and the oldest spec change since.
    last_generated = _git("log", "-1", "--format=%cI", "--", ".speakeasy/out.openapi.yaml")
    behind_since = datetime.fromisoformat(last_generated)
    try:
        commits = json.loads(
            _get(
                f"https://api.github.com/repos/{repo}/commits"
                f"?path={spec_file}&since={behind_since.isoformat()}&per_page=100"
            )
        )
        if commits:
            behind_since = min(
                datetime.fromisoformat(c["commit"]["committer"]["date"].replace("Z", "+00:00"))
                for c in commits
            )
    except Exception as exc:  # noqa: BLE001 - fall back to the last regeneration
        print(f"Could not read the spec's history ({exc}); measuring from the last regeneration.")

    lag = datetime.now(timezone.utc) - behind_since
    summary = (
        f"Missing {len(missing)} operation(s), {len(removed)} removed from the spec; behind for "
        f"{lag.total_seconds() / 3600:.0f} hours (since {behind_since.isoformat()})."
    )
    print(summary)
    if lag < timedelta(hours=MAX_LAG_HOURS):
        print(f"Within {MAX_LAG_HOURS} hours; the regeneration PR may still be on its way.")
        return 0

    open_prs = _gh(
        "pr", "list", "--state", "open", "--json", "headRefName,url",
        "--jq", '.[] | select(.headRefName | startswith("speakeasy-sdk-regen-")) | "- " + .url',
    )
    body = "\n".join(
        [
            summary,
            "",
            "Regeneration PRs merge themselves when Validate passes "
            "(`.github/workflows/auto-merge-regen.yaml`). Check why it has not:",
            open_prs or "- No regeneration PR is open: run the Generate workflow.",
            "",
            "Missing operations:",
            *[f"- `{name}`" for name in missing[:100]],
            *(["", "Removed from the spec:", *[f"- `{name}`" for name in removed[:100]]] if removed else []),
        ]
    )
    if issue:
        _gh("issue", "comment", issue, "--body", body)
    else:
        try:
            _gh("label", "create", ISSUE_LABEL, "--color", "D93F0B", "--force")
        except subprocess.CalledProcessError:
            pass
        # Mention on the new issue only: a mention subscribes them, so the
        # comments on later runs reach them without pinging again.
        notify = os.environ.get("NOTIFY", "").strip()
        if notify:
            body = f"{notify}: the CLI is more than a day behind the public API spec.\n\n{body}"
        _gh("issue", "create", "--title", ISSUE_TITLE, "--label", ISSUE_LABEL, "--body", body)
    # Tell the workflow this failure is reported, so it does not report the
    # check itself as broken.
    if os.environ.get("GITHUB_OUTPUT"):
        with open(os.environ["GITHUB_OUTPUT"], "a") as handle:
            handle.write("drift_reported=true\n")
    return 1


if __name__ == "__main__":
    sys.exit(main())
