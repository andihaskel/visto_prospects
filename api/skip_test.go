package main

import "testing"

func TestCorruptedAccents(t *testing.T) {
	weights := map[string]int{"Colaboración con creadoras": 25}
	got := cleanOutput(`Colaboraci\u0000n con creadoras`)
	if got != `Colaboraci\ufffdn con creadoras` {
		t.Fatal(got)
	}
	if m := matchCriterion("Colaboraci\ufffdn con creadoras", weights); m != "Colaboración con creadoras" {
		t.Fatal(m)
	}
	if m := matchCriterion("Colaboraci\ufffdX con creadoras", weights); m == "Colaboración con creadoras" {
		t.Fatal(m)
	}
}
