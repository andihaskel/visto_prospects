package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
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
	for range 2 {
		if _, err = db.Exec(migrations); err != nil {
			t.Fatal(err)
		}
	}
	invoke := func(h http.HandlerFunc, id, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "/", strings.NewReader(body))
		r.SetPathValue("id", id)
		w := httptest.NewRecorder()
		h(w, r)
		return w
	}
	cfg := Config{"Prueba", "México", "Tiendas", "Afiliación", "Campañas por resultados", []Criterion{{"Afiliación", 100}}, "", "", 0, 0}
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
		var settings struct {
			MaxToolCalls    int `json:"max_tool_calls"`
			MaxOutputTokens int `json:"max_output_tokens"`
		}
		if err := json.NewDecoder(req.Body).Decode(&settings); err != nil || settings.MaxToolCalls != 1 || settings.MaxOutputTokens != maxOutputTokens {
			t.Fatal("faltan los límites por petición", err)
		}
		if req.URL.String() != "https://api.openai.com/v1/responses" {
			t.Fatal(req.URL)
		}
		var payload any = object{"companies": []Candidate{{"Marca prueba", site}, {"Duplicado", site}, {"Sin fuente", "https://other.example"}}}
		if calls > 1 {
			payload = Research{[]Fact{{"ICP", "Perfil confirmado", site, "yes"}, {"Afiliación", "Programa público", site, "yes"}, {"Afiliación", "Otro hallazgo", site, "yes"}, {"ICP", "Hecho sin fuente", "https://other.example", "yes"}, {"Afiliación", "No se encontraron programas", site, "yes"}}, []Contact{{"Persona Prueba", "Directora", "persona@fixture.example", site, "Persona Prueba Directora persona@fixture.example"}, {"Inválido", "CEO", "", site, "Sin cita"}}}
		}
		if calls == 3 {
			payload = Social{Signals: []Signal{{"press", 0, "Nota en un medio", "https://prensa.example/nota"}, {"followers", 90000, "Sin fuente", "https://other.example"}}}
		}
		if calls == 5 {
			payload = object{"url": "https://correct.example/"}
		}
		// The second brand has nothing verified, so a favorable judgement is not enough.
		if calls == 7 {
			payload = Social{ICP: Judgement{"si", "Parece encajar"}}
		}
		b, _ := json.Marshal(payload)
		answer, _ := json.Marshal(object{"status": "completed", "output": []object{{"type": "web_search_call", "status": "completed", "action": object{"sources": []object{{"url": site}, {"url": "https://prensa.example/nota"}, {"url": map[bool]string{true: "https://correct.example/", false: site}[calls >= 5]}}}}, {"content": []object{{"type": "output_text", "text": string(b)}}}}})
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(string(answer)))}, nil
	})
	for i := 0; i < 4; i++ {
		worked, err := tick()
		if err != nil || !worked {
			t.Fatalf("etapa %d: %v %v", i, worked, err)
		}
	}
	if calls != 7 {
		t.Fatal(calls)
	}
	var ok bool
	err = db.QueryRowContext(context.Background(), `SELECT (SELECT count(*) FROM companies)=3 AND (SELECT count(*) FROM leads)=2 AND (SELECT count(*) FROM contacts)=1 AND (SELECT count(*) FROM evidence)=6 AND (SELECT max(score) FROM leads)=100 AND (SELECT count(*) FROM leads WHERE fit)=1 AND (SELECT status FROM outreach)='pending' AND (SELECT status FROM runs)='completed'`).Scan(&ok)
	if err != nil || !ok {
		t.Fatal("resultados incorrectos", err)
	}
	if w := invoke(events, "1", ""); w.Code != 200 || !strings.Contains(w.Body.String(), "Marca aceptada") || !strings.Contains(w.Body.String(), "el sitio correcto es correct.example") {
		t.Fatal("falta el desglose", w.Body.String())
	}
	w := invoke(review, "1", `{"body":"Mensaje revisado","status":"approved","followup":"2027-01-15"}`)
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	w = invoke(state, "", "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), "Mensaje revisado") {
		t.Fatal(w.Body.String())
	}

	// One company that always fails is skipped and the run still completes.
	skip := invoke(run, cid, "{}")
	if skip.Code != 200 {
		t.Fatal(skip.Body.String())
	}
	skipID := strings.TrimSpace(skip.Body.String())
	if _, err = db.Exec("UPDATE runs SET discovered=true WHERE id=$1", skipID); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec("INSERT INTO companies(name,domain) VALUES('Rota','rota.example'); INSERT INTO tasks(run_id,company_id,source_url) SELECT " + skipID + ",id,'https://rota.example' FROM companies WHERE domain='rota.example'"); err != nil {
		t.Fatal(err)
	}
	good := http.DefaultTransport
	http.DefaultTransport = transportFunc(func(*http.Request) (*http.Response, error) {
		calls++
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("roto"))}, nil
	})
	for i := 0; i < 3; i++ {
		tick()
		if _, err = db.Exec("UPDATE runs SET available_at=now() WHERE id=$1", skipID); err != nil {
			t.Fatal(err)
		}
	}
	if _, err = tick(); err != nil {
		t.Fatal(err)
	}
	var status, note string
	if err = db.QueryRow("SELECT status,error FROM runs WHERE id=$1", skipID).Scan(&status, &note); err != nil || status != "completed" || !strings.Contains(note, "Rota") {
		t.Fatal("no se omitió la empresa", status, note, err)
	}
	http.DefaultTransport = good
	calls = 7

	// Companies added by hand show up at once and get researched.
	manual := invoke(add, cid, `{"companies":[{"name":"Manual","url":"https://manual.example"}]}`)
	if manual.Code != 200 {
		t.Fatal(manual.Body.String())
	}
	var listed bool
	if err = db.QueryRow("SELECT EXISTS(SELECT 1 FROM leads l JOIN companies c ON c.id=l.company_id WHERE c.domain='manual.example')").Scan(&listed); err != nil || !listed {
		t.Fatal("la empresa no aparece", err)
	}
	if _, err = db.Exec("UPDATE runs SET status='completed' WHERE id=$1", strings.TrimSpace(manual.Body.String())); err != nil {
		t.Fatal(err)
	}

	// Approving leaves a draft, discarding teaches discovery, and a brand can
	// be researched again with a corrected site.
	var first string
	if err = db.QueryRow("SELECT id FROM leads ORDER BY id LIMIT 1").Scan(&first); err != nil {
		t.Fatal(err)
	}
	if w := invoke(decide, first, `{"decision":"rejected","reason":"se ve barata"}`); w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	var campaignID int
	if err = db.QueryRow("SELECT campaign_id FROM leads WHERE id::text=$1", first).Scan(&campaignID); err != nil {
		t.Fatal(err)
	}
	if taste, err := feedback(db, campaignID); err != nil || !strings.Contains(taste, "se ve barata") {
		t.Fatal("falta el criterio de la persona", taste, err)
	}
	if w := invoke(decide, first, `{"decision":"approved"}`); w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	again := invoke(reinvestigate, first, `{"url":"corregido.example"}`)
	if again.Code != 200 {
		t.Fatal(again.Body.String())
	}
	if w := invoke(state, "", ""); !strings.Contains(w.Body.String(), `"researching":true`) || !strings.Contains(w.Body.String(), "corregido.example") {
		t.Fatal("no quedó en investigación", w.Body.String())
	}
	if _, err = db.Exec("UPDATE runs SET status='completed' WHERE id=$1", strings.TrimSpace(again.Body.String())); err != nil {
		t.Fatal(err)
	}

	// Deleting a company or a campaign removes what hangs from it.
	var lead string
	if err = db.QueryRow("SELECT id FROM leads ORDER BY score DESC LIMIT 1").Scan(&lead); err != nil {
		t.Fatal(err)
	}
	if w := invoke(deleteLead, lead, "{}"); w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	if err = db.QueryRow("SELECT NOT EXISTS(SELECT 1 FROM leads WHERE id::text=$1) AND (SELECT count(*) FROM removed)=1", lead).Scan(&listed); err != nil || !listed {
		t.Fatal("la empresa sigue", err)
	}
	other := strings.TrimSpace(invoke(create, "", string(raw)).Body.String())
	if w := invoke(run, other, "{}"); w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	if w := invoke(deleteCampaign, other, "{}"); w.Code != 409 {
		t.Fatal("se eliminó con una ejecución activa", w.Code)
	}
	if _, err = db.Exec("UPDATE runs SET status='completed' WHERE campaign_id::text=$1", other); err != nil {
		t.Fatal(err)
	}
	if w := invoke(deleteCampaign, other, "{}"); w.Code != 200 {
		t.Fatal(w.Body.String())
	}

	// A timeout may already have incurred charges. On retry the worker must
	// consult the persisted balance before contacting the provider again.
	t.Setenv("OPENAI_RUN_BUDGET_CENTS", "6") // one request
	next := invoke(run, cid, "{}")
	if next.Code != 200 {
		t.Fatal(next.Body.String())
	}
	runID := strings.TrimSpace(next.Body.String())
	http.DefaultTransport = transportFunc(func(*http.Request) (*http.Response, error) { calls++; return nil, context.DeadlineExceeded })
	if _, err = tick(); err == nil {
		t.Fatal("se esperaba el timeout")
	}
	if _, err = db.Exec("UPDATE runs SET available_at=now() WHERE id=$1", runID); err != nil {
		t.Fatal(err)
	}
	if _, err = tick(); !errors.Is(err, errBudget) {
		t.Fatalf("se esperaba el corte de presupuesto: %v", err)
	}
	var stopped bool
	err = db.QueryRow("SELECT status='budget_exhausted' AND reserved_cents=6 AND budget_cents=6 FROM runs WHERE id=$1", runID).Scan(&stopped)
	if err != nil || !stopped || calls != 8 {
		t.Fatal("se envió una solicitud sin presupuesto", err, calls)
	}
}
