package entity

import (
	"math/big"
	"testing"
	"time"
)

func TestEventAndStatusTypes(t *testing.T) {
	t.Parallel()
	e := TxCreatedEvent{}
	if e.Type() != "TxCreated" {
		t.Fatalf("unexpected event type")
	}
	var s TxStatus = TxStatusPending
	if s.String() != "pending" {
		t.Fatalf("unexpected status string")
	}
}

func TestEventsAndStatusString(t *testing.T) {
	now := time.Now().UTC()
	be := BaseEvent{When: now}
	if be.Timestamp() != now {
		t.Fatalf("timestamp mismatch")
	}

	var e Event = TxCreatedEvent{BaseEvent: be, TxID: "x"}
	if e.Type() != "TxCreated" {
		t.Fatalf("unexpected type")
	}

	if TxStatusPending.String() != "pending" {
		t.Fatalf("status string pending")
	}
	if TxStatusConfirmed.String() != "confirmed" {
		t.Fatalf("status string confirmed")
	}
	if TxStatus(999).String() != "unknown" {
		t.Fatalf("unknown status string")
	}
}

func TestAllEventTypesHaveType(t *testing.T) {
	t.Parallel()
	var e Event
	e = TxCreatedEvent{}
	if e.Type() != "TxCreated" {
		t.Fatalf("unexpected type for TxCreated")
	}
	e = TxSignedEvent{}
	if e.Type() != "TxSigned" {
		t.Fatalf("unexpected type for TxSigned")
	}
	e = TxSentEvent{}
	if e.Type() != "TxSent" {
		t.Fatalf("unexpected type for TxSent")
	}
	e = TxConfirmedEvent{}
	if e.Type() != "TxConfirmed" {
		t.Fatalf("unexpected type for TxConfirmed")
	}
	e = TxFailedEvent{}
	if e.Type() != "TxFailed" {
		t.Fatalf("unexpected type for TxFailed")
	}
}

func TestTransactionStateTransitions_Extras(t *testing.T) {
	t.Parallel()
	// NewTransaction with nil value should default to zero
	tx := NewTransaction("id1", "from", nil, nil, 21000, nil, nil, nil)
	if tx.Value == nil || tx.Value.Cmp(big.NewInt(0)) != 0 {
		t.Fatalf("expected default zero value")
	}

	// invalid MarkSigned when not pending
	tx.Status = TxStatusSent
	if err := tx.MarkSigned("0xraw", "0xhash"); err == nil {
		t.Fatalf("expected error when marking signed from non-pending")
	}

	// valid path: reset to pending
	tx.Status = TxStatusPending
	if err := tx.MarkSigned("0xraw", "0xhash"); err != nil {
		t.Fatalf("unexpected error MarkSigned: %v", err)
	}
	if tx.Status != TxStatusSigned {
		t.Fatalf("expected signed status")
	}

	// MarkSent invalid when not signed
	tx2 := NewTransaction("id2", "from", nil, nil, 21000, nil, nil, nil)
	if err := tx2.MarkSent(); err == nil {
		t.Fatalf("expected error when marking sent from non-signed")
	}

	// full flow: signed -> sent -> confirmed
	tx3 := NewTransaction("id3", "from", nil, nil, 21000, nil, nil, nil)
	if err := tx3.MarkSigned("0xraw", "0xhash"); err != nil {
		t.Fatalf("MarkSigned failed: %v", err)
	}
	if err := tx3.MarkSent(); err != nil {
		t.Fatalf("MarkSent failed: %v", err)
	}
	if err := tx3.MarkConfirmed(); err != nil {
		t.Fatalf("MarkConfirmed failed: %v", err)
	}
	if tx3.Status != TxStatusConfirmed || tx3.ConfirmedAt == nil {
		t.Fatalf("expected confirmed status and timestamp")
	}

	// Fail sets status and error message
	tx3.Fail("oops")
	if tx3.Status != TxStatusFailed || tx3.ErrorMessage == nil {
		t.Fatalf("expected failed status and message")
	}
}

func TestAllStatusStrings(t *testing.T) {
	t.Parallel()
	cases := map[TxStatus]string{
		TxStatusPending:   "pending",
		TxStatusSigned:    "signed",
		TxStatusSent:      "sent",
		TxStatusConfirmed: "confirmed",
		TxStatusFailed:    "failed",
		TxStatusCancelled: "cancelled",
		TxStatusUnknown:   "unknown",
	}
	for s, want := range cases {
		if s.String() != want {
			t.Fatalf("status %v expected %s got %s", s, want, s.String())
		}
	}
}
