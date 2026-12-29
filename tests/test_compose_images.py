# SPDX-License-Identifier: Elastic-2.0
"""Tests for the direct Compose service image used by both engine checks."""

import sys
import unittest
from pathlib import Path
from tempfile import TemporaryDirectory

sys.path.insert(0, str(Path(__file__).resolve().parent.parent / "scripts"))

from compose_images import postgres_image  # noqa: E402

DIGEST = "ab" * 32
PIN = f"postgres:next@sha256:{DIGEST}"
HEADER = "services:\n  postgres:\n"


class ComposeImageTest(unittest.TestCase):
    def setUp(self) -> None:
        self.path = Path(self.enterContext(TemporaryDirectory())) / "compose.yaml"

    def read(self, text: str) -> str:
        self.path.write_text(text, encoding="utf-8")
        return postgres_image(self.path)

    def test_only_the_direct_image_counts(self) -> None:
        for quote in ("", "'", '"'):
            with self.subTest(quote=quote):
                text = f"""# services:
'services': # comment
  first:
    image: unrelated
    depends_on:
      postgres:
        image: nested
  "postgres":
    environment:
      image: ignored
    'image': {quote}{PIN}{quote} # pinned
  last:
    image: unrelated
volumes:
  postgres:
    image: ignored
"""
                self.assertEqual(self.read(text), "docker.io/library/" + PIN)

    def test_registry(self) -> None:
        for prefix, expected in [
            ("team/", "docker.io/team/"),
            ("registry.example:5000/team/", "registry.example:5000/team/"),
            ("localhost/", "localhost/"),
            ("host:5000/", "host:5000/"),
            ("docker.io/library/", "docker.io/library/"),
        ]:
            with self.subTest(prefix=prefix):
                self.assertEqual(self.read(f"{HEADER}    image: {prefix}{PIN}"), expected + PIN)

    def test_missing_duplicate_and_unsupported_entries(self) -> None:
        valid = f"{HEADER}    image: {PIN}\n"
        for text in [
            "",
            "services:\n  other:\n    postgres:\n      image: ignored",
            HEADER + "    environment:\n      image: nested\n  other:\n    image: ignored",
            valid + "services:",
            valid + "  'postgres':",
            valid + '    "image": ignored',
            "services: {}",
            "services:\n  postgres: *alias",
            HEADER + "    image: |",
            HEADER + "\timage: ignored",
            valid + "      extra",
        ]:
            with self.subTest(text=text), self.assertRaisesRegex(ValueError, r"compose.yaml:\d+:"):
                self.read(text)

    def test_malformed_reference(self) -> None:
        for image in [
            "postgres",
            "postgres:next",
            f"postgres@sha256:{DIGEST}",
            PIN.replace("sha256", "sha512"),
            PIN[:-1],
            PIN + "0",
            PIN[:-1] + "g",
            PIN[:-1] + "A",
            PIN + "#comment",
            '"' + PIN,
            "*alias",
            "team//" + PIN,
            "bad:port/" + PIN,
            "-bad/" + PIN,
            PIN.replace(":next", ":-tag"),
            PIN.replace("postgres", ""),
            PIN.replace("postgres", "a..b"),
        ]:
            with self.subTest(image=image), self.assertRaisesRegex(ValueError, "compose.yaml:3:"):
                self.read(f"{HEADER}    image: {image}")
