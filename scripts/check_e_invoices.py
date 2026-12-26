# SPDX-License-Identifier: Elastic-2.0
"""Checks the e-invoices solobill writes with the public validators.

Usage:
    python scripts/check_e_invoices.py

It writes the samples of internal/einvoice/sample as PDF with its XML and as XRechnung, checks
every XML with the KoSIT validator, every PDF with veraPDF (PDF/A-3b) and with einvoice, which
also sees whether the metadata names the attachment. One XRechnung without an IBAN is written as a
bad sample: the check fails unless KoSIT refuses it with BR-DE-1. Java, the validators and Typst
come from mise.
"""

from __future__ import annotations

import re
import subprocess
import sys
import tempfile
import zlib
from collections.abc import Callable
from pathlib import Path
from xml.sax.saxutils import escape

ROOT = Path(__file__).resolve().parent.parent

# The number of samples. A change of internal/einvoice/sample changes it here.
SAMPLES = 17
BAD_SAMPLE = "without-iban.bad"
BAD_RULE = "BR-DE-1"

ANSWERS = """<?xml version="1.0" encoding="UTF-8" standalone="no"?>
<AutomatedInstallation langpack="eng">
  <com.izforge.izpack.panels.htmlhello.HTMLHelloPanel id="welcome"/>
  <com.izforge.izpack.panels.target.TargetPanel id="install_dir">
    <installpath>{path}</installpath>
  </com.izforge.izpack.panels.target.TargetPanel>
  <com.izforge.izpack.panels.packs.PacksPanel id="sdk_pack_select">
    <pack index="0" name="veraPDF GUI" selected="true"/>
    <pack index="1" name="veraPDF Batch files" selected="true"/>
  </com.izforge.izpack.panels.packs.PacksPanel>
  <com.izforge.izpack.panels.install.InstallPanel id="install"/>
  <com.izforge.izpack.panels.finish.FinishPanel id="finish"/>
</AutomatedInstallation>
"""

EMBEDDED = re.compile(
    rb"<<(?:(?!endobj).)*?/Type\s*/EmbeddedFile(?:(?!endobj).)*?>>\s*stream\r?\n(.*?)\r?\n?endstream",
    re.DOTALL,
)

Run = Callable[[list[str]], subprocess.CompletedProcess[str]]


class CheckError(Exception):
    """A sample that is not what it has to be."""


def run(command: list[str]) -> subprocess.CompletedProcess[str]:
    return subprocess.run(command, cwd=ROOT, capture_output=True, text=True, check=False)


def must(runner: Run, command: list[str]) -> str:
    done = runner(command)
    if done.returncode != 0:
        raise CheckError(
            f"{' '.join(command[:3])} failed with {done.returncode}:\n{done.stdout}{done.stderr}"
        )
    return done.stdout


def installed(runner: Run, tool: str) -> Path:
    return Path(must(runner, ["mise", "where", tool]).strip())


def embedded_xml(pdf: bytes) -> bytes:
    """The one attachment of a PDF of the renderer."""
    found = EMBEDDED.findall(pdf)
    if len(found) != 1:
        raise CheckError(f"a PDF holds {len(found)} attachments, expected 1")
    stream: bytes = found[0]
    try:
        return zlib.decompressobj().decompress(stream)
    except zlib.error:
        return stream


def verdict(report: str) -> str:
    """What a report of KoSIT says: accept or reject."""
    accepted, rejected = "<rep:accept>" in report, "<rep:reject>" in report
    if accepted == rejected:
        raise CheckError("a report neither accepts nor rejects")
    return "accept" if accepted else "reject"


def judge(reports: dict[str, str], expected: int) -> None:
    """Every report accepts but the one of the bad sample, which rejects for its rule."""
    if len(reports) != expected:
        raise CheckError(f"KoSIT reported on {len(reports)} files, expected {expected}")
    for name, report in sorted(reports.items()):
        if name == BAD_SAMPLE:
            if verdict(report) != "reject" or f'code="{BAD_RULE}"' not in report:
                raise CheckError(f"KoSIT did not refuse the bad sample with {BAD_RULE}")
        elif verdict(report) != "accept":
            raise CheckError(f"KoSIT refuses {name}: {', '.join(rules(report))}")


def rules(report: str) -> list[str]:
    return sorted(set(re.findall(r'level="error"[^>]*?code="([^"]+)"', report)))


def check(runner: Run, work: Path) -> None:
    samples, reports, verapdf = work / "samples", work / "reports", work / "verapdf"
    samples.mkdir()
    must(runner, ["go", "run", "./internal/einvoice/samples", str(samples)])
    pdfs = sorted(samples.glob("*.pdf"))
    if len(pdfs) != SAMPLES:
        raise CheckError(f"{len(pdfs)} sample PDFs, expected {SAMPLES}")
    for pdf in pdfs:
        (samples / f"{pdf.stem}.zugferd.xml").write_bytes(embedded_xml(pdf.read_bytes()))

    answers = work / "answers.xml"
    answers.write_text(ANSWERS.format(path=escape(str(verapdf))), encoding="utf-8")
    installer = installed(runner, "http:verapdf-installer")
    jars = sorted(installer.glob("verapdf-izpack-installer-*.jar"))
    if len(jars) != 1:
        raise CheckError(f"{len(jars)} installers of veraPDF in {installer}")
    must(runner, ["java", "-jar", str(jars[0]), str(answers)])

    xmls = sorted(samples.glob("*.xml"))
    validators = sorted(installed(runner, "http:kosit-validator").glob("validator-*.jar"))
    if len(validators) != 1:
        raise CheckError(f"{len(validators)} KoSIT validators installed")
    rules_of = installed(runner, "http:xrechnung-configuration")
    # It exits with the number of refused files, one of which is wanted: the reports say which.
    runner(
        ["java", "-jar", str(validators[0]), "-s", str(rules_of / "scenarios.xml")]
        + ["-r", str(rules_of), "-o", str(reports)]
        + [str(x) for x in xmls]
    )
    found = {
        path.name.removesuffix("-report.xml").removesuffix(".xml"): path.read_text(encoding="utf-8")
        for path in reports.glob("*-report.xml")
    }
    judge(found, 2 * SAMPLES + 1)

    passed = must(
        runner,
        [str(verapdf / "verapdf"), "--flavour", "3b", "--format", "text"]  # spelling-ok: veraPDF
        + [str(p) for p in pdfs],
    )
    if sum(line.startswith("PASS ") for line in passed.splitlines()) != SAMPLES:
        raise CheckError(f"veraPDF did not pass every PDF:\n{passed}")
    for pdf in pdfs:
        must(runner, ["einvoice", "validate", str(pdf)])
    print(f"{SAMPLES} PDFs and {len(xmls) - 1} XML files are valid, the bad sample is refused")


def main(runner: Run = run) -> int:
    with tempfile.TemporaryDirectory(prefix="e-invoices-") as work:
        try:
            check(runner, Path(work))
        except CheckError as error:
            print(f"check_e_invoices: {error}", file=sys.stderr)
            return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
