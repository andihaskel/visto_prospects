package main

import (
	"net/url"
	"testing"
)

func TestParseSite(t *testing.T) {
	base, _ := url.Parse("https://marca.example/")
	s := parseSite(`<meta property="og:image" content="//cdn.example/portada.jpg?w=1200">
<img src="/logo.png"><img src="/placeholder.gif" data-src="/a.jpg"><img src="//cdn.example/portada.jpg?w=200"><img src='http://cdn.example/b.jpg'><img src="/c.jpg"><img src="/d.jpg">
<a href="https://www.instagram.com/p/xyz">x</a><a href="https://instagram.com/marca.mx/">ig</a><a href="mailto:Hola@marca.example">m</a>`, base)
	want := []string{"https://cdn.example/portada.jpg?w=1200", "https://marca.example/a.jpg", "https://cdn.example/b.jpg"}
	if len(s.Photos) != 3 || s.Photos[0] != want[0] || s.Photos[1] != want[1] || s.Photos[2] != want[2] {
		t.Fatal(s.Photos)
	}
	if s.Instagram != "marca.mx" || s.Email != "hola@marca.example" {
		t.Fatal(s.Instagram, s.Email)
	}
}

func TestPublicOnly(t *testing.T) {
	for _, a := range []string{"127.0.0.1:443", "10.0.0.1:443", "169.254.169.254:443", "[::1]:443", "100.64.0.1:443"} {
		if publicOnly("tcp", a, nil) == nil {
			t.Fatal("se permitió " + a)
		}
	}
	if err := publicOnly("tcp", "93.184.216.34:443", nil); err != nil {
		t.Fatal(err)
	}
}
