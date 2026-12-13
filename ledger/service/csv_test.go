package service

import (
	"context"
	"testing"
	"time"
)

func TestCSV(t *testing.T) {
	ctx := context.Background()
	original := Transaction{Amount: 12.34, Category: "food", Description: "bread, milk", Date: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}
	data, err := EncodeCSV(ctx, []Transaction{original})
	if err != nil {
		t.Fatal(err)
	}
	items, err := ParseCSV(ctx, append(data, []byte("bad,food,,2026-01-01\n1,bus,,wrong\n")...))
	if err != nil || len(items) != 3 || items[0].Transaction != original || items[1].ParseError == nil || items[2].ParseError == nil {
		t.Fatalf("%v %v", items, err)
	}
	if _, err := ParseCSV(ctx, []byte("wrong")); err == nil {
		t.Fatal("expected invalid header")
	}
}
