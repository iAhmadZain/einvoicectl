package rules

import (
	"fmt"
	"math/big"
	"strings"

	"github.com/iAhmadZain/einvoicectl/internal/num"
	"github.com/iAhmadZain/einvoicectl/internal/ubl"
)

const (
	monetaryTotal = "/ubl:Invoice/cac:LegalMonetaryTotal"
	taxTotal      = "/ubl:Invoice/cac:TaxTotal"
)

// calculation collects what an arithmetic rule finds: unparsable values and
// mismatches fail the rule; otherwise a missing input skips it.
type calculation struct {
	problems []problem
	missing  string // first required input that was absent
	profile  Profile
}

// amount parses a required value. It returns nil if the value is absent or
// unparsable, and records why.
func (c *calculation) amount(value, location string) *big.Rat {
	if blank(value) {
		c.need(location)
		return nil
	}
	r, err := num.ParseDecimal(value)
	if err != nil {
		c.fail(location, "%q is not a decimal number", value)
		return nil
	}
	return r
}

// optional is amount for a value that may be absent, which counts as zero.
func (c *calculation) optional(value, location string) (r *big.Rat, present bool) {
	if blank(value) {
		return new(big.Rat), false
	}
	return c.amount(value, location), true
}

func (c *calculation) need(location string) {
	if c.missing == "" {
		c.missing = location
	}
}

func (c *calculation) fail(location, format string, args ...any) {
	c.problems = append(c.problems, one(location, format, args...)...)
}

// compare records a mismatch between the stated value and the computed one.
// exact is for the branches where the Schematron does not round.
func (c *calculation) compare(stated string, value, computed *big.Rat, exact bool, location, what string) {
	if !exact {
		computed = num.Round2(computed)
	}
	if num.Cmp(value, computed) != 0 {
		c.fail(location, "%s is %s but should be %s", what, stated, num.Fmt2(computed))
	}
}

func arithmeticRule(id, title, reference, explanation string, compute func(*ubl.Doc, *calculation)) Rule {
	return Rule{
		ID:          id,
		Title:       title,
		Family:      "arithmetic",
		Profiles:    []Profile{EN16931, ZATCA},
		Severity:    SeverityError,
		Reference:   reference,
		Explanation: explanation,
		Check: func(d *ubl.Doc, p Profile) Outcome {
			c := calculation{profile: p}
			compute(d, &c)
			switch {
			case len(c.problems) > 0:
				o := Outcome{Status: Fail}
				for _, p := range c.problems {
					o.Findings = append(o.Findings, newFinding(id, p.message, p.location))
				}
				return o
			case c.missing != "":
				return Outcome{Status: Skipped, SkipReason: "required input missing: " + c.missing}
			}
			return Outcome{Status: Pass}
		},
	}
}

func add(a, b *big.Rat) *big.Rat { return new(big.Rat).Add(a, b) }
func sub(a, b *big.Rat) *big.Rat { return new(big.Rat).Sub(a, b) }

func ruleCO010() Rule {
	return arithmeticRule("EINV-CO-010", "Line net amounts add up to the line total",
		"EN16931 BR-CO-10 "+artefacts,
		"cac:LegalMonetaryTotal/cbc:LineExtensionAmount must equal the sum of every line's cbc:LineExtensionAmount, rounded to two decimals. Recalculate the total from the lines.",
		func(d *ubl.Doc, c *calculation) {
			const loc = monetaryTotal + "/cbc:LineExtensionAmount"
			total := c.amount(d.Totals.LineExtension, loc)
			if len(d.Lines) == 0 {
				c.need("/ubl:Invoice/cac:InvoiceLine")
				return
			}
			sum, complete := new(big.Rat), true
			for i, l := range d.Lines {
				n := c.amount(l.LineNet, lineLocation(i)+"/cbc:LineExtensionAmount")
				if n == nil {
					complete = false
					continue
				}
				sum.Add(sum, n)
			}
			if total != nil && complete && num.Cmp(total, num.Round2(sum)) != 0 {
				c.fail(loc, "line total (BT-106) is %s but the lines add up to %s", d.Totals.LineExtension, num.Fmt2(sum))
			}
		})
}

