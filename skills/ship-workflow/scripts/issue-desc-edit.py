#!/usr/bin/env python3
"""Replace exactly one fragment of a GitLab Issue description, then verify.

Reads the live description, requires ``--old`` to occur exactly once, PUTs the
description with only that fragment replaced, and checks the returned body.
Concurrent edits elsewhere in the description survive because the replacement
is applied to the freshly read text, never to a local copy.

Exit codes: 0 applied; 1 fragment missing/ambiguous or read-back mismatch;
2 glab/API error.
"""
from __future__ import annotations

import argparse
import json
import subprocess
import sys
from typing import Callable

Runner = Callable[[list[str], str | None], str]


def glab(args: list[str], stdin: str | None = None) -> str:
    return subprocess.run(
        ["glab", "api", *args], input=stdin, capture_output=True, text=True, check=True,
        encoding="utf-8",
    ).stdout


def replace_once(description: str, old: str, new: str) -> str:
    count = description.count(old)
    if count != 1:
        raise ValueError(f"--old occurs {count} times in the live description; need exactly 1")
    return description.replace(old, new)


def edit(project: str, issue: int, old: str, new: str, run: Runner = glab) -> str:
    path = f"projects/{project}/issues/{issue}"
    # ponytail: GET→PUT window is not atomic (GitLab has no description CAS);
    # a write landing inside that ~1s window is lost. Re-read shows it.
    live = json.loads(run([path], None))["description"] or ""
    wanted = replace_once(live, old, new)
    body = json.dumps({"description": wanted})
    got = json.loads(
        run(["-X", "PUT", "-H", "Content-Type: application/json", path, "--input", "-"], body)
    )["description"]
    if got.rstrip() != wanted.rstrip():
        raise ValueError("read-back description differs from the intended description")
    return got


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    parser.add_argument("--issue", type=int, required=True)
    parser.add_argument("--old", required=True, help="exact fragment to replace (must be unique)")
    parser.add_argument("--new", required=True, help="replacement text")
    parser.add_argument("--project", default=":id", help="project id/path; default resolves from cwd remote")
    args = parser.parse_args(argv)
    try:
        edit(args.project, args.issue, args.old, args.new)
    except subprocess.CalledProcessError as error:
        print(f"issue-desc-edit: ENVIRONMENT_ERROR ({error.stderr or error})", file=sys.stderr)
        return 2
    except ValueError as error:
        print(f"issue-desc-edit: REFUSED ({error})", file=sys.stderr)
        return 1
    print(f"issue-desc-edit: applied to #{args.issue}")
    return 0


if __name__ == "__main__":
    sys.exit(main())
