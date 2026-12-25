package main

import "testing"

func TestDeducedICP(t *testing.T) {
	verified := []Fact{{Criterion: "Ecommerce propio", Fact: "Precios en MXN", URL: "https://marca.example", Status: "yes"}}
	f, ok := deducedICP(Judgement{"si", "Vende moda en México"}, verified)
	if !ok || f.Criterion != "ICP" || f.URL != "https://marca.example" {
		t.Fatal(f, ok)
	}
	if _, ok := deducedICP(Judgement{"sin_datos", "No está claro"}, verified); ok {
		t.Fatal("se aceptó sin un sí")
	}
	if _, ok := deducedICP(Judgement{"si", "Parece"}, nil); ok {
		t.Fatal("se aceptó sin hallazgos")
	}
}
