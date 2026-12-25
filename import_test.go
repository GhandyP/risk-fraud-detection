package main

import (
	"strings"
	"testing"
)

func TestLoadTransactionsFixture(t *testing.T) {
	txs, err := LoadTransactions("testdata/transactions.json")
	if err != nil {
		t.Fatalf("load fixture: %v", err)
	}
	if len(txs) != 3 {
		t.Fatalf("expected 3 transactions, got %d", len(txs))
	}
	if txs[0].ID != "txn-0001" || txs[1].ID != "txn-0002" || txs[2].ID != "txn-0003" {
		t.Fatalf("transactions must be sorted by id: %v %v %v", txs[0].ID, txs[1].ID, txs[2].ID)
	}
}

func TestDecodeTransactionsAcceptsSingleObject(t *testing.T) {
	txs, err := DecodeTransactions(strings.NewReader(`{"id":"t-9","features":[{"name":"tx_count_1h","value":2}]}`))
	if err != nil {
		t.Fatalf("decode single object: %v", err)
	}
	if len(txs) != 1 || txs[0].ID != "t-9" {
		t.Fatalf("unexpected decode result: %+v", txs)
	}
}

func TestDecodeTransactionsAcceptsArrayAndRejectsBrokenInput(t *testing.T) {
	ok := `[{"id":"t-2","features":[{"name":"tx_count_1h","value":1}]},{"id":"t-1","features":[]}]`
	txs, err := DecodeTransactions(strings.NewReader(ok))
	if err != nil {
		t.Fatalf("decode array: %v", err)
	}
	if len(txs) != 2 || txs[0].ID != "t-1" {
		t.Fatalf("unexpected decode result: %+v", txs)
	}
	cases := map[string]string{
		"unknown field":  `{"transactions":[{"id":"t-1","features":[],"extra":true}]}`,
		"empty id":       `{"transactions":[{"id":" ","features":[]}]}`,
		"duplicate id":   `{"transactions":[{"id":"t-1","features":[]},{"id":"t-1","features":[]}]}`,
		"duplicate feat": `{"transactions":[{"id":"t-1","features":[{"name":"a","value":1},{"name":"a","value":2}]}]}`,
		"empty name":     `{"transactions":[{"id":"t-1","features":[{"name":"","value":1}]}]}`,
		"empty input":    "   ",
	}
	for name, raw := range cases {
		if _, err := DecodeTransactions(strings.NewReader(raw)); err == nil {
			t.Fatalf("%s: expected error", name)
		}
	}
}
