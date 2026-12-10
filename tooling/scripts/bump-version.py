#!/usr/bin/env python3
"""Bump every version declaration in the Vyzorix tree to one release tag.

The release tag is the single input. The script rewrites the Go server, the
console and its packages, the OpenAPI contract version, the container defaults,
the Android agent and the deploy CLI, and (with --targets hub) the ecosystem
release table.

    python3 tooling/scripts/bump-version.py v0.0.02            # write
    python3 tooling/scripts/bump-version.py v0.0.02 --dry-run  # show only
    python3 tooling/scripts/bump-version.py v0.0.02 --check    # verify, exit 1 on drift
    python3 tooling/scripts/bump-version.py v0.1.3 --targets all

Targets default to the server, Android agent and CLI checkouts it can find.
A piece already on a newer version is skipped unless --force is given, so a
server bump cannot silently downgrade the agent or the CLI.

After a server bump, regenerate the OpenAPI artifacts so the generated client
headers match:

    bash tooling/codegen/run-codegen.sh
"""

import argparse
import os
import re
import sys
from dataclasses import dataclass

NUMERIC_VERSION = re.compile(r"^(\d+)\.(\d+)\.(\d+)(?:[-.][0-9A-Za-z.-]+)?$")

TARGETS = ("server", "android", "cli", "hub")
DEFAULT_TARGETS = ("server", "android", "cli")


@dataclass(frozen=True)
class Edit:
    path: str
    pattern: str
    template: str
    label: str


def parse_version(raw: str) -> str:
    value = raw.strip()
    for prefix in ("app-", "cli-", "server-"):
        if value.startswith(prefix):
            value = value[len(prefix) :]
    if value.startswith("v"):
        value = value[1:]
    if not NUMERIC_VERSION.match(value):
        raise SystemExit(f"not a release version: {raw!r} (expected v1.2.3, 1.2.3, app-v1.2.3)")
    return value


def numeric_key(version: str | None) -> tuple[int, int, int] | None:
    if not version:
        return None
    value = version.strip()
    for prefix in ("app-", "cli-", "server-"):
        if value.startswith(prefix):
            value = value[len(prefix) :]
    if value.startswith("v"):
        value = value[1:]
    match = NUMERIC_VERSION.match(value)
    if not match:
        return None
    return (int(match.group(1)), int(match.group(2)), int(match.group(3)))


def read_text(path: str) -> str | None:
    try:
        with open(path, encoding="utf-8") as handle:
            return handle.read()
    except OSError:
        return None


def first_match(path: str, pattern: str) -> str | None:
    text = read_text(path)
    if text is None:
        return None
    match = re.search(pattern, text, re.MULTILINE)
    return match.group(1) if match else None


def locate(names: tuple[str, ...], marker: str, start: str) -> str | None:
    """Find a sibling checkout by name and marker, walking up to three parents."""
    current = os.path.abspath(start)
    for _ in range(4):
        for name in names:
            candidate = os.path.join(current, name)
            if os.path.isfile(os.path.join(candidate, marker)):
                return candidate
        parent = os.path.dirname(current)
        if parent == current:
            break
        current = parent
    return None


def server_edits(version: str, tag: str) -> list[Edit]:
    package_version = r'^(\s*"version":\s*")[^"]*(",?)$'
    packages = (
        "package.json",
        "apps/VyzoriX_web/package.json",
        "apps/proxy-server/package.json",
        "packages/ui/package.json",
        "packages/types/package.json",
        "packages/API_Client/package.json",
    )
    return [
        *(Edit(path, package_version, rf"\g<1>{version}\g<2>", "package version") for path in packages),
        Edit(
            "tooling/codegen/build_openapi3.py",
            package_version,
            rf"\g<1>{version}\g<2>",
            "OpenAPI version",
        ),
        Edit(
            "apps/api/swag/openapi3.json",
            r'^(\s*"version":\s*")[^"]*(")',
            rf"\g<1>{version}\g<2>",
            "OpenAPI artifact",
        ),
        Edit("apps/api/Dockerfile", r"^(ARG VERSION=).*$", rf"\g<1>{tag}", "API image default"),
        Edit(
            "apps/proxy-server/Dockerfile",
            r"^(ARG APP_VERSION=).*$",
            rf"\g<1>{tag}",
            "console image default",
        ),
        Edit(
            "docker-compose.yml",
            r"^(\s*APP_VERSION: \$\{APP_VERSION:-)[^}]*(\})$",
            rf"\g<1>{tag}\g<2>",
            "compose default",
        ),
        Edit(
            "apps/api/cmd/api/banner.go",
            r'^(var Version\s*=\s*")[^"]*(")$',
            rf"\g<1>{tag}\g<2>",
            "server banner",
        ),
        Edit(".env.example", r"^(# APP_VERSION=).*$", rf"\g<1>{tag}", "server env example"),
        Edit(
            "apps/VyzoriX_web/.env.example",
            r"^(# VITE_APP_VERSION=).*$",
            rf"\g<1>{tag}",
            "console env example",
        ),
    ]


