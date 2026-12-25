package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
)

// add saves companies chosen by a person and queues their research. They show
// up in the campaign at once, even if the research finds nothing.
func add(w http.ResponseWriter, r *http.Request) {
	var p struct{ Companies []Candidate }
	if !decode(w, r, &p) {
		return
	}
	if len(p.Companies) < 1 || len(p.Companies) > 5 {
		fail(w, 400, "Agregá entre 1 y 5 empresas")
		return
	}
	for _, c := range p.Companies {
		if host := domain(c.URL); strings.TrimSpace(c.Name) == "" || host == "" || socialNetwork(host) {
			fail(w, 400, "Cada línea necesita nombre y sitio web: Nombre | https://sitio.com")
			return
		}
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
	var campaign, run int
	err = tx.QueryRow("INSERT INTO runs(campaign_id,budget_cents,discovered) SELECT id,$2,true FROM campaigns WHERE id::text=$1 ON CONFLICT DO NOTHING RETURNING campaign_id,id", r.PathValue("id"), budget).Scan(&campaign, &run)
	if errors.Is(err, sql.ErrNoRows) {
		fail(w, 409, "Campaña inexistente o con una ejecución activa")
		return
	}
	if err != nil {
		serverError(w, err)
		return
	}
	for _, c := range p.Companies {
		var company, lead int
		err = tx.QueryRow("INSERT INTO companies(name,domain) VALUES($1,$2) ON CONFLICT(domain) DO UPDATE SET domain=excluded.domain RETURNING id", strings.TrimSpace(c.Name), domain(c.URL)).Scan(&company)
		if err == nil {
			_, err = tx.Exec("DELETE FROM removed WHERE campaign_id=$1 AND domain=$2", campaign, domain(c.URL))
		}
		if err == nil {
			_, err = tx.Exec("INSERT INTO tasks(run_id,company_id,source_url) VALUES($1,$2,$3) ON CONFLICT DO NOTHING", run, company, c.URL)
		}
		if err == nil {
			err = tx.QueryRow("INSERT INTO leads(campaign_id,company_id,score,fit) VALUES($1,$2,0,false) ON CONFLICT(campaign_id,company_id) DO UPDATE SET score=leads.score RETURNING id", campaign, company).Scan(&lead)
		}
		if err == nil {
			_, err = tx.Exec("INSERT INTO evidence(lead_id,criterion,fact,url) VALUES($1,'Descubrimiento','Agregada a mano',$2) ON CONFLICT DO NOTHING", lead, c.URL)
		}
		if err != nil {
			serverError(w, err)
			return
		}
	}
	if err = tx.Commit(); err != nil {
		serverError(w, err)
		return
	}
	json.NewEncoder(w).Encode(run)
}
