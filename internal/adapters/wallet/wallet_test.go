package wallet

import (
	"testing"
)

func TestNew_InvalidKey(t *testing.T) {
	t.Parallel()
	if _, err := New("zz-not-hex"); err == nil {
		t.Fatalf("expected error for invalid private key hex")
	}
}
