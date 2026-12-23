package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"
)

type transportFunc func(*http.Request) (*http.Response, error)

func (f transportFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestCampaignFlow(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("requiere TEST_DATABASE_URL")
	}
	admin, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	ns := fmt.Sprintf("test_visto_%d", time.Now().UnixNano())
	if _, err = admin.Exec("CREATE SCHEMA " + ns); err != nil {
		t.Fatal(err)
	}
	defer admin.Exec("DROP SCHEMA " + ns + " CASCADE")
	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	q.Set("search_path", ns)
	u.RawQuery = q.Encode()
	db, err = sql.Open("postgres", u.String())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err = db.Exec(schema); err != nil {
		t.Fatal(err)
	}
	invoke := func(h http.HandlerFunc, id, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "/", strings.NewReader(body))
		r.SetPathValue("id", id)
		w := httptest.NewRecorder()
		h(w, r)
		return w
	}
	cfg := Config{"Prueba", "México", "Tiendas", "Afiliación", "Campañas por resultados", []Criterion{{"Afiliación", 100}}}
	raw, _ := json.Marshal(cfg)
	created := invoke(create, "", string(raw))
	if created.Code != 200 {
		t.Fatal(created.Body.String())
	}
	cid := strings.TrimSpace(created.Body.String())
	t.Setenv("OPENAI_API_KEY", "")
	if w := invoke(run, cid, "{}"); w.Code != 503 {
		t.Fatal(w.Code)
	}
	t.Setenv("OPENAI_API_KEY", "fixture")
	if w := invoke(run, cid, "{}"); w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	if w := invoke(run, cid, "{}"); w.Code != 409 {
		t.Fatal(w.Code)
	}
	const site = "https://www.fixture.example/tienda"
	calls := 0
	orig := http.DefaultTransport
	defer func() { http.DefaultTransport = orig }()
	http.DefaultTransport = transportFunc(func(req *http.Request) (*http.Response, error) {
		calls++
		if req.URL.String() != "https://api.openai.com/v1/responses" {
			t.Fatal(req.URL)
		}
		var payload any = object{"companies": []Candidate{{"Marca prueba", site}, {"Duplicado", site}, {"Sin fuente", "https://other.example"}}}
		if calls > 1 {
			payload = Research{[]Fact{{"ICP", "Perfil confirmado", site}, {"Afiliación", "Programa público", site}, {"Afiliación", "Otro hallazgo", site}, {"ICP", "Hecho sin fuente", "https://other.example"}}, []Contact{{"Persona Prueba", "Directora", "persona@fixture.example", site, "Persona Prueba Directora persona@fixture.example"}, {"Inválido", "CEO", "", site, "Sin cita"}}}
		}
		b, _ := json.Marshal(payload)
		answer, _ := json.Marshal(object{"status": "completed", "output": []object{{"type": "web_search_call", "status": "completed", "action": object{"sources": []object{{"url": site}}}}, {"content": []object{{"type": "output_text", "text": string(b)}}}}})
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(string(answer)))}, nil
	})
	for i := 0; i < 3; i++ {
		worked, err := tick()
		if err != nil || !worked {
			t.Fatalf("etapa %d: %v %v", i, worked, err)
		}
	}
	if calls != 2 {
		t.Fatal(calls)
	}
	var ok bool
	err = db.QueryRowContext(context.Background(), `SELECT (SELECT count(*) FROM companies)=1 AND (SELECT count(*) FROM contacts)=1 AND (SELECT count(*) FROM evidence)=4 AND (SELECT score FROM leads)=100 AND (SELECT status FROM outreach)='pending' AND (SELECT status FROM runs)='completed'`).Scan(&ok)
	if err != nil || !ok {
		t.Fatal("resultados incorrectos", err)
	}
	w := invoke(review, "1", `{"body":"Mensaje revisado","status":"approved","followup":"2027-01-15"}`)
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	w = invoke(state, "", "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), "Mensaje revisado") {
		t.Fatal(w.Body.String())
	}
}
