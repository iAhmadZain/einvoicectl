// Package num holds exact decimal handling for invoice amounts.
package num

import (
	"errors"
	"math/big"
	"regexp"
	"strings"
)

const maxLen = 32

var lexical = regexp.MustCompile(`^[+-]?(\d+(\.\d*)?|\.\d+)$`)

var errNotDecimal = errors.New("not a decimal number")

// ParseDecimal parses a plain decimal of at most 32 characters, ignoring
// surrounding XML whitespace. The XSD decimal forms are accepted ("+5", ".5",
// "5."); exponents, fractions and separators are rejected.
func ParseDecimal(s string) (*big.Rat, error) {
	s = strings.Trim(s, " \t\r\n")
	if len(s) > maxLen || !lexical.MatchString(s) {
		return nil, errNotDecimal
	}
	r, ok := new(big.Rat).SetString(s)
	if !ok {
		return nil, errNotDecimal
	}
	return r, nil
}

// Round2 rounds to two decimal places as XPath round does: floor(r*100+1/2)/100,
// so a half goes toward positive infinity.
func Round2(r *big.Rat) *big.Rat {
	hundred := big.NewInt(100)
	x := new(big.Rat).Mul(r, new(big.Rat).SetInt(hundred))
	x.Add(x, big.NewRat(1, 2))
	// Int.Div is Euclidean, which is floor for a positive denominator.
	return new(big.Rat).SetFrac(new(big.Int).Div(x.Num(), x.Denom()), hundred)
}

// Abs returns |r|.
func Abs(r *big.Rat) *big.Rat { return new(big.Rat).Abs(r) }

// Cmp compares a and b.
func Cmp(a, b *big.Rat) int { return a.Cmp(b) }

// EqualAfterRound2 reports whether a and b are equal once both are rounded.
func EqualAfterRound2(a, b *big.Rat) bool { return Round2(a).Cmp(Round2(b)) == 0 }

// LessThanMargin reports whether |a-b| < margin.
func LessThanMargin(a, b, margin *big.Rat) bool {
	return Abs(new(big.Rat).Sub(a, b)).Cmp(margin) < 0
}

// Fmt2 formats r for messages. It is never used for comparison.
func Fmt2(r *big.Rat) string { return Round2(r).FloatString(2) }
