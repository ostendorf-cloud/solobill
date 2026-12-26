# SPDX-License-Identifier: Elastic-2.0
"""Tests of the e-invoice check: the attachment, the reports and what fails the check."""

import contextlib
import io
import subprocess
import sys
import tempfile
import unittest
import zlib
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT / "scripts"))

import check_e_invoices as subject  # noqa: E402

ACCEPTED = "<rep:assessment><rep:accept></rep:accept></rep:assessment>"
REFUSED = (
    '<rep:message level="error" code="BR-DE-1"/>'
    "<rep:assessment><rep:reject></rep:reject></rep:assessment>"
)


def pdf_with(content: bytes) -> bytes:
    stream = zlib.compress(content)
    return (
        b"%PDF-1.7\n1 0 obj\n<</Length 4/Type/XObject>>\nstream\nabcd\nendstream\nendobj\n"
        b"2 0 obj\n<</Type/EmbeddedFile/Filter/FlateDecode/Params<</Size 1>>>>\nstream\n"
        + stream
        + b"\nendstream\nendobj\n"
    )


class AttachmentTest(unittest.TestCase):
    def test_reads_the_one_attachment(self) -> None:
        self.assertEqual(subject.embedded_xml(pdf_with(b"<a/>")), b"<a/>")

    def test_refuses_a_pdf_without_one(self) -> None:
        with self.assertRaises(subject.CheckError):
            subject.embedded_xml(b"%PDF-1.7\n")


class JudgeTest(unittest.TestCase):
    def test_passes(self) -> None:
        subject.judge({"a": ACCEPTED, subject.BAD_SAMPLE: REFUSED}, 2)

    def test_fails_on_a_refused_sample(self) -> None:
        with self.assertRaisesRegex(subject.CheckError, "BR-DE-1"):
            subject.judge({"a": REFUSED, subject.BAD_SAMPLE: REFUSED}, 2)

    def test_fails_on_an_accepted_bad_sample(self) -> None:
        with self.assertRaises(subject.CheckError):
            subject.judge({subject.BAD_SAMPLE: ACCEPTED}, 1)

    def test_fails_on_a_missing_report(self) -> None:
        with self.assertRaisesRegex(subject.CheckError, "expected 2"):
            subject.judge({"a": ACCEPTED}, 2)

    def test_refuses_an_unclear_report(self) -> None:
        with self.assertRaises(subject.CheckError):
            subject.verdict("")


class MainTest(unittest.TestCase):
    def test_fails_without_samples(self) -> None:
        def runner(command: list[str]) -> subprocess.CompletedProcess[str]:
            return subprocess.CompletedProcess(command, 0, "", "")

        err = io.StringIO()
        with contextlib.redirect_stderr(err):
            self.assertEqual(subject.main(runner), 1)
        self.assertIn("expected 17", err.getvalue())

    def test_fails_when_a_command_fails(self) -> None:
        def runner(command: list[str]) -> subprocess.CompletedProcess[str]:
            return subprocess.CompletedProcess(command, 3, "", "boom")

        with (
            tempfile.TemporaryDirectory() as work,
            self.assertRaisesRegex(subject.CheckError, "boom"),
        ):
            subject.check(runner, Path(work))


if __name__ == "__main__":
    unittest.main()
