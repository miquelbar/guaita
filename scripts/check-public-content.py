#!/usr/bin/env python3
"""Check the Git index or the history about to be published for private data."""

import argparse
import json
import os
import re
import struct
import subprocess
import sys
from pathlib import Path

ZERO = re.compile(rb"0+\Z")
OID = re.compile(rb"[0-9a-f]{40}(?:[0-9a-f]{24})?\Z")
PRIVATE_DIRECTORIES = {b".agents", b".aws", b".codex", b".mission", b".missions", b".ssh"}
PRIVATE_FILES = {b"agents.md", b"id_rsa", b"id_ed25519"}
PRIVATE_SUFFIXES = (b".db", b".sqlite", b".sqlite3", b".jsonl", b".ndjson", b".pem", b".key", b".log")
PNG = b"\x89PNG\r\n\x1a\n"
PNG_METADATA = {b"tEXt", b"zTXt", b"iTXt", b"eXIf"}
RULES = (
    ("local home path", re.compile(
        rb"(?i)(?:/(?:Users|home)/[\w][\w.-]*[/\\]|[A-Z]:\\{1,2}Users\\{1,2}[\w][\w.-]*\\)"
    )),
    ("local shell prompt", re.compile(
        rb"(?i)(?:^|[\s\x22\x27\x60]|\\n)(?!operator@workstation\s)"
        rb"[\w.-]+@[\w.-]+\s+[~/.][^\r\n\"']{0,96}\s[%$#](?!\w)"
    )),
    ("private key", re.compile(rb"-----BEGIN (?:[A-Z0-9]+ +)*PRIVATE KEY-----")),
    ("credential token", re.compile(
        rb"\b(?:gh[pousr]_[A-Za-z0-9]{30,}|github_pat_[A-Za-z0-9_]{30,}|"
        rb"xox[baprs]-[A-Za-z0-9-]{16,}|sk-(?:proj-|ant-)[A-Za-z0-9_-]{24,}|"
        rb"(?:AKIA|ASIA)[A-Z0-9]{16})\b"
    )),
    ("literal pairing token", re.compile(
        rb"(?i)(?:\?|&|&amp;)token=[a-f0-9]{32,64}\b"
    )),
)


def git(*args):
    result = subprocess.run(["git", *args], capture_output=True, check=False)
    if result.returncode:
        raise RuntimeError(f"git {args[0]} failed")
    return result.stdout


def private_patterns():
    directory = Path(os.fsdecode(git("rev-parse", "--path-format=absolute", "--git-common-dir").strip()))
    config = directory / "info" / "guaita-private-patterns"
    if not config.exists():
        return ()
    lines = config.read_bytes().splitlines()
    return tuple(line.strip().lower() for line in lines if line.strip() and not line.lstrip().startswith(b"#"))


def matches_private(data, literals):
    data = data.lower()
    return any(literal in data for literal in literals)


def private_path(path):
    parts = path.lower().split(b"/")
    name = parts[-1]
    env_file = name == b".env" or (
        name.startswith(b".env.") and name not in {b".env.example", b".env.sample", b".env.template"}
    )
    return bool(PRIVATE_DIRECTORIES.intersection(parts[:-1])) or name in PRIVATE_FILES or (
        name.endswith(PRIVATE_SUFFIXES) or env_file
    )


def png_metadata(data):
    position = len(PNG)
    while position + 12 <= len(data):
        length, kind = struct.unpack_from(">I4s", data, position)
        if kind in PNG_METADATA:
            return True
        if kind == b"IEND":
            break
        position += 12 + length
    return False


def findings(path, content, literals):
    if private_path(path):
        yield "private file or directory", None
    if matches_private(path, literals):
        yield "local private pattern in path", None

    if content.startswith(PNG):
        if png_metadata(content):
            yield "PNG text or EXIF metadata", None
        return
    if b"\0" in content:
        return

    for number, line in enumerate(content.splitlines(), 1):
        for label, pattern in RULES:
            if pattern.search(line):
                yield label, number
        if matches_private(line, literals):
            yield "local private pattern", number


def changed_blobs(diff):
    records = iter(diff.split(b"\0"))
    for record in records:
        if not record:
            continue
        fields = record.split()
        if not record.startswith(b":") or len(fields) != 5:
            raise RuntimeError("unexpected Git diff record")
        path = next(records)
        mode, oid = fields[1], fields[3]
        if mode != b"160000" and not ZERO.fullmatch(oid):
            yield path, oid


def commits_to_push(remote, updates):
    seen = set()
    for row in updates:
        fields = row.split()
        if not fields:
            continue
        if len(fields) != 4 or not OID.fullmatch(fields[1]) or not OID.fullmatch(fields[3]):
            raise RuntimeError("unexpected Git push record")
        local, upstream = fields[1], fields[3]
        if ZERO.fullmatch(local):
            continue
        target = os.fsdecode(local) + "^{commit}"
        # New refs only add commits that are not already reachable on this remote.
        if ZERO.fullmatch(upstream):
            exclude = [f"--remotes={remote}"]
        else:
            # If the remote tip is absent locally, scan all reachable local commits
            # that have not already been recorded on this remote.
            exists = subprocess.run(
                ["git", "cat-file", "-e", os.fsdecode(upstream) + "^{commit}"],
                stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, check=False,
            ).returncode == 0
            exclude = [os.fsdecode(upstream)] if exists else [f"--remotes={remote}"]
        for oid in git("rev-list", target, "--not", *exclude, "--").splitlines():
            if oid not in seen:
                seen.add(oid)
                yield os.fsdecode(oid)


def changes(args):
    flags = ("--raw", "-z", "-r", "--no-abbrev", "--no-renames", "--diff-filter=ACMT")
    if args.staged:
        for path, oid in changed_blobs(git("diff", "--cached", *flags)):
            yield None, path, oid
        return

    for commit in commits_to_push(args.pre_push, sys.stdin.buffer):
        yield commit, b"commit message", None
        diff = git("diff-tree", "--root", "-m", "--no-commit-id", *flags, commit)
        for path, oid in changed_blobs(diff):
            yield commit, path, oid


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    mode = parser.add_mutually_exclusive_group(required=True)
    mode.add_argument("--staged", action="store_true")
    mode.add_argument("--pre-push", metavar="REMOTE")
    args = parser.parse_args()
    matches = 0
    try:
        literals = private_patterns()
        inspected = set()
        for commit, path, oid in changes(args):
            if oid is None:
                content = git("show", "-s", "--format=%B", commit)
            else:
                if (path, oid) in inspected:
                    continue
                inspected.add((path, oid))
                if not OID.fullmatch(oid):
                    raise RuntimeError("unexpected Git blob ID")
                content = git("cat-file", "blob", os.fsdecode(oid))
            name = "<private path>" if matches_private(path, literals) else json.dumps(os.fsdecode(path))
            for rule, line in findings(path, content, literals):
                location = f"{name}:{line}" if line is not None else name
                prefix = f"{commit[:12]} " if commit else ""
                print(f"Privacy check: {prefix}{location}: {rule}", file=sys.stderr)
                matches += 1
    except (OSError, RuntimeError, StopIteration) as exc:
        reason = str(exc) if isinstance(exc, RuntimeError) else type(exc).__name__
        print(f"Privacy check could not finish: {reason}", file=sys.stderr)
        return 2

    if matches:
        print("Replace the flagged material with fictional examples before publishing.", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
