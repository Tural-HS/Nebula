package store

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/google/uuid"
)

func TestPaymentOfEvent(t *testing.T) {
	for name, c := range map[string]struct {
		payload map[string]any
		want    int64
	}{
		"tick":          {map[string]any{PaymentTickKey: true}, 42},
		"for a payment": {map[string]any{PaymentEventKey: float64(7)}, 7},
		"json number":   {map[string]any{PaymentEventKey: json.Number("9")}, 9},
		"none":          {map[string]any{}, 0},
		"tick false":    {map[string]any{PaymentTickKey: false}, 0},
		"wrong type":    {map[string]any{PaymentEventKey: "7"}, 0},
	} {
		if got := PaymentOfEvent(Event{ID: 42, Payload: c.payload}); got != c.want {
			t.Errorf("%s: %d, want %d", name, got, c.want)
		}
	}
	if !IsPaymentRevert(Event{Payload: map[string]any{PaymentRevertKey: float64(3)}}) || IsPaymentRevert(Event{Payload: map[string]any{}}) {
		t.Error("IsPaymentRevert")
	}
}

func TestPaymentContext(t *testing.T) {
	ctx := context.Background()
	if paymentFrom(ctx) != 0 || revertFrom(ctx) != 0 {
		t.Fatal("empty context")
	}
	ctx = WithPayment(ctx, 5)
	if paymentFrom(ctx) != 5 || paymentFrom(WithPayment(ctx, 0)) != 0 {
		t.Fatal("WithPayment")
	}
}

func TestRolledDues(t *testing.T) {
	paid := "2026-11-01"
	item, other := uuid.New(), uuid.New()
	effects := []paymentEffect{
		{kind: effectItemUpdate, itemID: item, data: map[string]any{"changes": map[string]any{"fields.paid": map[string]any{"from": nil, "to": true}}}},
		{kind: effectItemUpdate, itemID: item, data: map[string]any{"changes": map[string]any{"due_date": map[string]any{"from": paid, "to": "2026-12-01"}}}},
		{kind: effectItemUpdate, itemID: other, data: map[string]any{"changes": map[string]any{"due_date": map[string]any{"from": nil, "to": "2027-01-01"}}}},
		{kind: effectLinkedDeleted, itemID: item, data: map[string]any{}},
		{kind: effectItemUpdate, itemID: item, data: map[string]any{"changes": map[string]any{"due_date": map[string]any{"from": "2026-12-01", "to": paid}}}},
	}
	got := rolledDues(effects, item, &paid)
	if len(got) != 1 || got[0] != "2026-12-01" {
		t.Fatalf("rolled: %v", got)
	}
	if got := rolledDues(effects, item, nil); len(got) != 2 {
		t.Fatalf("without a paid due date: %v", got)
	}
}
