package entity

import "testing"

func TestNewAddress_valid(t *testing.T) {
	a, err := NewAddress("0x0000000000000000000000000000000000000000")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if string(a) != "0x0000000000000000000000000000000000000000" {
		t.Fatalf("unexpected address: %s", a)
	}
}

func TestNewAddress_invalid(t *testing.T) {
	_, err := NewAddress("")
	if err == nil {
		t.Fatalf("expected error for empty address")
	}
	_, err = NewAddress("not-an-address")
	if err == nil {
		t.Fatalf("expected error for malformed address")
	}
}