def android_edits(version: str, code: int) -> list[Edit]:
    return [
        Edit(
            "gradle/libs.versions.toml",
            r'^(android-appVersionName\s*=\s*")[^"]*(")$',
            rf"\g<1>{version}\g<2>",
            "appVersionName",
        ),
        Edit(
            "gradle/libs.versions.toml",
            r'^(android-appVersionCode\s*=\s*")[^"]*(")$',
            rf"\g<1>{code}\g<2>",
            "appVersionCode",
        ),
    ]


def cli_edits(tag: str) -> list[Edit]:
    return [
        Edit("cmd/vyzorix/main.go", r'^(var version\s*=\s*")[^"]*(")$', rf"\g<1>{tag}\g<2>", "CLI version")
    ]


def current_versions(args: argparse.Namespace) -> dict[str, str | None]:
    cli = first_match(
        os.path.join(args.cli_dir, "cmd/vyzorix/main.go"), r'^var version\s*=\s*"([^"]+)"'
    ) if args.cli_dir else None
    if cli in (None, "dev") and args.hub_dir:
        # An unreleased working tree still has a last published version in the hub table.
        cli = first_match(
            os.path.join(args.hub_dir, "docs/releases.md"), r"^\| Deploy CLI \| `([^`]+)`"
        )
    return {
        "server": first_match(
            os.path.join(args.server_dir, "package.json"), r'^\s*"version":\s*"([^"]+)"'
        ),
        "android": first_match(
            os.path.join(args.android_dir, "gradle/libs.versions.toml"),
            r'^android-appVersionName\s*=\s*"([^"]+)"',
        ) if args.android_dir else None,
        "cli": cli,
    }


def apply(root: str, edit: Edit, dry_run: bool) -> tuple[str, str | None, str | None]:
    path = os.path.join(root, edit.path)
    text = read_text(path)
    if text is None:
        return "missing", None, None

    pattern = re.compile(edit.pattern, re.MULTILINE)
    match = pattern.search(text)
    if not match:
        return "no match", None, None

    updated = pattern.sub(edit.template, text, count=1)
    if updated == text:
        return "unchanged", match.group(0), match.group(0)

    if not dry_run:
        with open(path, "w", encoding="utf-8") as handle:
            handle.write(updated)
    after = pattern.search(updated)
    return "updated", match.group(0), after.group(0) if after else None


def run_edits(target: str, root: str, edits: list[Edit], args: argparse.Namespace) -> tuple[str, int, int]:
    changed = 0
    problems = 0
    for edit in edits:
        status, before, after = apply(root, edit, dry_run=args.dry_run or args.check)
        if status == "updated":
            changed += 1
            if args.check:
                print(f"{target:<8} {edit.path:<38} drift: {before.strip()} -> {after.strip()}")
            else:
                verb = "would update" if args.dry_run else "updated"
                print(f"{target:<8} {edit.path:<38} {verb}: {before.strip()} -> {after.strip()}")
        elif status == "unchanged":
            if not args.check:
                print(f"{target:<8} {edit.path:<38} unchanged ({edit.label})")
        else:
            print(f"{target:<8} {edit.path:<38} {status} ({edit.label})")
            problems += 1
    status = "drift" if args.check and changed else "changed" if changed else "ok"
    return status, changed, problems


def run_hub(root: str, tag: str, include_cli: bool, args: argparse.Namespace) -> tuple[str, int, int]:
    rows = [("Server", "server row")]
    if include_cli:
        rows.append(("Deploy CLI", "CLI row"))
    path = os.path.join(root, "docs/releases.md")
    text = read_text(path)
    if text is None:
        print(f"{'hub':<8} {'docs/releases.md':<38} missing")
        return "missing", 0, 1

    changed = 0
    problems = 0
    for label, description in rows:
        pattern = re.compile(rf"^(\| {label} \| `)[^`]*(` \|.*)$", re.MULTILINE)
        match = pattern.search(text)
        if not match:
            print(f"{'hub':<8} {'docs/releases.md':<38} no match ({description})")
            problems += 1
            continue
        current = match.group(0).split("`")[1]
        newer = numeric_key(current) and numeric_key(tag) and numeric_key(current) > numeric_key(tag)
        if newer and not args.check and not args.force:
            print(
                f"{'hub':<8} {'docs/releases.md':<38} skipped {description}: {current} is newer than {tag}"
            )
            continue
        updated = pattern.sub(rf"\g<1>{tag}\g<2>", text, count=1)
        if updated == text:
            print(f"{'hub':<8} {'docs/releases.md':<38} unchanged ({description})")
            continue
        text = updated
        changed += 1
        if args.check:
            print(f"{'hub':<8} {'docs/releases.md':<38} drift: {current} -> {tag}")
        else:
            verb = "would update" if args.dry_run else "updated"
            print(f"{'hub':<8} {'docs/releases.md':<38} {verb}: {current} -> {tag}")

    if changed and not (args.dry_run or args.check):
        with open(path, "w", encoding="utf-8") as handle:
            handle.write(text)
    status = "drift" if args.check and changed else "changed" if changed else "ok"
    return status, changed, problems


