package main

import (
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	_ "github.com/lib/pq"
	"log"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"time"
)

//go:embed schema.sql
var schema string

//go:embed migrations.sql
var migrations string

//go:embed supabase-ca.crt
var supabaseCA string

var db *sql.DB

type Criterion struct {
	Name   string `json:"name"`
	Weight int    `json:"weight"`
}
type Config struct {
	Name     string      `json:"name"`
	Market   string      `json:"market"`
	ICP      string      `json:"icp"`
	Signals  string      `json:"signals"`
	Value    string      `json:"value"`
	Criteria []Criterion `json:"criteria"`
	// Optional. Zero values fall back to the defaults in social.go.
	Style        string `json:"style,omitempty"`
	References   string `json:"references,omitempty"`
	MinFollowers int    `json:"minFollowers,omitempty"`
	MinReviews   int    `json:"minReviews,omitempty"`
}

func env(k, v string) string {
	if s := os.Getenv(k); s != "" {
		return s
	}
	return v
}
func writeCA() (string, error) {
	f, err := os.CreateTemp("", "supabase-ca-*.crt")
	if err != nil {
		return "", err
	}
	defer f.Close()
	_, err = f.WriteString(supabaseCA)
	return f.Name(), err
}
func openAIKey() string { return env("OPENAI_API_KEY", os.Getenv("VISTO_PROSPECTS_OPEN_API_KEY")) }

