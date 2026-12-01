package api

import "testing"

func TestAmountsEqualUsesExactDecimalComparison(t *testing.T) {
	tests := []struct {
		name string
		a    string
		b    string
		want bool
	}{
		{name: "equivalent formatting", a: "10", b: "10.00", want: true},
		{name: "exact decimal", a: "0.10", b: "0.1", want: true},
		{name: "underpayment", a: "9.9991", b: "10.00", want: false},
		{name: "invalid amount", a: "not-money", b: "not-money", want: false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := amountsEqual(test.a, test.b); got != test.want {
				t.Fatalf("amountsEqual(%q, %q) = %t, want %t", test.a, test.b, got, test.want)
			}
		})
	}
}
