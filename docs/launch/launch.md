# Launch drafts

Drafts only. Post after v0.1.0 is pushed and `main` contains the differential doc (the links point there).
Differential figures come from [../differential.md](../differential.md).

## Show HN

**Title** (74 characters; limit 80):

Show HN: Einvoicectl – an EN 16931 / ZATCA invoice pre-check for AI agents

**Body:**

A small EN 16931 / ZATCA pre-check for agents, in Go — 22 rules, one binary, MCP included; it covers only that subset, with no hash, signature, XSD or Schematron validation. It is not a compliance certificate and it is not affiliated with ZATCA.

What it does for an agent: it calls the validate_invoice MCP tool with the XML of a UBL invoice and gets back findings with a rule ID, an XML path and a plain-language message, for example `EINV-S-003: issue date (BT-2) "2026-02-30" is not a calendar date in YYYY-MM-DD form`. explain_rule says what the rule is based on and how to fix it. The same checks run from the CLI.

Try it (Go 1.25+, synthetic invoice with deliberate errors; exit status 1 is expected):

    git clone https://github.com/iAhmadZain/einvoicectl && cd einvoicectl && go run ./cmd/einvoicectl check testdata/bad.xml

Why not the official ZATCA SDK? Use it. It is ZATCA's own validator, it covers far more (XSD, the full Schematron and KSA rules, signing, hashes), and a clean result from my tool does not mean ZATCA will accept the invoice. einvoicectl is for the earlier step: a quick check with output an agent or CI job can read.

I compared it with the official validators on the EN 16931 test suite and the ZATCA SDK samples. The first run found real bugs: it flagged 12 of the 13 ZATCA samples the SDK accepts. After fixing them it flags none of the 56 officially valid whole documents (the fixes were written against those same samples, so this is not an independent accuracy figure), and it still passes 6 of the 7 samples the SDK rejects, for reasons outside the 22 rules. Every disagreement is listed: https://github.com/iAhmadZain/einvoicectl/blob/main/docs/differential.md

Repo (Apache-2.0): https://github.com/iAhmadZain/einvoicectl
Demo page: https://sarmad.digital/einvoicectl/

## X thread

**1/5** (206 of 280)

```text
A small EN 16931 / ZATCA pre-check for agents, in Go — 22 rules, one binary, MCP included. Subset only: no hash, signature, XSD or Schematron checks. Not a compliance certificate; not affiliated with ZATCA.
```

**2/5** (235 of 280)

```text
An agent calls validate_invoice with UBL XML and gets findings it can act on:

EINV-S-003: issue date (BT-2) "2026-02-30" is not a calendar date in YYYY-MM-DD form

Rule ID, XML path, plain message. explain_rule tells it how to fix it.
```

**3/5** (164 of 280)

```text
30-second try (Go 1.25+; the sample invoice is broken on purpose):

git clone https://github.com/iAhmadZain/einvoicectl
cd einvoicectl
go run ./cmd/einvoicectl check testdata/bad.xml
```

**4/5** (248 of 280)

```text
Checked against the official validators. First run: it wrongly flagged 12 of 13 SDK-valid ZATCA samples. Fixed. Now 0 of 56 valid documents flagged (same samples used for the fixes), and 6 of 7 SDK-rejected samples still pass: outside the 22 rules.
```

**5/5** (175 of 280)

```text
It does not replace the official ZATCA SDK, which checks far more and signs. Use this as the quick step before it.

Code: https://github.com/iAhmadZain/einvoicectl
Demo: https://sarmad.digital/einvoicectl/
```

## LinkedIn / dev.to

I built einvoicectl, a small EN 16931 / ZATCA pre-check for agents, in Go — 22 rules, one binary, MCP included. It checks only that subset (no hash, signature, XSD or Schematron validation), it is not a compliance certificate, and it is not affiliated with ZATCA. An AI agent can call validate_invoice on a UBL invoice and get plain-language findings with rule IDs and XML paths, then fix them before the invoice reaches a full validator such as ZATCA's official SDK, which you should still use. Code: https://github.com/iAhmadZain/einvoicectl · Demo: https://sarmad.digital/einvoicectl/
