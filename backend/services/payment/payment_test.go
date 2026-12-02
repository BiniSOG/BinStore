package main

import "testing"

func TestLuhn(t *testing.T) {
	if !luhn("4242424242424242") {
		t.Error("valid test card rejected")
	}
	if luhn("4242424242424241") {
		t.Error("invalid card accepted")
	}
}

func TestCanonicalExcludesSign(t *testing.T) {
	got := canonical(map[string]string{"b": "2", "a": "1", "sign": "x", "sign_type": "y", "empty": ""})
	if got != "a=1&b=2" {
		t.Fatalf("canonical = %q", got)
	}
}
