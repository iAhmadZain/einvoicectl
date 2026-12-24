#!/usr/bin/env python3
"""Fixture preparation and comparison for scripts/diff-validate.sh."""

import argparse
import collections
import glob
import json
import os
import re
import shutil
import subprocess
import xml.etree.ElementTree as ET
import xml.parsers.expat

# Our rule -> the official business rules it pre-checks. Rules that are absent
# (EINV-S-001, EINV-QR-002/003, EINV-P-001) have no single official ID.
MAPPING = {
    "EINV-S-002": ["BR-02"],
    "EINV-S-003": ["BR-03"],
    "EINV-S-004": ["BR-04", "BR-CL-01"],
    "EINV-S-005": ["BR-05", "BR-CL-04"],
    "EINV-S-006": ["BR-06"],
    "EINV-S-007": ["BR-07"],
    "EINV-S-008": ["BR-08", "BR-09", "BR-CL-14"],
    "EINV-S-009": ["BR-16", "BR-21", "BR-22", "BR-23", "BR-24", "BR-25"],
    "EINV-S-010": ["BR-12", "BR-13", "BR-14", "BR-15"],
    "EINV-S-011": ["BR-CO-18"],
    "EINV-S-012": ["BR-KSA-39", "BR-KSA-40"],
    "EINV-S-013": ["BR-KSA-03"],
    "EINV-CO-010": ["BR-CO-10"],
    "EINV-CO-013": ["BR-CO-13"],
    "EINV-CO-014": ["BR-CO-14"],
    "EINV-CO-015": ["BR-CO-15"],
    "EINV-CO-016": ["BR-CO-16"],
    "EINV-CO-017": ["BR-CO-17"],
    "EINV-QR-001": ["BR-KSA-27"],
}
ZATCA_ONLY = {"EINV-S-012", "EINV-S-013", "EINV-QR-001"}
OUR_ID = {br: ours for ours, brs in MAPPING.items() for br in brs}

GROUPS = [
    ("en-example", "EN 16931 example invoices (ubl/examples)"),
    ("en-testfile", "EN 16931 test documents (test/testfiles)"),
    ("zatca-sample", "ZATCA SDK sample invoices (Data/Samples)"),
    ("en-unit", "EN 16931 unit-test fragments (test/*-unit-UBL)"),
]

# Why each disagreement happens: (our rule, kind) -> explanation. A
# disagreement without an entry is printed as UNEXPLAINED.
SKIPPED = (
    "Our rule skipped because an input it needs is absent; we report the skip rather than "
    "guess. The official rule fails on the same absent value. The fixtures are deliberately "
    "incomplete unit fragments.")
EXPLANATIONS = {
    ("EINV-S-003", "ours-false-positive"):
        "Stricter than the Schematron on purpose. The BR-03 unit test expects success for "
        "`<IssueDate>123</IssueDate>` because BR-03 only requires presence. We also require a "
        "real YYYY-MM-DD date, which the UBL schema (not applied in this run) would require.",
    ("EINV-S-010", "ours-false-positive"):
        "The fragments have no `cac:LegalMonetaryTotal` at all. BR-12 to BR-15 have that "
        "element as their context, so they cannot fire when it is absent. The UBL schema (not "
        "applied in this run) makes the element mandatory; we report the four missing amounts.",
    ("EINV-S-011", "ours-false-positive"):
        "Broader than BR-CO-18 on purpose. BR-CO-18 only asks for a VAT breakdown. We also "
        "require a VAT total (BT-110) in the document currency, and these fragments have no "
        "total, or no `DocumentCurrencyCode` to identify it by.",
}
for _rule in ("EINV-CO-010", "EINV-CO-013", "EINV-CO-014", "EINV-CO-015", "EINV-CO-016", "EINV-CO-017"):
    EXPLANATIONS[_rule, "ours-false-negative-skipped"] = SKIPPED

