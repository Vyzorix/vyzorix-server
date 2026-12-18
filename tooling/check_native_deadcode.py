#!/usr/bin/env python3
"""Ratchet for golang.org/x/tools/cmd/deadcode.

The repo gate (apps/api/cmd/verify) is type-aware but reference-based: a dead
function called only by another dead function counts as used. `deadcode` computes
reachability from the command's entry points (plus tests with -test), which is the
authoritative answer. It is also sound for stdlib dynamic dispatch (errors.Is,
driver.Valuer, fmt.Stringer), which the repo gate cannot see.

Running it as a hard failure would stop main on ~400 pre-existing findings, so the
output is compared against a frozen baseline and only NEW unreachable functions
fail the build. Clearing the backlog means deleting entries, never adding them
except when a genuine new finding is triaged as debt.

Usage:
    deadcode -test ./cmd/api | python3 tooling/check_native_deadcode.py
    python3 tooling/check_native_deadcode.py --write /tmp/deadcode.txt

Baseline: apps/api/config/native-deadcode-baseline.txt
Entries are "<file>: <symbol>" without line numbers, so moving code around does
not churn the baseline.
"""

from __future__ import annotations

import argparse
import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
DEFAULT_BASELINE = ROOT / "apps" / "api" / "config" / "native-deadcode-baseline.txt"

LINE = re.compile(r"^(?P<file>[^:]+):\d+:\d+: unreachable func: (?P<symbol>.+)$")
HEADER = (
    "# Native dead-code baseline (golang.org/x/tools/cmd/deadcode).\n"
    "# One entry per unreachable function: \"<file>: <symbol>\".\n"
    "# Regenerate with: make deadcode-native-baseline\n"
)


def normalise(text: str) -> list[str]:
    keys = set()
    for raw in text.splitlines():
        match = LINE.match(raw.strip())
        if not match:
            continue
        keys.add(f"{match.group('file')}: {match.group('symbol')}")
    return sorted(keys)


def load_baseline(path: Path) -> list[str]:
    if not path.exists():
        return []
    entries = []
    for raw in path.read_text().splitlines():
        line = raw.strip()
        if not line or line.startswith("#"):
            continue
        entries.append(line)
    return sorted(set(entries))


def write_baseline(path: Path, entries: list[str]) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    body = "\n".join(entries)
    path.write_text(HEADER + (body + "\n" if body else ""))


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument(
        "input",
        nargs="?",
        help="deadcode output file; reads stdin when omitted",
    )
    parser.add_argument(
        "--baseline",
        default=str(DEFAULT_BASELINE),
        help=f"baseline file (default: {DEFAULT_BASELINE.relative_to(ROOT)})",
    )
    parser.add_argument(
        "--write",
        action="store_true",
        help="rewrite the baseline from the input instead of comparing",
    )
    args = parser.parse_args()

    if args.input:
        try:
            text = Path(args.input).read_text()
        except OSError as err:
            print(f"error: cannot read {args.input}: {err}", file=sys.stderr)
            return 2
    else:
        text = sys.stdin.read()

    found = normalise(text)
    baseline_path = Path(args.baseline)

    if args.write:
        write_baseline(baseline_path, found)
        print(f"wrote {len(found)} entr(ies) to {baseline_path}")
        return 0

    baseline = load_baseline(baseline_path)
    known = set(baseline)
    new = [entry for entry in found if entry not in known]
    stale = [entry for entry in baseline if entry not in set(found)]

    if stale:
        print(
            f"note: {len(stale)} baseline entr(ies) no longer reported; "
            "remove them with `make deadcode-native-baseline`"
        )

    if not new:
        print(f"native dead code: {len(found)} known, no new findings")
        return 0

    for entry in new:
        print(f"NEW unreachable func: {entry}")
    print(
        f"native dead code: {len(new)} new finding(s). "
        "Remove them, or add them to the baseline deliberately with "
        "`make deadcode-native-baseline`."
    )
    return 1


if __name__ == "__main__":
    raise SystemExit(main())
