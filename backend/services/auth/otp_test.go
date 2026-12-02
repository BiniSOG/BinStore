package main

import "testing"

func TestNormalizePhone(t *testing.T) {
	cases := map[string]string{
		"0911223344":        "+251911223344",
		"0711223344":        "+251711223344",
		"251911223344":      "+251911223344",
		"+251 911 22 33 44": "+251911223344",
		"911223344":         "+251911223344",
	}
	for in, want := range cases {
		got, ok := NormalizePhone(in)
		if !ok || got != want {
			t.Errorf("NormalizePhone(%q) = %q,%v want %q", in, got, ok, want)
		}
	}
	if _, ok := NormalizePhone("12345"); ok {
		t.Error("expected short number to be invalid")
	}
}

func TestValidPIN(t *testing.T) {
	for pin, want := range map[string]bool{"1234": true, "123456": true, "12a4": false, "123": false, "12345": false} {
		if validPIN(pin) != want {
			t.Errorf("validPIN(%q) != %v", pin, want)
		}
	}
}
