package payment

import "testing"

func TestSignMatchesRainbowEpayMD5Convention(t *testing.T) {
	params := map[string]string{
		"pid":          "1001",
		"type":         "alipay",
		"out_trade_no": "NB20260101000000000001",
		"name":         "套餐",
		"money":        "12.90",
		"empty":        "",
		"sign":         "ignored",
		"sign_type":    "ignored",
	}
	if got, want := sign(params, "secret"), "b9ec10036990d73c564f05593dca532c"; got != want {
		t.Fatalf("sign() = %q, want %q", got, want)
	}
}
