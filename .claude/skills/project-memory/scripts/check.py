#!/usr/bin/env python3
"""Check docs/memory/ in a repo. Usage: check.py [repo root]

Exit 1 on errors (broken structure, possible secrets), 0 otherwise.
Warnings are hints for a clean-up, not failures.
"""
import re
import sys
from pathlib import Path

INDEX_MAX = 6_000  # bytes; read in every session
TOPIC_MAX = 16_000  # bytes; about 4,000 tokens
STATE_MAX_LINES = 15

LINK = re.compile(r"\]\(([^)#\s]+\.md)(?:#[^)]*)?\)")
DATE = re.compile(r"\(\d{4}-\d{2}-\d{2}\)\s*$")
FENCE = re.compile(r"^(```|~~~).*?^\1\s*$", re.M | re.S)
SECRET = re.compile(
    r"-----BEGIN [A-Z ]*PRIVATE KEY|\bAKIA[0-9A-Z]{16}\b|\bgh[pousr]_\w{30,}"
    r"|\bgithub_pat_\w{30,}|\bsk-[\w-]{20,}|\bsb_secret_\w+|\beyJ[\w-]{15,}\.[\w-]{15,}\."
    r"|\b\w+://[^\s:/@<>]+:[^\s@<>*…]+@"
)


def main() -> int:
    root = Path(sys.argv[1] if len(sys.argv) > 1 else ".").resolve()
    mem = (root / "docs" / "memory").resolve()  # docs/ can be a symlink
    index = mem / "INDEX.md"
    if not index.is_file():
        print(f"error: {index} not found")
        return 1

    errors, warnings = [], []
    index_text = index.read_text(encoding="utf-8")
    linked = {(mem / m).resolve() for m in LINK.findall(index_text)}
    files = sorted(p for p in mem.rglob("*.md") if p != index)
    state = mem / "state.md"

    for path in sorted(linked):
        if not path.is_file() and path != state:  # state.md is optional
            errors.append(f"INDEX.md links to a missing file: {path.name}")
    for path in files:
        if path.resolve() not in linked:
            errors.append(f"{path.relative_to(mem)} is not in INDEX.md, so nobody will find it")

    if index.stat().st_size > INDEX_MAX:
        warnings.append(f"INDEX.md is {index.stat().st_size} bytes (aim for {INDEX_MAX}): move detail to topics")

    seen: dict[str, str] = {}
    total = index.stat().st_size
    for path in [index, *files]:
        name = str(path.relative_to(mem))
        text = path.read_text(encoding="utf-8")
        for number, line in enumerate(text.splitlines(), 1):
            if SECRET.search(line):
                errors.append(f"{name}:{number} looks like it contains a secret")
        if path == index:
            continue
        size = path.stat().st_size
        total += size
        if path == state:
            count = sum(1 for line in text.splitlines() if line.strip())
            if count > STATE_MAX_LINES:
                warnings.append(f"state.md has {count} lines (aim for {STATE_MAX_LINES}): overwrite it, don't append")
            continue
        if size > TOPIC_MAX:
            warnings.append(f"{name} is {size} bytes (aim for {TOPIC_MAX}): clean up or split")
        headings = re.findall(r"^### +(.+)$", FENCE.sub("", text), re.M)
        if not headings:
            warnings.append(f"{name} has no entries (### headings)")
        for heading in headings:
            if not DATE.search(heading):
                warnings.append(f"{name}: no (YYYY-MM-DD) at the end of: {heading}")
            key = re.sub(r"\W+", " ", DATE.sub("", heading)).strip().lower()
            if key in seen:
                errors.append(f"{name}: same heading as in {seen[key]}: {heading}")
            seen.setdefault(key, name)

    # AGENTS.md repeats the topic table, because not every agent opens INDEX.md.
    guides = [p for p in (root / "AGENTS.md", root / "CLAUDE.md") if p.is_file()]
    guide_text = "\n".join(p.read_text(encoding="utf-8") for p in guides)
    if "docs/memory/" not in guide_text:
        warnings.append("AGENTS.md doesn't mention docs/memory/, so agents won't read it (references/setup.md)")
    else:
        for path in files:
            if path != state and f"docs/memory/{path.relative_to(mem)}" not in guide_text:
                warnings.append(f"{path.relative_to(mem)} has no row in the AGENTS.md table")

    for old in ("MEMORY.md", "ERRORS.md"):
        if (root / old).is_file():
            warnings.append(f"{old} still exists: finish the conversion (references/setup.md)")

    for message in errors:
        print(f"error: {message}")
    for message in warnings:
        print(f"warning: {message}")
    print(f"{len(files) + 1} files, {len(seen)} entries, {total} bytes "
          f"(index {index.stat().st_size}); {len(errors)} errors, {len(warnings)} warnings")
    return 1 if errors else 0


if __name__ == "__main__":
    sys.exit(main())
