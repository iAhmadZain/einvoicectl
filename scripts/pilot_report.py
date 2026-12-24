#!/usr/bin/env python3
"""Anonymised report builder for scripts/pilot-report.sh.

Nothing taken from a client file may reach the report or the findings CSV.
Messages are therefore rebuilt from the fixed text of the templates below, and
a message that matches none is withheld.
"""

import argparse
import collections
import csv
import datetime
import json
import os
import re
import shutil
import sys

sys.dont_write_bytecode = True
from diff_report import official_zatca  # noqa: E402  (same SDK log parser)

V = "[value]"

# The messages of internal/rules, with {} where they quote the invoice. A
# literal in braces is a fixed word the rules choose, kept as it is.
TEMPLATES = """
root element is not a UBL 2.1 Invoice
invoice number (BT-1) is missing or empty
issue date (BT-2) is missing or empty
issue date (BT-2) {} is not a calendar date in YYYY-MM-DD form
invoice type code (BT-3) is missing or empty
381 is a credit-note type code; credit notes are out of scope in v0.1
invoice type code (BT-3) {} is not in the accepted code list
transaction code {} is not 01 or 02 followed by five 0/1 flags
invoice currency code (BT-5) is missing or empty
invoice currency code (BT-5) {} is not an ISO 4217 code
seller name (BT-27) is missing or empty
buyer name (BT-44) is missing or empty
seller postal address (BG-5) is missing
seller country code (BT-40) is missing or empty
seller country code (BT-40) {} is not an ISO 3166-1 alpha-2 code
an invoice needs at least one invoice line (BG-25)
line identifier (BT-126) is missing or empty
invoiced quantity (BT-129) is missing or empty
invoiced quantity (BT-129) {} is not a decimal
quantity unit of measure code (BT-130) is missing or empty
line net amount (BT-131) is missing or empty
line net amount (BT-131) {} is not a decimal
item name (BT-153) is missing or empty
LineExtensionAmount (BT-106) is missing or empty
TaxExclusiveAmount (BT-109) is missing or empty
TaxInclusiveAmount (BT-112) is missing or empty
PayableAmount (BT-115) is missing or empty
LineExtensionAmount (BT-106): amount {} is not a decimal
TaxExclusiveAmount (BT-109): amount {} is not a decimal
TaxInclusiveAmount (BT-112): amount {} is not a decimal
PayableAmount (BT-115): amount {} is not a decimal
no VAT breakdown group (BG-23)
no VAT total (BT-110) in the document currency
VAT total (BT-110) is missing or empty
VAT total (BT-110) {} is not a decimal
seller VAT registration number (BT-31) is missing or empty
seller tax registration has TaxScheme {}, want VAT
seller VAT number {} is not 15 digits starting and ending with 3
UUID (KSA-1) is missing or empty
UUID (KSA-1) {} has characters other than letters, digits and dashes
{} is not a decimal number
line total (BT-106) is {} but the lines add up to {}
total without VAT (BT-109) is {} but should be {}
VAT total (BT-110) is {} but should be {}
total with VAT (BT-112) is {} but should be {}
amount due (BT-115) is {} but should be {}
{} cac:TaxTotal amounts are in the document currency; there must be one
VAT amount (BT-117) is {} but the group has no VAT rate
VAT amount (BT-117) is {} but the VAT rate is {}
VAT amount (BT-117) is {} but {}% of {} is {}
QR code is missing
malformed QR TLV: not base64
malformed QR TLV: payload is empty
malformed QR TLV: one trailing byte after the last field
malformed QR TLV: tag {} has length 0
malformed QR TLV: tag {} declares {} bytes but {} remain
malformed QR TLV: tag {} appears twice
malformed QR TLV: tag {} is not UTF-8
tag {1|2|3|4|5|6|7|8|9} is missing
tag {1|2|3|4|5} is missing or empty
tag 2 (seller VAT number) {} is not 15 digits starting and ending with 3
tag 3 (timestamp) {} is not an ISO 8601 date-time
tag {4|5} (amount) {} is not a decimal number
QR tag {4|5} is {} but the total with VAT (BT-112) is {}
QR tag {4|5} is {} but the VAT total (BT-110) is {}
QR tag 3 {} is not an ISO 8601 date-time
QR tag 3 is {} but the issue date is {}
QR tag 3 is {}: the date matches but the issue time is {}
issue date and time {} are not a date-time
QR tag 3 is {} but the invoice was issued {}
element appears {} times but may appear once; only the first was checked
""".strip().splitlines()

