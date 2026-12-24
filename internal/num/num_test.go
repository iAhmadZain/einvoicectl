package num

import (
	"math/big"
	"strings"
	"testing"
)

func dec(t *testing.T, s string) *big.Rat {
	t.Helper()
	r, err := ParseDecimal(s)
	if err != nil {
		t.Fatalf("ParseDecimal(%q): %v", s, err)
	}
	return r
}

func TestParseDecimalRejects(t *testing.T) {
	for _, s := range []string{
		"", " ", "1,00", "1,000.00", "1e9", "1E9", "1/3", "NaN", "Inf", ".", "+", "-", "+-1", "--1", "- 1",
		"1 0", "0x10", "1_000", "١٢", "\u00a01", strings.Repeat("9", 33),
	} {
		if r, err := ParseDecimal(s); err == nil {
			t.Errorf("ParseDecimal(%q) = %v, want an error", s, r)
		}
	}
}

func TestParseDecimalAccepts(t *testing.T) {
	cases := map[string]string{
		"0": "0/1", "-1.50": "-3/2", " \t\r\n2.5 \n": "5/2", "007": "7/1",
		"9007199254740993":      "9007199254740993/1", // not representable as float64
		strings.Repeat("9", 32): strings.Repeat("9", 32) + "/1",
	}
	for in, want := range cases {
		if got := dec(t, in).String(); got != want {
			t.Errorf("ParseDecimal(%q) = %s, want %s", in, got, want)
		}
	}
}

func TestDecimalArithmeticIsExact(t *testing.T) {
	sum := new(big.Rat).Add(dec(t, "0.1"), dec(t, "0.2"))
	if Cmp(sum, dec(t, "0.3")) != 0 {
		t.Fatalf("0.1+0.2 = %v", sum)
	}
}

// XPath round sends a half toward positive infinity, negatives included.
func TestRound2MatchesXPathRound(t *testing.T) {
	cases := map[string]string{
		"0.005": "0.01", "-0.005": "0.00", "-0.015": "-0.01", "-0.0051": "-0.01",
		"1.005": "1.01", "-1.005": "-1.00", "2.344999": "2.34", "-2.346": "-2.35",
		"1149.994": "1149.99", "1149.995": "1150.00", "0": "0.00",
	}
	for in, want := range cases {
		r := dec(t, in)
		before := r.String()
		if got := Round2(r); Cmp(got, dec(t, want)) != 0 {
			t.Errorf("Round2(%s) = %s, want %s", in, got.FloatString(3), want)
		}
		if r.String() != before {
			t.Errorf("Round2 modified its argument %s", in)
		}
	}
	// FloatString rounds halves away from zero, which is not what XPath does.
	if got := dec(t, "-0.005").FloatString(2); got != "-0.01" {
		t.Errorf("FloatString = %s", got)
	}
}

func TestEqualAfterRound2(t *testing.T) {
	cases := []struct {
		a, b string
		want bool
	}{
		{"1149.995", "1150.00", true},
		{"1150.0049", "1150", true},
		{"1149.994", "1150.00", false},
		{"1150.005", "1150.00", false},
		{"-0.005", "0", true},
	}
	for _, c := range cases {
		if got := EqualAfterRound2(dec(t, c.a), dec(t, c.b)); got != c.want {
			t.Errorf("EqualAfterRound2(%s, %s) = %v", c.a, c.b, got)
		}
	}
}

func TestLessThanMarginIsStrict(t *testing.T) {
	one := dec(t, "1")
	cases := []struct {
		a, b string
		want bool
	}{
		{"10.99", "10", true}, {"10", "10.99", true}, {"11", "10", false}, {"10", "11", false}, {"-10", "-10.999", true},
	}
	for _, c := range cases {
		if got := LessThanMargin(dec(t, c.a), dec(t, c.b), one); got != c.want {
			t.Errorf("LessThanMargin(%s, %s, 1) = %v", c.a, c.b, got)
		}
	}
}

func TestAbsAndFmt2(t *testing.T) {
	r := dec(t, "-1150")
	if got := Fmt2(Abs(r)); got != "1150.00" || Fmt2(r) != "-1150.00" {
		t.Fatalf("got %s, %s", got, Fmt2(r))
	}
	if got := Fmt2(dec(t, "-0.005")); got != "0.00" {
		t.Fatalf("Fmt2 must round like Round2, got %s", got)
	}
}

func TestParseDecimalXSDLexicalForms(t *testing.T) {
	for in, want := range map[string]string{
		"+5": "5.00", ".5": "0.50", "-.5": "-0.50", "+.25": "0.25", "5.": "5.00", "-5.": "-5.00", " +1.50\n": "1.50", "007": "7.00",
	} {
		r, err := ParseDecimal(in)
		if err != nil || r.FloatString(2) != want {
			t.Errorf("ParseDecimal(%q) = %v, %v; want %s", in, r, err, want)
		}
	}
	for _, in := range []string{"", ".", "+", "-", "+-1", "1,5", "1e3", "1E3", "1/3", "0x1", "1_000", "1.2.3", "Inf", "NaN", "١", "+ 1"} {
		if r, err := ParseDecimal(in); err == nil {
			t.Errorf("ParseDecimal(%q) = %v, want an error", in, r)
		}
	}
}