func main() {
	var err error
	dsn := os.Getenv("DATABASE_URL")
	if u, parseErr := url.Parse(dsn); parseErr == nil && strings.HasSuffix(u.Hostname(), ".pooler.supabase.com") {
		q := u.Query()
		q.Set("sslmode", "verify-full")
		// lib/pq's sslinline also expects a client certificate and key,
		// so the root CA is passed as a file instead.
		ca, caErr := writeCA()
		if caErr != nil {
			log.Fatal(caErr)
		}
		q.Set("sslrootcert", ca)
		u.RawQuery = q.Encode()
		dsn = u.String()
	}
	db, err = sql.Open("postgres", dsn)
	if err != nil {
		log.Fatal(err)
	}
	db.SetMaxOpenConns(3)
	db.SetMaxIdleConns(1)
	// Production schema is provisioned in the dedicated Supabase namespace.
	if os.Getenv("VERCEL") == "" && len(os.Args) == 1 {
		if _, err = db.Exec(schema); err != nil {
			log.Fatal(err)
		}
	}
	// Not fatal: the app keeps working if the role cannot change the schema.
	if _, err = db.Exec(migrations); err != nil {
		log.Printf("migración pendiente: %v", err)
	}
	if len(os.Args) == 2 && os.Args[1] == "worker" {
		worker()
		return
	}
	if os.Getenv("VERCEL") == "" {
		go worker()
	}
	http.HandleFunc("GET /api/state", state)
	http.HandleFunc("GET /api/runs/{id}/events", events)
	http.HandleFunc("POST /api/campaigns", create)
	http.HandleFunc("POST /api/campaigns/{id}/runs", run)
	http.HandleFunc("POST /api/campaigns/{id}/companies", add)
	http.HandleFunc("POST /api/outreach/{id}", review)
	http.HandleFunc("POST /api/leads/{id}/decision", decide)
	http.HandleFunc("POST /api/leads/{id}/research", reinvestigate)
	http.HandleFunc("POST /api/leads/{id}/delete", deleteLead)
	http.HandleFunc("POST /api/campaigns/{id}/delete", deleteCampaign)
	addr := env("LISTEN_ADDR", "127.0.0.1:8090")
	if port := os.Getenv("PORT"); port != "" {
		addr = ":" + port
	}
	log.Fatal(http.ListenAndServe(addr, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		if r.Method == "POST" && r.Header.Get("X-Visto-Action") != "review-console" {
			fail(w, 403, "Solicitud inválida")
			return
		}
		http.DefaultServeMux.ServeHTTP(w, r)
	})))
}
func fail(w http.ResponseWriter, code int, msg string) {
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(map[string]string{"error": msg})
}
func serverError(w http.ResponseWriter, err error) {
	log.Print(err)
	fail(w, 500, "No se pudo completar la operación")
}
func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32000)).Decode(v); err != nil {
		fail(w, 400, "JSON inválido")
		return false
	}
	return true
}
func create(w http.ResponseWriter, r *http.Request) {
	var c Config
	if !decode(w, r, &c) {
		return
	}
	total := 0
	seen := map[string]bool{}
	for _, v := range c.Criteria {
		k := strings.ToLower(strings.TrimSpace(v.Name))
		if k == "" || seen[k] || k == "icp" || v.Weight < 1 || v.Weight > 100 {
			fail(w, 400, "Revisá los criterios y sus pesos")
			return
		}
		seen[k] = true
		total += v.Weight
	}
	for _, v := range []string{c.Name, c.Market, c.ICP, c.Signals, c.Value} {
		if strings.TrimSpace(v) == "" {
			fail(w, 400, "Completá todos los campos")
			return
		}
	}
	if c.MinFollowers < 0 || c.MinReviews < 0 {
		fail(w, 400, "Los mínimos no pueden ser negativos")
		return
	}
	if total != 100 {
		fail(w, 400, "Los pesos deben sumar 100")
		return
	}
	b, _ := json.Marshal(c)
	var id int
	err := db.QueryRow("INSERT INTO campaigns(business_id,config) SELECT id,$1 FROM businesses WHERE name='Visto' RETURNING id", string(b)).Scan(&id)
	if err != nil {
		serverError(w, err)
		return
	}
	json.NewEncoder(w).Encode(id)
}
func run(w http.ResponseWriter, r *http.Request) {
	if openAIKey() == "" {
		fail(w, 503, "Configurá OPENAI_API_KEY en el servidor para ejecutar la búsqueda web.")
		return
	}
	var id int
	budget, err := runBudgetCents()
	if err != nil {
		fail(w, 503, err.Error())
		return
	}
	price, err := reserveCents(env("OPENAI_MODEL", defaultModel))
	if err != nil {
		fail(w, 503, err.Error())
		return
	}
	if price > budget {
		fail(w, 503, "El tope configurado no alcanza para una consulta con el modelo seleccionado")
		return
	}
	err = db.QueryRow("INSERT INTO runs(campaign_id,budget_cents) SELECT id,$2 FROM campaigns WHERE id::text=$1 ON CONFLICT DO NOTHING RETURNING id", r.PathValue("id"), budget).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		fail(w, 409, "Campaña inexistente o con una ejecución activa")
		return
	}
	if err != nil {
		serverError(w, err)
		return
	}
	json.NewEncoder(w).Encode(id)
}
func review(w http.ResponseWriter, r *http.Request) {
	var p struct{ Status, Body, Followup string }
	if !decode(w, r, &p) {
		return
	}
	if !slices.Contains([]string{"pending", "approved", "rejected", "sent", "replied", "meeting"}, p.Status) || strings.TrimSpace(p.Body) == "" {
		fail(w, 400, "Revisá el mensaje y su estado")
		return
	}
	if p.Followup != "" {
		if _, err := time.Parse("2006-01-02", p.Followup); err != nil {
			fail(w, 400, "Fecha inválida")
			return
		}
	}
	res, err := db.Exec("UPDATE outreach SET body=$1,status=$2,followup=nullif($3,'')::date WHERE id::text=$4", p.Body, p.Status, p.Followup, r.PathValue("id"))
	if err != nil {
		serverError(w, err)
		return
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		fail(w, 404, "Mensaje desconocido")
		return
	}
	fmt.Fprint(w, "true")
}
func state(w http.ResponseWriter, r *http.Request) {
	queries := map[string]string{
		"campaigns": "SELECT id,config FROM campaigns ORDER BY id",
		"companies": `SELECT l.id,l.campaign_id,c.name,c.domain,CASE WHEN l.fit THEN l.score ELSE least(l.score,50) END score,l.fit,l.run_id,l.decision,l.reason,c.photos,c.instagram,c.email,
 EXISTS(SELECT 1 FROM tasks t JOIN runs r ON r.id=t.run_id WHERE t.company_id=l.company_id AND r.campaign_id=l.campaign_id AND r.status IN ('queued','running') AND NOT t.done) researching,coalesce((SELECT json_agg(e ORDER BY e.id) FROM evidence e WHERE e.lead_id=l.id),'[]') evidence FROM leads l JOIN companies c ON c.id=l.company_id ORDER BY score DESC,c.name`,
		"contacts": `SELECT t.*,c.name company,l.campaign_id FROM contacts t JOIN companies c ON c.id=t.company_id JOIN leads l ON l.company_id=c.id ORDER BY t.name`,
		"outreach": `SELECT o.*,l.campaign_id,c.name company,e.url,e.fact FROM outreach o JOIN leads l ON l.id=o.lead_id JOIN companies c ON c.id=l.company_id JOIN evidence e ON e.id=o.evidence_id ORDER BY o.id DESC`,
		"runs":     `SELECT r.id,r.campaign_id,r.status,r.error,r.created_at,r.budget_cents,r.reserved_cents,count(t.company_id) total,count(t.company_id) FILTER(WHERE t.done) done FROM runs r LEFT JOIN tasks t ON t.run_id=r.id GROUP BY r.id ORDER BY r.id DESC LIMIT 500`,
	}
	out := map[string]any{"ready": openAIKey() != ""}
	for k, q := range queries {
		var data json.RawMessage
		if err := db.QueryRow("SELECT coalesce(json_agg(x),'[]') FROM (" + q + ") x").Scan(&data); err != nil {
			serverError(w, err)
			return
		}
		out[k] = data
	}
	json.NewEncoder(w).Encode(out)
}