HISTORY = """## Bugs this check found, now fixed

The first run used the einvoicectl at commit 8e04a2a on the same fixtures: it flagged
**12 of the 13 ZATCA samples that the SDK accepts** (false-positive rate 92.3%; 21.4% over
all 56 official-valid whole documents). The EN 16931 documents had no false positives.

| Rule | Mistake | Fix |
|---|---|---|
| EINV-CO-015 | Required exactly one `cac:TaxTotal` amount in the document currency. ZATCA invoices carry a second one without subtotals (BR-KSA-EN16931-09). | Under `zatca`, use the SDK's formula: BT-109 plus the sum of all subtotal VAT amounts. |
| EINV-S-007 | Required a buyer name on every invoice. ZATCA's copy of the EN rules has no BR-07. | Under `zatca`, a simplified invoice needs it only for summary invoices and VATEX-SA-EDU/HEA (BR-KSA-42, -25, -71). |
| EINV-QR-001, -002, -003 | Reported QR problems on standard invoices as errors. The SDK validates the QR code of simplified invoices only. | Warnings on standard invoices. |

Because this check was used to fix the rules, the numbers below are not an independent
measure of accuracy: the ZATCA figures in particular are on the 20 samples the fixes were
written against.

## Known differences, not changed

- EINV-S-003, EINV-S-010 and EINV-S-011 are stricter than the Schematron (see below).
- The arithmetic rules skip when an input is absent, where the Schematron fails.
- `CreditNote-2` documents are not supported.
- The SDK rejects some of its own samples for signature, certificate or QR hash reasons,
  which einvoicectl does not check.
"""


def children(data):
    """Return the raw bytes of each <test> payload of a vefa testSet, with the
    namespace declarations of its ancestors added."""
    parser = xml.parsers.expat.ParserCreate()
    stack, found, open_at = [], [], []
    ns = []

    def start(name, attrs):
        ns.append({k: v for k, v in attrs.items() if k == "xmlns" or k.startswith("xmlns:")})
        local = name.split(":")[-1]
        if len(stack) == 2 and stack[1] == "test" and local != "assert":
            inherited = {}
            for scope in ns[:-1]:
                inherited.update(scope)
            open_at.append((parser.CurrentByteIndex, name, inherited, attrs))
        stack.append(local)

    def end(name):
        stack.pop()
        ns.pop()
        if len(stack) == 2 and open_at and name == open_at[-1][1]:
            begin, tag, inherited, attrs = open_at.pop()
            # For <a/> the index is that of the tag itself.
            stop = data.index(b">", max(parser.CurrentByteIndex, begin)) + 1
            body = data[begin:stop]
            extra = "".join(
                ' %s="%s"' % (k, v) for k, v in inherited.items()
                if k not in attrs and k != "xmlns")
            head = b"<" + tag.encode()
            found.append(head + extra.encode() + body[len(head):])

    parser.StartElementHandler = start
    parser.EndElementHandler = end
    parser.Parse(data, True)
    return found


def unit_asserts(data):
    """The (kind, rule) expectations of each <test>."""
    out = []
    for test in ET.fromstring(data).findall("{*}test"):
        out.append([[a.tag.split("}")[1], (a.text or "").strip()]
                    for a in test.find("{*}assert")
                    if a.tag.split("}")[1] in ("success", "error")])
    return out


def prepare(args):
    work, manifest = args.work, []
    en = os.path.join(work, "en")

    def add(group, name, data, side, **extra):
        key = "f%04d" % len(manifest)
        with open(os.path.join(work, side + "-in", key + ".xml"), "wb") as out:
            out.write(data)
        manifest.append(dict(key=key, group=group, name=name, side=side, **extra))

    def read(path):
        with open(path, "rb") as f:
            return f.read()

    for group, pattern in (("en-example", "ubl/examples/*"), ("en-testfile", "test/testfiles/*")):
        for path in sorted(glob.glob(os.path.join(en, pattern))):
            if path.lower().endswith(".xml"):
                add(group, os.path.relpath(path, en), read(path), "en")
    for path in sorted(glob.glob(os.path.join(en, "test/*-unit-UBL/*.xml"))):
        data = read(path)
        bodies, asserts = children(data), unit_asserts(data)
        if len(bodies) != len(asserts):
            raise SystemExit("could not split " + path)
        for i, (body, expected) in enumerate(zip(bodies, asserts), 1):
            add("en-unit", "%s#%d" % (os.path.relpath(path, en), i), body, "en", asserts=expected)
    if args.sdk:
        samples = os.path.join(args.sdk, "Data/Samples")
        for path in sorted(glob.glob(os.path.join(samples, "**/*.xml"), recursive=True)):
            # The fatoora script does not quote its arguments, hence the new names.
            add("zatca-sample", os.path.relpath(path, samples), read(path), "zatca")
    with open(os.path.join(work, "manifest.json"), "w") as f:
        json.dump(manifest, f)
    print("%d fixtures" % len(manifest))


def official_en(path):
    if not os.path.exists(path) or os.path.getsize(path) == 0:
        return None
    fatal, warning = set(), set()
    for el in ET.parse(path).getroot().iter("{http://purl.oclc.org/dsdl/svrl}failed-assert"):
        (warning if el.get("flag") == "warning" else fatal).add(el.get("id"))
    return dict(valid=not fatal, fatal=sorted(fatal), warning=sorted(warning), stages=[])


