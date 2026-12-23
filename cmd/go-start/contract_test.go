package main

import (
	"encoding/json"
	"os"
	"testing"
)

func TestOfflineContract(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.WriteFile("go.mod", []byte("module example.org/shop\n\ngo 1.24\n"), 0644); err != nil {
		t.Fatal(err)
	}
	exercise(t, newMakeCmd(), true, "action", "orders/show", "--path", "/orders/{id}")
	exercise(t, newOpenAPICmd(), true)
	exercise(t, newOpenAPICmd(), true, "--check")
	b, err := os.ReadFile("docs/openapi.json")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Paths map[string]map[string]struct{ Parameters []struct{ Name string } }
	}
	if err = json.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	ps := doc.Paths["/orders/{id}"]["post"].Parameters
	if len(ps) != 1 || ps[0].Name != "id" {
		t.Fatal(doc)
	}
	if err = os.WriteFile("docs/openapi.json", []byte("stale"), 0644); err != nil {
		t.Fatal(err)
	}
	exercise(t, newOpenAPICmd(), false, "--check")
	if b, _ := os.ReadFile("docs/openapi.json"); string(b) != "stale" {
		t.Fatal("check overwrote contract")
	}
}