def run_target(
    target: str,
    root: str | None,
    edits: list[Edit],
    version: str,
    current: str | None,
    args: argparse.Namespace,
) -> tuple[str, int, int]:
    if not root:
        print(f"{target:<8} not found — skipped")
        return "skipped", 0, 0

    target_key = numeric_key(version)
    current_key = numeric_key(current)
    if not args.check and not args.force and current_key and target_key and current_key > target_key:
        print(f"{target:<8} skipped: current {current} is newer than {version} (use --force)")
        return "skipped", 1, 0

    return run_edits(target, root, edits, args)


def main() -> int:
    parser = argparse.ArgumentParser(
        description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter
    )
    parser.add_argument("version", help="release tag, e.g. v0.0.02 (app-v / cli- prefixes accepted)")
    parser.add_argument(
        "--targets",
        default=",".join(DEFAULT_TARGETS),
        help=f"comma-separated subset of {','.join(TARGETS)}, or 'all'",
    )
    parser.add_argument("--code", type=int, help="Android versionCode (default: current + 1)")
    parser.add_argument(
        "--server-dir",
        default=os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__)))),
    )
    parser.add_argument("--android-dir", help="default: sibling Vyzorix-android / vyzorix-android")
    parser.add_argument("--cli-dir", help="default: sibling vyzorix-cli")
    parser.add_argument("--hub-dir", help="default: sibling vyzorix (ecosystem hub)")
    parser.add_argument("--dry-run", action="store_true", help="print changes without writing")
    parser.add_argument("--check", action="store_true", help="verify every file is on this version")
    parser.add_argument("--force", action="store_true", help="allow a downgrade")
    args = parser.parse_args()

    version = parse_version(args.version)
    tag = f"v{version}"

    if args.targets.strip() == "all":
        targets = list(TARGETS)
    else:
        targets = [item.strip() for item in args.targets.split(",") if item.strip()]
    unknown = [item for item in targets if item not in TARGETS]
    if unknown:
        raise SystemExit(f"unknown target(s): {', '.join(unknown)}")

    start = os.path.dirname(args.server_dir)
    args.android_dir = args.android_dir or locate(
        ("Vyzorix-android", "vyzorix-android"), "gradle/libs.versions.toml", start
    )
    args.cli_dir = args.cli_dir or locate(("vyzorix-cli",), "cmd/vyzorix/main.go", start)
    args.hub_dir = args.hub_dir or locate(("vyzorix",), "docs/releases.md", start)

    current = current_versions(args)

    code = args.code
    if code is None and "android" in targets and args.android_dir:
        toml = os.path.join(args.android_dir, "gradle/libs.versions.toml")
        current_name = first_match(toml, r'^android-appVersionName\s*=\s*"([^"]+)"')
        raw_code = first_match(toml, r'^android-appVersionCode\s*=\s*"(\d+)"')
        if raw_code is None:
            code = 1
        elif current_name == version:
            code = int(raw_code)  # re-running the same tag must not keep inflating the code
        else:
            code = int(raw_code) + 1

    mode = " (dry run)" if args.dry_run else " (check)" if args.check else ""
    print(f"Bumping to {tag}{mode}\n")

    results: dict[str, tuple[str, int, int]] = {}
    if "server" in targets:
        results["server"] = run_target(
            "server", args.server_dir, server_edits(version, tag), version, current["server"], args
        )
    if "android" in targets:
        if code is None:
            print("android  skipped: no checkout and no --code")
            results["android"] = ("skipped", 1, 0)
        else:
            results["android"] = run_target(
                "android", args.android_dir, android_edits(version, code), version, current["android"], args
            )
    if "cli" in targets:
        results["cli"] = run_target("cli", args.cli_dir, cli_edits(tag), version, current["cli"], args)
    if "hub" in targets:
        cli_bumped = "cli" in targets and results.get("cli", ("", 0, 0))[0] != "skipped"
        results["hub"] = run_hub(args.hub_dir, tag, cli_bumped, args) if args.hub_dir else ("missing", 0, 1)

    print()
    problems = sum(problem for _, _, problem in results.values())
    if args.check:
        drift = sum(changed for _, changed, _ in results.values())
        if problems:
            print(f"{problems} file(s) not found or not matching the expected shape")
        print("in sync" if drift == 0 and problems == 0 else f"{drift} file(s) out of sync")
        return 1 if drift or problems else 0

    if args.dry_run:
        print("dry run — nothing written")
        return 0

    print("done")
    if "server" in targets:
        print("next: bash tooling/codegen/run-codegen.sh   # refresh the generated OpenAPI client")
    if "android" in targets and results.get("android", ("", 0, 0))[0] != "skipped":
        print("next: add the CHANGELOG entry in the Android repo")
    if problems:
        print(f"{problems} file(s) need attention")
        return 1
    return 2 if any(status == "skipped" and changed for status, changed, _ in results.values()) else 0


if __name__ == "__main__":
    sys.exit(main())
