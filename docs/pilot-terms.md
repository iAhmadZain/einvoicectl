# einvoicectl pilot terms (DRAFT)

**Draft. A lawyer must review this text before it is sent to anyone.**

Provider: Sarmad Digital LTD ("we"). Client: the business that sends invoices
("you"). Contact: info@sarmad.digital.

## What the pilot is

- You send a sample of your invoices as UBL 2.1 XML, by a channel we agree on.
  The sample size is agreed in writing before you send it.
- We check them and return a findings report: what was found, on how many
  invoices, where in the XML, what to change and who would normally change it.
- The checks are a pre-check of **22 rules**, a subset of EN 16931 / ZATCA. The
  report lists what was not checked.

The report is **not a compliance certificate**. "No findings" means only that
the rules we ran found nothing. It does not replace the ZATCA SDK or the Fatoora
platform, and you should not rely on it to conclude that ZATCA or anyone else
will accept an invoice. We are not affiliated with or endorsed by ZATCA. We do
not sign, submit, clear or report invoices, and we do not change your files.

## Price

USD 750, fixed fee, excluding VAT and any other tax.

## Your data

- Your files are processed locally, on a computer we control.
- We do not upload them, or anything derived from them, to any AI model or
  third-party service without your written consent.
- We delete your files and the reports derived from them within 30 days after we
  deliver the report, unless we agree otherwise in writing.
- We use anonymised examples from your invoices only with your written
  permission.
- Send only what the check needs. If you can send test or redacted data, do so.

## The ZATCA SDK

If agreed, we may also run the official ZATCA SDK on your files, on the same
computer, and show its results in a separate section of the report. The SDK is
ZATCA's software under ZATCA's terms. Those are its results, not ours.

## No guarantee and liability

The pilot is provided without any guarantee of compliance, acceptance or
completeness. To the extent the law allows, our total liability for the pilot is
limited to the fees you paid for it.

Governing law and courts: **[to be decided; review by a lawyer before use]**.

---

## Internal notes (remove before sending)

- The SDK's terms (https://sandbox.zatca.gov.sa/downloadSDK) have not been
  reviewed for commercial use. Review them before a client relies on an SDK
  result or is charged for one. Until then, treat the SDK section as for our own
  cross-check.
- Personal data in invoices (for example under the Saudi PDPL), cross-border
  transfer and the transfer channel need the same legal review.
- Send only `pilot-report.md` and `pilot-findings.csv`.
  `PRIVATE-invoice-index.csv` holds the client's file names; go through it with
  the client only if they ask which invoice is which. The output of
  `einvoicectl batch` holds invoice values: do not paste it into an AI assistant.
- Delete the client's files, `pilot-out/` and any copies by the date above.
