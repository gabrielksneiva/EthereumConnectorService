package entity

import (
	"math/big"
	"testing"
)

func TestTransactionStateTransitions(t *testing.T) {
	t.Parallel()
	tx := NewTransaction("id1", "from", nil, big.NewInt(1), 0, nil, nil, nil)
	if tx.Status != TxStatusPending {
		t.Fatalf("expected pending")
	}

	if err := tx.MarkSigned("0xraw", "0xhash"); err != nil {
		t.Fatalf("mark signed failed: %v", err)
	}
	if tx.Status != TxStatusSigned {
		t.Fatalf("expected signed")
	}

	if err := tx.MarkSent(); err != nil {
		t.Fatalf("mark sent failed: %v", err)
	}
	if tx.Status != TxStatusSent {
		t.Fatalf("expected sent")
	}

	if err := tx.MarkConfirmed(); err != nil {
		t.Fatalf("mark confirmed failed: %v", err)
	}
	if tx.Status != TxStatusConfirmed {
		t.Fatalf("expected confirmed")
	}

	// invalid transition
	if err := tx.MarkSigned("x", "y"); err == nil {
		t.Fatalf("expected error on invalid transition")
	}

	// fail
	tx2 := NewTransaction("id2", "from", nil, big.NewInt(0), 0, nil, nil, nil)
	tx2.Fail("err")
	if tx2.Status != TxStatusFailed {
		t.Fatalf("expected failed")
	}
}

func TestMarkConfirmed_Invalid(t *testing.T) {
	t.Parallel()
	tx := NewTransaction("x", "from", nil, nil, 0, nil, nil, nil)
	if err := tx.MarkConfirmed(); err == nil {
		t.Fatalf("expected error when marking confirmed from non-sent state")
	}
}