def official_zatca(path):
    with open(path, encoding="utf-8", errors="replace") as f:
        log = f.read()
    result = re.search(r"GLOBAL VALIDATION RESULT = (\w+)", log)
    if not result:
        return None
    fatal, warning, target = set(), set(), None
    for line in log.splitlines():
        if re.search(r"validation errors", line, re.I):
            target = fatal
        elif re.search(r"validation warnings", line, re.I):
            target = warning
        code = re.search(r"CODE : ([^,]+), MESSAGE", line)
        if code and target is not None:
            target.add(code.group(1).strip())
    failed = re.findall(r"\[(\w+)\] validation result : FAILED", log)
    return dict(valid=result.group(1) == "PASSED", fatal=sorted(fatal),
                warning=sorted(warning), stages=failed)


def ours(binary, path):
    run = subprocess.run([binary, "check", path, "--format", "json"],
                         stdout=subprocess.PIPE, stderr=subprocess.PIPE)
    if run.returncode == 2:
        reason = run.stderr.decode("utf-8", "replace").strip().split("check: ", 1)[-1]
        return dict(rejected=reason)
    if run.returncode not in (0, 1):
        raise SystemExit("einvoicectl exited %d on %s" % (run.returncode, path))
    r = json.loads(run.stdout)
    errors = [f for f in r["findings"] if f["severity"] == "error"]
    return dict(rejected=None, profile=r["profile_resolved"], errors=r["summary"]["errors"],
                warnings=r["summary"]["warnings"],
                rules=sorted({f["rule_id"] for f in errors}),
                skipped=[s["rule_id"] for s in r["skipped"]])


def classify(off, us):
    """The document-level class of one fixture."""
    if off is None:
        return "official-error"
    if us["rejected"]:
        return "unsupported-by-ours"
    if off["valid"]:
        return "ours-false-positive" if us["errors"] else "agree-pass"
    if us["errors"]:
        # A rule without an official counterpart counts as the same reason.
        same = any(r not in MAPPING or set(MAPPING[r]) & set(off["fatal"]) for r in us["rules"])
        return "agree-fail" if same else "both-fail-different-reasons"
    if any(br in OUR_ID for br in off["fatal"]):
        return "ours-false-negative"
    return "out-of-subset-so-expected"


def compare_rules(off, us):
    """Yield (our rule, outcome) for every mapped rule that applied."""
    for rule, brs in sorted(MAPPING.items()):
        if rule in ZATCA_ONLY and us["profile"] != "zatca":
            continue
        theirs = any(br in off["fatal"] for br in brs)
        mine = rule in us["rules"]
        if theirs and mine:
            yield rule, "agree-fail"
        elif mine:
            yield rule, "ours-false-positive"
        elif theirs:
            yield rule, "ours-false-negative-skipped" if rule in us["skipped"] else "ours-false-negative"
        else:
            yield rule, "agree-pass"


def table(header, rows):
    out = ["| " + " | ".join(header) + " |", "|" + "---|" * len(header)]
    out += ["| " + " | ".join(str(c).replace("|", "\\|") for c in row) + " |" for row in rows]
    return "\n".join(out)


def percent(n, d):
    return "n/a (0 documents)" if d == 0 else "%d of %d (%.1f%%)" % (n, d, 100.0 * n / d)


