# Provenance

What each rule rests on. Third-party documents were read, not copied into this repository.

## Sources

| Source | Where | Identity |
|---|---|---|
| EN 16931 validation artefacts, tag validation-1.3.17 (EUPL-1.2) | https://github.com/ConnectingEurope/eInvoicing-EN16931 | commit d0dea7300c2ad60d50af4a4f31e122fdbf7c0ed3 |
| ZATCA XML Implementation Standard v1.2, 2023-05-19 ("XML std") | https://zatca.gov.sa/ar/E-Invoicing/SystemsDevelopers/Documents/20230519_ZATCA_Electronic_Invoice_XML_Implementation_Standard_%20vF.pdf | sha256 5aa15ff95efb98d3696083c309470d116d7e93ea7e134cca63f9680bc112685e |
| ZATCA Security Features Implementation Standards v1.2 ("sec") | https://zatca.gov.sa/ar/E-Invoicing/SystemsDevelopers/Documents/20230519_ZATCA_Electronic_Invoice_Security_Features_Implementation_Standards_vF.pdf | sha256 9049935ee34f9d491c592151506984944d036b5f946f77b443321bf580e704d4 |
| ZATCA E-invoicing Detailed Technical Guidelines ("guide") | https://zatca.gov.sa/ar/E-Invoicing/Introduction/Guidelines/Documents/E-invoicing%20Detailed%20Technical%20Guidelines.pdf | sha256 56244c72702e9a5aab7f9ba9900d2b15d91e6cfc05c118cf44c62558df941484 |

Page numbers are PDF pages. These are the files served on 2026-12-24; newer
revisions may exist.

## Rules

