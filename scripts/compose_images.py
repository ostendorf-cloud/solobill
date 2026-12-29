# SPDX-License-Identifier: Elastic-2.0
"""Read the pinned Postgres image from Compose's block mappings."""

import re
from pathlib import Path

_COMPONENT = r"[a-z0-9]+(?:(?:[._]|__|-+)[a-z0-9]+)*"
_LABEL = r"[A-Za-z0-9](?:[A-Za-z0-9-]*[A-Za-z0-9])?"
_HOST = rf"{_LABEL}(?:\.{_LABEL})*(?::[0-9]+)?"
_PIN = r"([^@]+):[A-Za-z0-9_][A-Za-z0-9_.-]{0,127}@sha256:[0-9a-f]{64}"
_ENTRY = r"""(['"]?)([\w.-]+)\1 *:(?:\s+(.*))?"""
Line = tuple[int, int, str]


def _entry(lines: list[Line], key: str, parent: int) -> tuple[int, str, list[Line]]:
    """Select one direct child and its indented lines, skipping other subtrees."""
    found = None
    start = 0
    while start < len(lines):
        number, indent, text = lines[start]
        match = re.fullmatch(_ENTRY, text)
        if indent != lines[0][1] or not match:
            raise ValueError(f"{number}: expected a block mapping while looking for {key}")
        end = start + 1
        while end < len(lines) and lines[end][1] > indent:
            end += 1
        if match[2] == key:
            if found:
                raise ValueError(f"{number}: duplicate {key}")
            found = number, match[3] or "", lines[start + 1 : end]
        start = end
    if not found:
        raise ValueError(f"{parent}: missing {key}")
    return found


def _qualify(value: str, number: int) -> str:
    error = ValueError(f"{number}: expected image name, tag and full lowercase sha256 digest")
    if len(value) >= 2 and value[0] in "'\"" and value[-1] == value[0]:
        value = value[1:-1]
    pin = re.fullmatch(_PIN, value)
    if not pin or len(pin[1]) > 255:
        raise error
    parts = pin[1].split("/")
    first = parts[0]
    prefix = "docker.io/library/" if len(parts) == 1 else "docker.io/"
    if len(parts) > 1 and (first == "localhost" or "." in first or ":" in first):
        if not re.fullmatch(_HOST, first):
            raise error
        parts.pop(0)
        prefix = ""
    if not all(re.fullmatch(_COMPONENT, part) for part in parts):
        raise error
    return prefix + value


def parse_postgres_image(content: str) -> str:
    lines: list[Line] = []
    for number, line in enumerate(content.splitlines(), 1):
        text = re.sub(r"\s+#.*$", "", line).rstrip()
        if not text or text.startswith("#"):
            continue
        indent = len(text) - len(text.lstrip(" "))
        if text[indent] == "\t":
            raise ValueError(f"{number}: tab in indentation")
        lines.append((number, indent, text[indent:]))
    parent = 1
    for key in ("services", "postgres"):
        parent, value, lines = _entry(lines, key, parent)
        if value:
            raise ValueError(f"{parent}: expected a block mapping for {key}")
    number, image, children = _entry(lines, "image", parent)
    if children:
        raise ValueError(f"{number}: expected a single line for image")
    return _qualify(image, number)


def postgres_image(path: Path) -> str:
    """Read once before either check starts its engine."""
    try:
        return parse_postgres_image(path.read_text(encoding="utf-8"))
    except OSError as error:
        raise ValueError(f"{path}: {error.strerror}") from error
    except ValueError as error:
        raise ValueError(f"{path}:{error}") from error
