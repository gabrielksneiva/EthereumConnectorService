package eventbus

import (
	"context"
	"testing"
	"time"

	"EthereumConnectorService/internal/domain/entity"

	"go.uber.org/zap"
)

func TestBusPublisher_Publish(t *testing.T) {
	b := NewEventBus(zap.NewNop())
	pub := NewBusPublisher(b, zap.NewNop())

	ch, unsub, err := b.SubscribeBuffered("TxCreated", 1)
	if err != nil {
		t.Fatalf("subscribe failed: %v", err)
	}
	defer unsub()

	evt := entity.TxCreatedEvent{BaseEvent: entity.BaseEvent{When: time.Now()}, TxID: "id1"}
	if err := pub.Publish(context.Background(), evt, zap.NewNop()); err != nil {
		t.Fatalf("publish failed: %v", err)
	}

	select {
	case e := <-ch:
		if e.Type() != "TxCreated" {
			t.Fatalf("unexpected event")
		}
	default:
	}
}