WITHHELD = "message withheld (it did not match a known form)"
HOLE = re.compile(r"\{([^}]*)\}")


def compile_template(template):
    parts, pattern, out = HOLE.split(template), "", ""
    for i, part in enumerate(parts):
        if i % 2 == 0:
            pattern, out = pattern + re.escape(part), out + part
        elif part:
            pattern, out = pattern + "(" + part + ")", out + "\0"
        else:
            pattern, out = pattern + ".*?", out + V
    return re.compile(pattern + r"\Z", re.S), out


COMPILED = [compile_template(t) for t in TEMPLATES]


def redact(message):
    for pattern, out in COMPILED:
        match = pattern.match(message)
        if match:
            for kept in match.groups():
                out = out.replace("\0", kept, 1)
            return out
    return WITHHELD


def safe_path(path):
    return path if re.match(r"[A-Za-z0-9_:/\[\]='@.\-]*\Z", path) else "(path withheld)"


DATA = "accountant/data"
ERP = "ERP vendor"
DEV = "developer"
SIGNING = "signing-layer (not checked)"

# A first suggestion of who fixes a finding; the operator confirms it.
OWNERS = dict.fromkeys(["EINV-S-006", "EINV-S-007", "EINV-S-008", "EINV-S-012"], DATA)
OWNERS.update(dict.fromkeys(["EINV-S-001", "EINV-P-001"], DEV))
OWNERS["EINV-QR-003"] = SIGNING

# Why a file was not read. The parser's own text can quote the file.
UNREAD = [
    ("exceeds 10 MiB", "larger than the 10 MiB limit"),
    ("cannot read file", "the file could not be opened"),
    ("DOCTYPE", "it has a DOCTYPE or ENTITY declaration, which is not accepted"),
    ("CreditNote-2", "UBL CreditNote-2 documents are not supported"),
    ("root element is not", "not a UBL 2.1 Invoice"),
    ("UTF-", "not UTF-8 encoded"),
    ("not well-formed", "not well-formed XML"),
]


def unread_reason(error):
    return next((reason for needle, reason in UNREAD if needle in error), "not a supported XML invoice")


def cell(value):
    """A CSV cell that a spreadsheet will not run as a formula."""
    value = str(value)
    return "'" + value if value[:1] in ("=", "+", "-", "@", "\t", "\r", "\n") else value


def md(value):
    """Text for one Markdown table cell or line."""
    value = " ".join(str(value).split())
    for old, new in (("&", "&amp;"), ("<", "&lt;"), (">", "&gt;"), ("|", "\\|")):
        value = value.replace(old, new)
    return value


def table(header, rows):
    out = ["| " + " | ".join(header) + " |", "|" + "---|" * len(header)]
    return out + ["| " + " | ".join(md(c) for c in row) + " |" for row in rows]


def load(work):
    """The batch rows, each with its invoice id, and the summary row."""
    with open(os.path.join(work, "batch.jsonl"), encoding="utf-8") as f:
        rows = [json.loads(line) for line in f]
    files = rows[:-1]
    for i, row in enumerate(files, 1):
        row["id"] = "invoice_%03d" % i
    return files, rows[-1]


def stage(args):
    """Copy the readable invoices under their ids for the SDK helper."""
    files, _ = load(args.work)
    for row in files:
        if "parse_error" not in row:
            shutil.copyfile(os.path.join(args.dir, row["file"]),
                            os.path.join(args.work, "stage", row["id"] + ".xml"))


