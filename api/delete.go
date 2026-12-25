package main

import (
	"database/sql"
	"errors"
	"fmt"
	"net/http"
)

const activeRun = "SELECT EXISTS(SELECT 1 FROM runs WHERE campaign_id=$1 AND status IN ('queued','running'))"

// remove runs the statements in one transaction, unless the campaign has a run
// in progress that would write the data back.
func remove(w http.ResponseWriter, tx *sql.Tx, campaign int, id any, statements []string) {
	var active bool
	if err := tx.QueryRow(activeRun, campaign).Scan(&active); err != nil {
		serverError(w, err)
		return
	}
	if active {
		fail(w, 409, "Esperá a que termine la búsqueda en curso")
		return
	}
	for _, q := range statements {
		if _, err := tx.Exec(q, id); err != nil {
			serverError(w, err)
			return
		}
	}
	if err := tx.Commit(); err != nil {
		serverError(w, err)
		return
	}
	fmt.Fprint(w, "true")
}

// deleteLead takes a company out of one campaign.
func deleteLead(w http.ResponseWriter, r *http.Request) {
	tx, err := db.BeginTx(r.Context(), nil)
	if err != nil {
		serverError(w, err)
		return
	}
	defer tx.Rollback()
	var id, campaign int
	err = tx.QueryRow("SELECT id,campaign_id FROM leads WHERE id::text=$1 FOR UPDATE", r.PathValue("id")).Scan(&id, &campaign)
	if errors.Is(err, sql.ErrNoRows) {
		fail(w, 404, "Empresa desconocida")
		return
	}
	if err != nil {
		serverError(w, err)
		return
	}
	remove(w, tx, campaign, id, []string{
		"INSERT INTO removed(campaign_id,domain) SELECT l.campaign_id,c.domain FROM leads l JOIN companies c ON c.id=l.company_id WHERE l.id=$1 ON CONFLICT DO NOTHING",
		"DELETE FROM outreach WHERE lead_id=$1",
		"DELETE FROM evidence WHERE lead_id=$1",
		"DELETE FROM contacts WHERE company_id=(SELECT company_id FROM leads WHERE id=$1) AND NOT EXISTS(SELECT 1 FROM leads o WHERE o.company_id=contacts.company_id AND o.id<>$1)",
		"DELETE FROM leads WHERE id=$1",
	})
}

func deleteCampaign(w http.ResponseWriter, r *http.Request) {
	tx, err := db.BeginTx(r.Context(), nil)
	if err != nil {
		serverError(w, err)
		return
	}
	defer tx.Rollback()
	var id, total int
	err = tx.QueryRow("SELECT id,(SELECT count(*) FROM campaigns) FROM campaigns WHERE id::text=$1 FOR UPDATE", r.PathValue("id")).Scan(&id, &total)
	if errors.Is(err, sql.ErrNoRows) {
		fail(w, 404, "Campaña desconocida")
		return
	}
	if err != nil {
		serverError(w, err)
		return
	}
	// An empty table would bring the initial campaign back on the next start.
	if total == 1 {
		fail(w, 409, "Creá otra campaña antes de eliminar la única que queda")
		return
	}
	remove(w, tx, id, id, []string{
		"DELETE FROM outreach WHERE lead_id IN (SELECT id FROM leads WHERE campaign_id=$1)",
		"DELETE FROM evidence WHERE lead_id IN (SELECT id FROM leads WHERE campaign_id=$1)",
		"DELETE FROM contacts WHERE company_id IN (SELECT company_id FROM leads WHERE campaign_id=$1) AND company_id NOT IN (SELECT company_id FROM leads WHERE campaign_id<>$1)",
		"DELETE FROM leads WHERE campaign_id=$1",
		"DELETE FROM run_events WHERE run_id IN (SELECT id FROM runs WHERE campaign_id=$1)",
		"DELETE FROM tasks WHERE run_id IN (SELECT id FROM runs WHERE campaign_id=$1)",
		"DELETE FROM runs WHERE campaign_id=$1",
		"DELETE FROM removed WHERE campaign_id=$1",
		"DELETE FROM campaigns WHERE id=$1",
	})
}