| Rule | Source id | Artefact | What was verified | Date | Result |
|---|---|---|---|---|---|
| EINV-S-001 | UBL 2.1 Invoice-2 namespace | EN16931-UBL-validation-preprocessed.sch (ns declarations) | Root element name and namespace; the UBL XSD package itself was not fetched | 2026-12-24 | PARTLY CONFIRMED |
| EINV-S-002 | BR-02 | UBL/EN16931-UBL-model.sch | cbc:ID non-empty; no length limit | 2026-12-24 | CONFIRMED |
| EINV-S-003 | BR-03 | UBL/EN16931-UBL-model.sch | cbc:IssueDate non-empty. The YYYY-MM-DD and calendar check is the XSD date type, XSD not fetched | 2026-12-24 | CONFIRMED (presence) |
| EINV-S-004 | BR-04, BR-CL-01; BR-KSA-06 | codelist/EN16931-UBL-codes.sch; XML std p48 | Presence; 50-code invoice list matches exactly; @name is NNPNESB, NN 01 or 02, flags 0/1 | 2026-12-24 | CONFIRMED |
| EINV-S-005 | BR-05, BR-CL-04 | model.sch; codes.sch | Presence; 178-code currency list matches exactly | 2026-12-24 | CONFIRMED |
| EINV-S-006 | BR-06 | UBL/EN16931-UBL-model.sch | AccountingSupplierParty/Party/PartyLegalEntity/RegistrationName | 2026-12-24 | CONFIRMED |
| EINV-S-007 | BR-07 | UBL/EN16931-UBL-model.sch | AccountingCustomerParty/Party/PartyLegalEntity/RegistrationName | 2026-12-24 | CONFIRMED |
| EINV-S-008 | BR-08, BR-09, BR-CL-14 | model.sch; codes.sch | BR-08 requires only that PostalAddress exists; BR-09 the country code; 251-code list matches exactly. Street, city and postcode are NOT required | 2026-12-24 | CONFIRMED (narrowed) |
| EINV-S-009 | BR-16, BR-21, BR-22, BR-23, BR-24, BR-25 | UBL/EN16931-UBL-model.sch | InvoiceLine exists; ID, InvoicedQuantity, @unitCode, LineExtensionAmount, Item/Name | 2026-12-24 | CONFIRMED |
| EINV-S-010 | BR-12, BR-13, BR-14, BR-15 | UBL/EN16931-UBL-model.sch; abstract/EN16931-model.sch | The four LegalMonetaryTotal amounts exist. The Schematron tests existence only; requiring a non-empty plain decimal is stricter and ours | 2026-12-24 | CONFIRMED |
| EINV-S-011 | BR-CO-18; BT-110 | UBL/EN16931-UBL-model.sch | cac:TaxTotal/cac:TaxSubtotal exists. Requiring BT-110 in the document currency follows from BR-CO-15 | 2026-12-24 | CONFIRMED |
| EINV-S-012 | BR-KSA-39, BR-KSA-40 | XML std p56 | Seller VAT number at PartyTaxScheme/CompanyID; 15 digits, first and last 3 | 2026-12-24 | CONFIRMED |
| EINV-S-013 | BR-KSA-03 | XML std p47 | cbc:UUID present; letters, digits and dashes only. No 8-4-4-4-12 or version requirement | 2026-12-24 | CONFIRMED (narrowed) |
| EINV-CO-010 | BR-CO-10 | preprocessed .sch | BT-106 = round(sum(lines)*100) div 100; BT-106 itself not rounded | 2026-12-24 | CONFIRMED |
| EINV-CO-013 | BR-CO-13 | preprocessed .sch | 106 - 107 + 108; exact comparison when neither 107 nor 108 exists | 2026-12-24 | CONFIRMED |
| EINV-CO-014 | BR-CO-14 | preprocessed .sch | TaxAmount = rounded sum of subtotal TaxAmount; no subtotals is not checked | 2026-12-24 | CONFIRMED |
| EINV-CO-015 | BR-CO-15 | preprocessed .sch | Exactly one TaxAmount in the document currency; 112 = round(109 + 110) | 2026-12-24 | CONFIRMED |
| EINV-CO-016 | BR-CO-16 | preprocessed .sch | Four branches by presence of PrepaidAmount and PayableRoundingAmount, rounding as written | 2026-12-24 | CONFIRMED |
| EINV-CO-017 | BR-CO-17 | preprocessed .sch | abs(tax) within 1 (strict) of round2(abs(taxable)*rate/100); round(rate)=0 or no VAT-scheme rate requires round(tax)=0. The v2 plan formula differs; the artefact is followed | 2026-12-24 | CONFIRMED |
| EINV-QR-001 | BR-KSA-27; Security std section 4 | XML std p54; sec p20, p25-26; guide p48 | XPath with cbc:ID=QR; one-byte tag and length, base64; tags 1-5 UTF-8; timestamp ISO 8601 (example with Z); Fatoora adds the QR for standard invoices at clearance | 2026-12-24 | CONFIRMED |
| EINV-QR-002 | Security std tags 3-5; BR-KSA-70 | sec p26; XML std p58 | Tag 3 issue date-time, 4 total with VAT, 5 VAT total (BT-110); a time without Z is AST. Reading tag 4 as BT-112 and comparing instants are our interpretation | 2026-12-24 | CONFIRMED (tags) |
| EINV-QR-003 | Security std tags 6-9 | sec p25-26 | 6 hash, 7 signature, 8 public key; 9 only for simplified invoices and notes. Contents are not checked | 2026-12-24 | CONFIRMED (presence) |
| EINV-P-001 | einvoicectl parse guard | - | Own rule: a singleton element repeated | 2026-12-24 | n/a |

## Changes from the differential check

Checked 2026-12-24 against ZATCA SDK 238-R3.4.9 and recorded in
[differential.md](differential.md). These override the rows above under `zatca`.

| Rule | Basis |
|---|---|
| EINV-CO-015 | The SDK's `CEN-EN16931-UBL.xsl` takes BR-CO-15 as BT-112 = BT-109 + the sum of all `cac:TaxSubtotal/cbc:TaxAmount`; XML std BR-KSA-EN16931-08/09 require a second `cac:TaxTotal` without subtotals |
| EINV-S-007 | The same file has no BR-07; XML std BR-KSA-42, BR-KSA-25 and BR-KSA-71 say when the buyer name is required |
| EINV-QR-001 to 003 | The SDK runs QR validation for simplified invoices only, and accepts its standard samples; Fatoora adds the QR at clearance (row above). Warnings on standard invoices are our choice |

## Other facts

| Fact | Result |
|---|---|
| BT-23 (cbc:ProfileID) must be "reporting:1.0" (BR-KSA-EN16931-01, XML std p66) | CONFIRMED; used by --profile auto |
| A CustomizationID value that marks a ZATCA invoice | UNVERIFIED: the term does not occur in the three ZATCA documents; not used |
| Official ZATCA sample invoices | Not fetched; all fixtures here are synthetic |
| Whether tags 6-9 hold raw bytes or base64 text | Not settled (sec says bytes for tag 6; a guide example shows base64 text); contents are not checked |