def report(args):
    work = args.work
    with open(os.path.join(work, "manifest.json")) as f:
        manifest = json.load(f)
    binary = os.path.join(work, "einvoicectl")
    for fx in manifest:
        out = os.path.join(work, fx["side"] + "-out", fx["key"])
        fx["official"] = (official_en(out + ".xml") if fx["side"] == "en"
                          else official_zatca(out + ".log"))
        fx["ours"] = ours(binary, os.path.join(work, fx["side"] + "-in", fx["key"] + ".xml"))
        fx["class"] = classify(fx["official"], fx["ours"])

    classes = ["agree-pass", "agree-fail", "both-fail-different-reasons", "ours-false-positive", "ours-false-negative",
               "out-of-subset-so-expected", "unsupported-by-ours", "official-error"]
    counts = collections.Counter((fx["group"], fx["class"]) for fx in manifest)
    present = [(g, label) for g, label in GROUPS if any(fx["group"] == g for fx in manifest)]
    total = collections.Counter(fx["class"] for fx in manifest)

    summary_rows = [[label] + [sum(counts[g, c] for c in classes)] + [counts[g, c] for c in classes]
                    for g, label in present]
    summary_rows.append(["All", len(manifest)] + [total[c] for c in classes])

    def rates(group):
        fx = [f for f in manifest if f["group"] in group and f["official"] and not f["ours"]["rejected"]]
        valid = [f for f in fx if f["official"]["valid"]]
        invalid = [f for f in fx if not f["official"]["valid"]]
        return (percent(sum(f["class"] == "ours-false-positive" for f in valid), len(valid)),
                percent(sum(f["ours"]["errors"] == 0 for f in invalid), len(invalid)),
                percent(sum(f["class"] == "ours-false-negative" for f in invalid), len(invalid)))

    rate_rows = [[label] + list(rates({g})) for g, label in present]
    rate_rows.append(["Whole documents (all but unit fragments)"]
                     + list(rates({"en-example", "en-testfile", "zatca-sample"})))

    rule_counts = collections.defaultdict(collections.Counter)
    disagreements = collections.defaultdict(list)
    for fx in manifest:
        off, us = fx["official"], fx["ours"]
        if not off or us["rejected"]:
            continue
        for rule, outcome in compare_rules(off, us):
            rule_counts[rule][outcome] += 1
            if not outcome.startswith("agree"):
                disagreements[rule, outcome].append(fx["name"])

    outcomes = ["agree-pass", "agree-fail", "ours-false-positive", "ours-false-negative",
                "ours-false-negative-skipped"]
    rule_rows = [[r, ", ".join(MAPPING[r])] + [rule_counts[r][o] for o in outcomes]
                 for r in sorted(rule_counts)]
    rule_total = collections.Counter()
    for c in rule_counts.values():
        rule_total.update(c)
    rule_rows.append(["All", ""] + [rule_total[o] for o in outcomes])

    silent_skips = sum(
        outcome == "ours-false-negative-skipped" and fx["ours"]["errors"] == 0
        for fx in manifest if fx["official"] and not fx["ours"]["rejected"]
        for _, outcome in compare_rules(fx["official"], fx["ours"]))

    checked = agreed = 0
    for fx in manifest:
        for kind, br in fx.get("asserts", []):
            if fx["official"]:
                checked += 1
                fired = br in fx["official"]["fatal"] + fx["official"]["warning"]
                agreed += fired == (kind == "error")

    has_zatca = any(fx["group"] == "zatca-sample" for fx in manifest)
    lines = [
        "<!-- Generated by scripts/diff-validate.sh. Do not edit; rerun it. -->",
        "",
        "# Differential check against the official validators",
        "",
        "**This is not a like-for-like comparison.** einvoicectl is a pre-check of 22 rules.",
        "The official validators run the whole EN 16931 Schematron (and, for ZATCA, XSD,",
        "KSA rules, QR, signature and hash checks). A document einvoicectl passes can",
        "still be invalid. The numbers below show where the two differ; they do not rate",
        "einvoicectl as a validator.",
        "",
        "## What was run",
        "",
        table(["Side", "Fixtures", "Official validator"], [
            ["EN 16931", "ConnectingEurope/eInvoicing-EN16931, tag validation-1.3.17 (EUPL-1.2)",
             "`ubl/xslt/EN16931-UBL-validation.xslt` with Saxon-HE 12.9 on eclipse-temurin:21-jre; "
             "a document is invalid if any `fatal` assert fails. No XSD."],
            ["ZATCA", "`Data/Samples` of the ZATCA Java SDK 238-R3.4.9" if has_zatca
             else "**Not run**: the SDK archive was not provided",
             "`fatoora -validate -invoice <file>` on eclipse-temurin:11-jre (its readme requires "
             "Java 11 to 14); verdict is `GLOBAL VALIDATION RESULT`" if has_zatca else "not run"],
        ]),
        "",
        "einvoicectl ran as `check <file> --format json` (profile `auto`). Fixtures were",
        "fetched into a temporary directory and are not part of this repository.",
        "",
        "Reproduce (read the SDK terms at https://sandbox.zatca.gov.sa/downloadSDK first):",
        "",
        "```sh",
        "ZATCA_ACCEPT_TERMS=1 scripts/diff-validate.sh",
        "```",
        "",
        "Harness check: of %d `success`/`error` expectations written in the EN unit tests, the" % checked,
        "official XSLT as run here met %d." % agreed,
        "",
        HISTORY,
        "## Document verdicts",
        "",
        table(["Group", "N"] + classes, summary_rows),
        "",
        "- `agree-fail`: both rejected, and at least one rule we flagged also failed officially.",
        "- `both-fail-different-reasons`: both rejected, but nothing we flagged failed officially.",
        "  This is not agreement.",
        "- `ours-false-negative`: officially invalid, we report no error, and a failed official",
        "  rule is one we claim to pre-check.",
        "- `out-of-subset-so-expected`: officially invalid only for rules we do not implement.",
        "- `unsupported-by-ours`: einvoicectl refuses the input (exit 2), mostly the",
        "  `CreditNote-2` root, which v0.1 does not support. Left out of the rates.",
        "",
        "## Rates",
        "",
        table(["Group", "Official-valid documents we flag (false positives)",
               "Official-invalid documents we pass (all misses)",
               "of which a rule we claim to check"], rate_rows),
        "",
        "The unit fragments are deliberately incomplete invoices written to exercise one rule",
        "each, so their document verdicts say little about real invoices. They are useful for",
        "the per-rule comparison.",
        "",
        "## Per rule",
        "",
        "One row per rule with an official counterpart: did the official rule(s) fire, and did",
        "ours, on the same document. Fixtures of every group, unit fragments included.",
        "`skipped` means our rule could not run because an input it needs was absent.",
        "",
        table(["Our rule", "Official"] + outcomes, rule_rows),
        "",
        "Of the `ours-false-negative-skipped` cases, %d were on a document for which einvoicectl"
        " reported no error at all." % silent_skips,
        "",
        "EINV-S-001, EINV-QR-002, EINV-QR-003 and EINV-P-001 have no single official",
        "counterpart and are not in this table.",
        "",
        "## Every disagreement",
        "",
    ]
    unexplained = []
    for (rule, outcome), names in sorted(disagreements.items()):
        why = EXPLANATIONS.get((rule, outcome))
        if why is None:
            unexplained.append((rule, outcome))
        lines += ["### %s: %s (%d)" % (rule, outcome, len(names)), "",
                  why or "**UNEXPLAINED**", "",
                  "Fixtures: " + ", ".join("`%s`" % n for n in names), ""]
    if not disagreements:
        lines += ["None.", ""]

    lines += ["## Whole documents that differ", ""]
    rows = []
    for fx in manifest:
        if fx["group"] != "en-unit" and fx["class"] not in ("agree-pass",):
            off, us = fx["official"], fx["ours"]
            rows.append([fx["name"], verdict(off), ours_cell(us), fx["class"]])
    lines += [table(["Fixture", "Official", "Ours", "Class"], rows), "",
              "All %d fixtures are listed in [differential-fixtures.tsv](differential-fixtures.tsv)." % len(manifest), ""]

    with open(args.doc, "w") as f:
        f.write("\n".join(lines))
    with open(args.table, "w") as f:
        f.write("group\tfixture\tofficial_verdict\tofficial_rule_ids\tour_error_count\tour_rule_ids\tclass\n")
        for fx in manifest:
            off, us = fx["official"], fx["ours"]
            f.write("\t".join([
                fx["group"], fx["name"],
                "error" if not off else ("valid" if off["valid"] else "invalid"),
                ",".join(off["fatal"]) if off else "",
                "" if us["rejected"] else str(us["errors"]),
                "" if us["rejected"] else ",".join(us["rules"]),
                fx["class"],
            ]) + "\n")

    print("fixtures: %d" % len(manifest))
    for c in classes:
        print("  %-28s %d" % (c, total[c]))
    for row in rate_rows:
        print("%s | false positives %s | all misses %s | in-subset misses %s" % tuple(row))
    print("per rule: " + ", ".join("%s %d" % (o, rule_total[o]) for o in outcomes))
    print("unit expectations met by the official XSLT: %d of %d" % (agreed, checked))
    for rule, outcome in unexplained:
        print("UNEXPLAINED %s %s: %s" % (rule, outcome, disagreements[rule, outcome][:6]))


def verdict(off):
    if not off:
        return "error"
    if off["valid"]:
        return "valid"
    ids = off["fatal"]
    shown = ", ".join(ids[:8]) + (" +%d more" % (len(ids) - 8) if len(ids) > 8 else "")
    if off["stages"]:
        shown = "failed stages %s; %s" % ("/".join(off["stages"]), shown)
    return "invalid: " + shown


def ours_cell(us):
    if us["rejected"]:
        return "rejected: " + us["rejected"]
    return "%d errors %s" % (us["errors"], ", ".join(us["rules"]))


def main():
    p = argparse.ArgumentParser()
    sub = p.add_subparsers(dest="command", required=True)
    a = sub.add_parser("prepare")
    a.add_argument("--work", required=True)
    a.add_argument("--sdk")
    a.set_defaults(run=prepare)
    b = sub.add_parser("report")
    b.add_argument("--work", required=True)
    b.add_argument("--doc", required=True)
    b.add_argument("--table", required=True)
    b.set_defaults(run=report)
    args = p.parse_args()
    args.run(args)


if __name__ == "__main__":
    main()