func ruleCO013() Rule {
	return arithmeticRule("EINV-CO-013", "Total without VAT matches lines, allowances and charges",
		"EN16931 BR-CO-13 "+artefacts,
		"cbc:TaxExclusiveAmount must equal LineExtensionAmount minus AllowanceTotalAmount plus ChargeTotalAmount. Recalculate it from those three.",
		func(d *ubl.Doc, c *calculation) {
			const loc = monetaryTotal + "/cbc:TaxExclusiveAmount"
			net := c.amount(d.Totals.TaxExclusive, loc)
			lines := c.amount(d.Totals.LineExtension, monetaryTotal+"/cbc:LineExtensionAmount")
			allowances, hasAllowances := c.optional(d.Totals.AllowanceTotal, monetaryTotal+"/cbc:AllowanceTotalAmount")
			charges, hasCharges := c.optional(d.Totals.ChargeTotal, monetaryTotal+"/cbc:ChargeTotalAmount")
			if net == nil || lines == nil || allowances == nil || charges == nil {
				return
			}
			c.compare(d.Totals.TaxExclusive, net, add(sub(lines, allowances), charges), !hasAllowances && !hasCharges,
				loc, "total without VAT (BT-109)")
		})
}

// invoiceVATTotal returns the VAT total in the document currency.
func (c *calculation) invoiceVATTotal(d *ubl.Doc) (*ubl.TaxTotal, *big.Rat) {
	t, ok := d.InvoiceTaxTotal()
	if !ok {
		c.need(taxTotal + "/cbc:TaxAmount in the document currency")
		return nil, nil
	}
	return t, c.amount(t.TaxAmount, taxTotal+"/cbc:TaxAmount")
}

// subtotalVAT is the VAT total as ZATCA's copy of BR-CO-15 takes it: the sum of
// every subtotal of every cac:TaxTotal. It is nil when that cannot be computed.
func (c *calculation) subtotalVAT(d *ubl.Doc) *big.Rat {
	if _, ok := d.InvoiceTaxTotal(); !ok {
		c.need(taxTotal + "/cbc:TaxAmount in the document currency")
		return nil
	}
	sum, n, complete := new(big.Rat), 0, true
	for _, t := range d.TaxTotals {
		for i, s := range t.Subtotals {
			n++
			if v := c.amount(s.TaxAmount, subtotalLocation(i)+"/cbc:TaxAmount"); v != nil {
				sum.Add(sum, v)
			} else {
				complete = false
			}
		}
	}
	if n == 0 {
		c.need(taxTotal + "/cac:TaxSubtotal")
	}
	if n == 0 || !complete {
		return nil
	}
	return sum
}

func subtotalLocation(i int) string { return fmt.Sprintf("%s/cac:TaxSubtotal[%d]", taxTotal, i+1) }

func ruleCO014() Rule {
	return arithmeticRule("EINV-CO-014", "VAT total matches the VAT breakdown",
		"EN16931 BR-CO-14 "+artefacts,
		"The invoice cbc:TaxAmount must equal the sum of the cbc:TaxAmount of every cac:TaxSubtotal. Recalculate it from the breakdown.",
		func(d *ubl.Doc, c *calculation) {
			t, total := c.invoiceVATTotal(d)
			if t == nil {
				return
			}
			if len(t.Subtotals) == 0 {
				c.need(taxTotal + "/cac:TaxSubtotal")
				return
			}
			sum, complete := new(big.Rat), true
			for i, s := range t.Subtotals {
				n := c.amount(s.TaxAmount, subtotalLocation(i)+"/cbc:TaxAmount")
				if n == nil {
					complete = false
					continue
				}
				sum.Add(sum, n)
			}
			if total != nil && complete {
				c.compare(t.TaxAmount, total, sum, false, taxTotal+"/cbc:TaxAmount", "VAT total (BT-110)")
			}
		})
}

func ruleCO015() Rule {
	return arithmeticRule("EINV-CO-015", "Total with VAT matches net plus VAT",
		"EN16931 BR-CO-15 "+artefacts,
		"cbc:TaxInclusiveAmount must equal TaxExclusiveAmount plus the VAT total, and there must be exactly one cac:TaxTotal amount in the document currency. Under the zatca profile the VAT total is the sum of the cac:TaxSubtotal amounts, and a second cac:TaxTotal without subtotals is allowed.",
		func(d *ubl.Doc, c *calculation) {
			const loc = monetaryTotal + "/cbc:TaxInclusiveAmount"
			gross := c.amount(d.Totals.TaxInclusive, loc)
			net := c.amount(d.Totals.TaxExclusive, monetaryTotal+"/cbc:TaxExclusiveAmount")
			if c.profile == ZATCA {
				if vat := c.subtotalVAT(d); gross != nil && net != nil && vat != nil {
					c.compare(d.Totals.TaxInclusive, gross, add(net, vat), false, loc, "total with VAT (BT-112)")
				}
				return
			}
			n := 0
			for _, t := range d.TaxTotals {
				if d.Currency != "" && t.CurrencyID == d.Currency && !blank(t.TaxAmount) {
					n++
				}
			}
			if n > 1 {
				c.fail(taxTotal, "%d cac:TaxTotal amounts are in the document currency; there must be one", n)
				return
			}
			_, vat := c.invoiceVATTotal(d)
			if gross != nil && net != nil && vat != nil {
				c.compare(d.Totals.TaxInclusive, gross, add(net, vat), false, loc, "total with VAT (BT-112)")
			}
		})
}

