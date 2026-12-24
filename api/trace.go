package main

import (
	"encoding/json"
	"log"
	"net/http"
	"strings"
)

// trace is best effort: a run never fails because its trace could not be saved.
func trace(run int, message, detail string) {
	log.Printf("run %d: %s", run, message)
	if len(detail) > 20000 {
		detail = detail[:20000] + "…"
	}
	if _, err := db.Exec("INSERT INTO run_events(run_id,message,detail) VALUES($1,$2,$3)", run, message, strings.ReplaceAll(strings.ToValidUTF8(detail, ""), "\x00", "")); err != nil {
		log.Printf("run %d: no se pudo guardar el paso: %v", run, err)
	}
}
func events(w http.ResponseWriter, r *http.Request) {
	var data json.RawMessage
	err := db.QueryRow("SELECT coalesce(json_agg(x ORDER BY x.id),'[]') FROM (SELECT id,at,message,detail FROM run_events WHERE run_id::text=$1 ORDER BY id LIMIT 500) x", r.PathValue("id")).Scan(&data)
	if err != nil {
		log.Print(err)
		fail(w, 503, "No se pudo leer el desglose. Verificá que la tabla run_events exista.")
		return
	}
	json.NewEncoder(w).Encode(data)
}
