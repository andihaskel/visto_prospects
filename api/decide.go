package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
)

func ignoreNoRows(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	return err
}

// decide records whether a person wants a brand, and why not. Approving leaves
// a message draft ready to edit.
func decide(w http.ResponseWriter, r *http.Request) {
	var p struct{ Decision, Reason string }
	if !decode(w, r, &p) {
		return
	}
	if (p.Decision != "" && p.Decision != "approved" && p.Decision != "rejected") || len(p.Reason) > 200 {
		fail(w, 400, "Decisión inválida")
		return
	}
	tx, err := db.BeginTx(r.Context(), nil)
	if err != nil {
		serverError(w, err)
		return
	}
	defer tx.Rollback()
	var lead int
	var name string
	var raw []byte
	err = tx.QueryRow(`UPDATE leads l SET decision=$2,reason=$3 FROM companies c, campaigns k
 WHERE l.id::text=$1 AND c.id=l.company_id AND k.id=l.campaign_id RETURNING l.id,c.name,k.config`, r.PathValue("id"), p.Decision, p.Reason).Scan(&lead, &name, &raw)
	if errors.Is(err, sql.ErrNoRows) {
		fail(w, 404, "Marca desconocida")
		return
	}
	var c Config
	if err == nil {
		err = json.Unmarshal(raw, &c)
	}
	if err == nil && p.Decision != "approved" {
		_, err = tx.Exec("DELETE FROM outreach WHERE lead_id=$1 AND status='pending'", lead)
	}
	if err == nil && p.Decision == "approved" {
		body := fmt.Sprintf("Hola, equipo de %s. Desde Visto nos gustaría conversar sobre esta propuesta: %s. ¿Podemos coordinar una reunión breve?", name, strings.TrimSuffix(c.Value, "."))
		_, err = tx.Exec(`INSERT INTO outreach(lead_id,evidence_id,body) SELECT $1,id,$2 FROM evidence WHERE lead_id=$1
 ORDER BY (criterion='Descubrimiento'), (status<>'yes'), id LIMIT 1 ON CONFLICT(lead_id) DO NOTHING`, lead, body)
	}
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		serverError(w, err)
		return
	}
	fmt.Fprint(w, "true")
}

// reinvestigate queues one brand again. A corrected name or site replaces the
// old one first, along with what was found on the wrong site.
func reinvestigate(w http.ResponseWriter, r *http.Request) {
	var p struct{ Name, URL string }
	if !decode(w, r, &p) {
		return
	}
	if openAIKey() == "" {
		fail(w, 503, "Configurá OPENAI_API_KEY en el servidor para investigar.")
		return
	}
	budget, err := runBudgetCents()
	if err != nil {
		fail(w, 503, err.Error())
		return
	}
	tx, err := db.BeginTx(r.Context(), nil)
	if err != nil {
		serverError(w, err)
		return
	}
	defer tx.Rollback()
	var lead, campaign, company, run int
	var name, host string
	err = tx.QueryRow("SELECT l.id,l.campaign_id,c.id,c.name,c.domain FROM leads l JOIN companies c ON c.id=l.company_id WHERE l.id::text=$1 FOR UPDATE OF l", r.PathValue("id")).Scan(&lead, &campaign, &company, &name, &host)
	if errors.Is(err, sql.ErrNoRows) {
		fail(w, 404, "Marca desconocida")
		return
	}
	if err != nil {
		serverError(w, err)
		return
	}
	source := "https://" + host
	if p.URL != "" {
		source = p.URL
		if !strings.Contains(source, "://") {
			source = "https://" + source
		}
	}
	next := domain(source)
	if next == "" || socialNetwork(next) {
		fail(w, 400, "Escribí el sitio propio de la marca, no una red social ni una plataforma")
		return
	}
	err = tx.QueryRow("INSERT INTO runs(campaign_id,budget_cents,discovered) VALUES($1,$2,true) ON CONFLICT DO NOTHING RETURNING id", campaign, budget).Scan(&run)
	if errors.Is(err, sql.ErrNoRows) {
		fail(w, 409, "Hay una búsqueda en curso en esta campaña")
		return
	}
	if err == nil && strings.TrimSpace(p.Name) != "" {
		name = strings.TrimSpace(p.Name)
	}
	if err == nil && next != host {
		var moved int
		err = tx.QueryRow("INSERT INTO companies(name,domain) VALUES($1,$2) ON CONFLICT(domain) DO UPDATE SET domain=excluded.domain RETURNING id", name, next).Scan(&moved)
		var taken bool
		if err == nil {
			err = tx.QueryRow("SELECT EXISTS(SELECT 1 FROM leads WHERE campaign_id=$1 AND company_id=$2)", campaign, moved).Scan(&taken)
		}
		if err == nil && taken {
			fail(w, 409, "Esa dirección ya es de otra marca de la campaña")
			return
		}
		for _, q := range []string{"DELETE FROM outreach WHERE lead_id=$1 AND status='pending'", "DELETE FROM evidence WHERE lead_id=$1 AND id NOT IN (SELECT evidence_id FROM outreach)"} {
			if err == nil {
				_, err = tx.Exec(q, lead)
			}
		}
		if err == nil {
			_, err = tx.Exec("UPDATE leads SET company_id=$2,score=0,fit=false WHERE id=$1", lead, moved)
		}
		if err == nil {
			_, err = tx.Exec("INSERT INTO evidence(lead_id,criterion,fact,url) VALUES($1,'Descubrimiento','Sitio corregido a mano',$2) ON CONFLICT DO NOTHING", lead, source)
		}
		company = moved
	}
	if err == nil {
		_, err = tx.Exec("UPDATE companies SET name=$2,site_at=NULL WHERE id=$1", company, name)
	}
	if err == nil {
		_, err = tx.Exec("INSERT INTO tasks(run_id,company_id,source_url) VALUES($1,$2,$3)", run, company, source)
	}
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		serverError(w, err)
		return
	}
	json.NewEncoder(w).Encode(run)
}

type dbQuerier interface {
	QueryRow(query string, args ...any) *sql.Row
}

// connQuerier reads through the worker's locked connection.
type connQuerier struct{ conn *sql.Conn }

func (c connQuerier) QueryRow(query string, args ...any) *sql.Row {
	return c.conn.QueryRowContext(context.Background(), query, args...)
}

// feedback tells discovery what the person liked and discarded in a campaign.
func feedback(q dbQuerier, campaign int) (string, error) {
	var liked, discarded string
	err := q.QueryRow(`SELECT coalesce(string_agg(c.name||' ('||c.domain||')', ', ') FILTER(WHERE l.decision='approved'),''),
 coalesce(string_agg(c.name||CASE WHEN l.reason='' THEN '' ELSE ': '||l.reason END, ', ') FILTER(WHERE l.decision='rejected'),'')
 FROM leads l JOIN companies c ON c.id=l.company_id WHERE l.campaign_id=$1`, campaign).Scan(&liked, &discarded)
	if err != nil {
		return "", err
	}
	text := ""
	if liked != "" {
		text += " Marcas que la persona aprobó, buscá parecidas: " + liked + "."
	}
	if discarded != "" {
		text += " Marcas que descartó y por qué, evitá parecidas: " + discarded + "."
	}
	return text, nil
}