func ruleCO016() Rule {
	return arithmeticRule("EINV-CO-016", "Amount due matches total, prepayment and rounding",
		"EN16931 BR-CO-16 "+artefacts,
		"cbc:PayableAmount must equal TaxInclusiveAmount minus PrepaidAmount plus PayableRoundingAmount. Recalculate the amount due.",
		func(d *ubl.Doc, c *calculation) {
			const loc = monetaryTotal + "/cbc:PayableAmount"
			due := c.amount(d.Totals.Payable, loc)
			gross := c.amount(d.Totals.TaxInclusive, monetaryTotal+"/cbc:TaxInclusiveAmount")
			prepaid, hasPrepaid := c.optional(d.Totals.Prepaid, monetaryTotal+"/cbc:PrepaidAmount")
			rounding, hasRounding := c.optional(d.Totals.Rounding, monetaryTotal+"/cbc:PayableRoundingAmount")
			if due == nil || gross == nil || prepaid == nil || rounding == nil {
				return
			}
			// As in the Schematron, the rounding amount is taken off the amount
			// due, and a side is rounded only where something is subtracted.
			left, right := due, sub(gross, prepaid)
			if hasRounding {
				left = num.Round2(sub(due, rounding))
			}
			if hasPrepaid {
				right = num.Round2(right)
			}
			if num.Cmp(left, right) != 0 {
				c.fail(loc, "amount due (BT-115) is %s but should be %s", d.Totals.Payable, num.Fmt2(add(right, rounding)))
			}
		})
}

// roundsToZero reports whether XPath round(r) is 0, that is -0.5 <= r < 0.5.
func roundsToZero(r *big.Rat) bool {
	return r.Cmp(big.NewRat(-1, 2)) >= 0 && r.Cmp(big.NewRat(1, 2)) < 0
}

func ruleCO017() Rule {
	return arithmeticRule("EINV-CO-017", "VAT amount of each group matches its rate",
		"EN16931 BR-CO-17 "+artefacts,
		"In each cac:TaxSubtotal, cbc:TaxAmount must be TaxableAmount × Percent / 100 rounded to two decimals, with a difference below 1. A group with a zero rate or no rate must have no VAT.",
		func(d *ubl.Doc, c *calculation) {
			t, ok := d.InvoiceTaxTotal()
			if !ok || len(t.Subtotals) == 0 {
				c.need(taxTotal + "/cac:TaxSubtotal")
				return
			}
			for i, s := range t.Subtotals {
				loc := subtotalLocation(i)
				tax := c.amount(s.TaxAmount, loc+"/cbc:TaxAmount")
				// The rate counts only inside a VAT tax scheme.
				percent := s.Percent
				if !strings.EqualFold(strings.TrimSpace(s.TaxScheme), "VAT") {
					percent = ""
				}
				rate, hasRate := c.optional(percent, loc+"/cac:TaxCategory/cbc:Percent")
				switch {
				case tax == nil || rate == nil:
				case !hasRate:
					if !roundsToZero(tax) {
						c.fail(loc+"/cbc:TaxAmount", "VAT amount (BT-117) is %s but the group has no VAT rate", s.TaxAmount)
					}
				case roundsToZero(rate):
					if !roundsToZero(tax) {
						c.fail(loc+"/cbc:TaxAmount", "VAT amount (BT-117) is %s but the VAT rate is %s", s.TaxAmount, s.Percent)
					}
				default:
					taxable := c.amount(s.TaxableAmount, loc+"/cbc:TaxableAmount")
					if taxable == nil {
						continue
					}
					want := num.Round2(new(big.Rat).Mul(num.Abs(taxable), new(big.Rat).Quo(rate, big.NewRat(100, 1))))
					if !num.LessThanMargin(num.Abs(tax), want, big.NewRat(1, 1)) {
						c.fail(loc+"/cbc:TaxAmount", "VAT amount (BT-117) is %s but %s%% of %s is %s", s.TaxAmount, s.Percent, s.TaxableAmount, num.Fmt2(want))
					}
				}
			}
		})
}