def sdk_results(work, note, readable):
    """Verdicts by invoice id, or the reason the SDK was not run."""
    if note:
        return None, note
    results = {}
    for row in readable:
        log = os.path.join(work, "sdk-logs", row["id"] + ".log")
        result = official_zatca(log) if os.path.exists(log) else None
        if result is None:
            results[row["id"]] = ("NO RESULT", "-", "-")
            continue
        code = re.compile(r"[A-Za-z0-9_.\-]+\Z")
        codes = [c for c in result["fatal"] if code.match(c)]
        results[row["id"]] = ("PASSED" if result["valid"] else "FAILED",
                              ", ".join(result["stages"]) or "-", ", ".join(codes) or "-")
    return results, ""


def report(args):
    files, summary = load(args.work)
    with open(os.path.join(args.work, "rules.json"), encoding="utf-8") as f:
        catalog = json.load(f)
    rules = {r["id"]: r for r in (catalog["rules"] if isinstance(catalog, dict) else catalog)}
    readable = [r for r in files if "parse_error" not in r]
    unread = [r for r in files if "parse_error" in r]
    note = ""
    if args.sdk_note:
        with open(args.sdk_note, encoding="utf-8") as f:
            note = f.read().strip()
    sdk, sdk_note = sdk_results(args.work, note, readable)

    findings, groups, omitted = [], collections.OrderedDict(), 0
    for row in readable:
        omitted += row["truncated"].get("findings_omitted", 0)
        for f in row["findings"]:
            rule = f["rule_id"]
            path = safe_path(f["location"])
            message = redact(f["message"])
            owner = OWNERS.get(rule, ERP)
            element = re.sub(r"\[\d+\]", "", path)
            title = rules.get(rule, {}).get("title", rule)
            group = "%s (%s) %s" % (title, rule, element.rsplit("/", 1)[-1])
            findings.append([row["id"], rule, f["severity"], path, message, group, owner])
            g = groups.setdefault((rule, element, message), dict(
                title=title, rule=rule, path=element, message=message, owner=owner,
                severity=f["severity"], invoices=[], count=0))
            g["count"] += 1
            if row["id"] not in g["invoices"]:
                g["invoices"].append(row["id"])

    ordered = sorted(groups.values(), key=lambda g: (
        g["severity"] != "error", -len(g["invoices"]), g["rule"], g["path"], g["message"]))

    generated = datetime.datetime.now(datetime.timezone.utc).strftime("%Y-%m-%d %H:%M UTC")
    profiles = collections.Counter(r["profile"] for r in readable)
    lines = [
        "# E-invoice pre-check: pilot findings report",
        "",
        "Generated: " + generated,
    ]
    if args.client_label:
        lines.append("Prepared for: " + md(args.client_label))
    lines += [
        "Ruleset: %s; profile requested: %s; applied: %s" % (
            summary["ruleset"], summary["profile_requested"],
            ", ".join("%s (%d)" % p for p in sorted(profiles.items())) or "none"),
        "Tool: einvoicectl " + summary["version"],
        "",
        "**This is a pre-check of a 22-rule subset. It is not a compliance certificate** and it",
        "does not say that ZATCA or anyone else will accept an invoice.",
        "einvoicectl is not affiliated with or endorsed by ZATCA. The en16931 profile runs 17 of the rules and the",
        "zatca profile runs all 22. A clean result means only no findings in the rules we run.",
        "See \"What was not checked\" below.",
        "",
        "## Scope",
        "",
    ]
    lines += table(["", "Count"], [
        ["Invoices received", summary["files"]],
        ["Read", summary["readable"]],
        ["Not read", summary["parse_errors"]],
        ["No findings", summary["clean"]],
        ["With errors", summary["files_with_errors"]],
        ["With warnings", summary["files_with_warnings"]],
    ])
    if summary["skipped_entries"]:
        lines += ["", "%d hidden or non-regular .xml entries were ignored." % summary["skipped_entries"]]
    if unread:
        lines += ["", "Invoices that were not read were not checked at all:", ""]
        lines += table(["Invoice", "Reason"], [[r["id"], unread_reason(r["parse_error"])] for r in unread])

    lines += ["", "## Root causes", ""]
    if not ordered:
        lines.append("No findings in the rules we run, on the invoices that were read.")
    else:
        lines.append("The same problem on several invoices is listed once. Errors come first, then the "
                     "most widespread.")
        lines.append("\"Who fixes it\" is a first suggestion, to be confirmed with you.")
    for i, g in enumerate(ordered, 1):
        n = len(g["invoices"])
        lines += [
            "",
            "### %d. %s (%s) at %s - %d invoice%s" % (
                i, md(g["title"]), g["rule"], g["path"].rsplit("/", 1)[-1], n, "" if n == 1 else "s"),
            "",
            "- Finding: %s (%s, %d occurrence%s)" % (
                md(g["message"]), g["severity"], g["count"], "" if g["count"] == 1 else "s"),
            "- Where: `%s`" % g["path"],
            "- What to change: %s" % md(rules.get(g["rule"], {}).get("explanation", "See the rule reference.")),
            "- Who fixes it: %s" % g["owner"],
            "- Example: %s" % g["invoices"][0],
        ]
    if omitted:
        lines += ["", "%d further findings were not listed (each invoice lists a capped number), "
                  "so the counts above are lower bounds." % omitted]

    lines += ["", "## Per invoice", ""]
    header = ["Invoice", "Profile", "Errors", "Warnings", "Rules skipped"]
    if sdk is not None:
        header.append("SDK result")
    rows = []
    for r in files:
        if "parse_error" in r:
            row = [r["id"], "not read", "-", "-", "-"]
        else:
            s = r["summary"]
            row = [r["id"], r["profile"], s["errors"], s["warnings"], s["rules_skipped"]]
        if sdk is not None:
            row.append(sdk.get(r["id"], ("not run",))[0])
        rows.append(row)
    lines += table(header, rows)
    lines += ["", "A skipped rule was not evaluated, for example because a value it needs is absent."]

    lines += ["", "## What was not checked", ""]
    lines += ["- " + md(n) for n in summary["not_checked"]]

    lines += ["", "## Official ZATCA SDK result - outside our 22-rule subset", ""]
    if sdk is None:
        lines.append("Not run: " + md(sdk_note))
    else:
        lines += [
            "These results come from the ZATCA SDK, run on this machine, not from einvoicectl.",
            "PASSED or FAILED is the SDK's own GLOBAL VALIDATION RESULT. It is not an acceptance",
            "by ZATCA. The SDK also checks signatures, certificates and hashes, so unsigned test",
            "invoices can fail for those reasons. Only the codes are listed here.",
            "",
        ]
        lines += table(["Invoice", "SDK result", "Failed stages", "Error codes"],
                       [[i] + list(v) for i, v in sorted(sdk.items())])

    lines += [
        "",
        "## Next steps",
        "",
        "a. Fix the root causes above, then send us the next batch so that we can run the same "
        "checks again.",
        "b. The pilot is a $750 fixed fee (excluding VAT). If you want this repeated, we can agree "
        "monthly batch reviews in writing after it.",
        "",
    ]

    with open(os.path.join(args.out, "pilot-report.md"), "w", encoding="utf-8") as f:
        f.write("\n".join(lines))
    write_csv(os.path.join(args.out, "pilot-findings.csv"),
              ["invoice", "rule_id", "severity", "xml_path", "message", "group", "owner"], findings)
    # File names identify the client's documents: this file stays with us.
    write_csv(os.path.join(args.out, "PRIVATE-invoice-index.csv"),
              ["invoice", "file", "not_read_because"],
              [[r["id"], r["file"], r.get("parse_error", "")] for r in files])


def write_csv(path, header, rows):
    with open(path, "w", encoding="utf-8", errors="replace", newline="") as f:
        out = csv.writer(f, lineterminator="\n")
        out.writerow(header)
        out.writerows([cell(c) for c in row] for row in rows)


def main():
    p = argparse.ArgumentParser()
    sub = p.add_subparsers(dest="command", required=True)
    a = sub.add_parser("stage")
    a.add_argument("--work", required=True)
    a.add_argument("--dir", required=True)
    a.set_defaults(run=stage)
    b = sub.add_parser("report")
    b.add_argument("--work", required=True)
    b.add_argument("--out", required=True)
    b.add_argument("--client-label", default="")
    b.add_argument("--sdk-note", help="file that says why the SDK was not run")
    b.set_defaults(run=report)
    args = p.parse_args()
    args.run(args)


if __name__ == "__main__":
    main()
