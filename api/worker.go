package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strconv"
	"time"
)

const unconfirmedCap = 50

func socialNetwork(host string) bool {
	switch host {
	case "instagram.com", "facebook.com", "tiktok.com", "youtube.com":
		return true
	}
	return false
}

func worker() {
	for {
		worked, err := tick()
		if err != nil {
			log.Print(err)
		}
		if !worked || err != nil {
			time.Sleep(2 * time.Second)
		}
	}
}

// A session lock is released automatically when the process disconnects.
func tick() (bool, error) {
	ctx := context.Background()
	conn, err := db.Conn(ctx)
	if err != nil {
		return false, err
	}
	defer conn.Close()
	var locked bool
	if err = conn.QueryRowContext(ctx, "SELECT pg_try_advisory_lock(742013)").Scan(&locked); err != nil || !locked {
		return false, err
	}
	defer conn.ExecContext(ctx, "SELECT pg_advisory_unlock(742013)")
	var id, campaign, attempts int
	var discovered bool
	var raw []byte
	err = conn.QueryRowContext(ctx, `SELECT r.id,r.campaign_id,r.discovered,r.attempts,c.config FROM runs r JOIN campaigns c ON c.id=r.campaign_id WHERE r.status IN ('queued','running') AND available_at<=now() ORDER BY r.id LIMIT 1`).Scan(&id, &campaign, &discovered, &attempts, &raw)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if _, err = conn.ExecContext(ctx, "UPDATE runs SET status='running' WHERE id=$1", id); err != nil {
		return false, err
	}
	err = step(conn, id, campaign, discovered, raw)
	if err != nil {
		state := "queued"
		if attempts >= 2 {
			state = "failed"
		}
		if errors.Is(err, errBudget) {
			state = "budget_exhausted"
		}
		trace(id, "Error en este paso (intento "+strconv.Itoa(attempts+1)+")", err.Error())
		// One company that keeps failing must not stop the others. Provider and
		// budget errors would hit every company, so those still end the run.
		if state == "failed" && !errors.Is(err, errProvider) {
			skipped, skipErr := skipCompany(conn, id)
			if skipErr != nil {
				return false, skipErr
			}
			if skipped {
				return true, err
			}
		}
		_, updateErr := conn.ExecContext(ctx, "UPDATE runs SET status=$2,error=$3,attempts=attempts+1,available_at=now()+interval '20 seconds' WHERE id=$1", id, state, err.Error())
		if updateErr != nil {
			return false, updateErr
		}
		return true, err
	}
	return true, nil
}

// skipCompany gives up on the company being researched, if there is one.
func skipCompany(conn *sql.Conn, id int) (bool, error) {
	var name string
	err := conn.QueryRowContext(context.Background(), `UPDATE tasks t SET done=true FROM companies c, runs r
 WHERE c.id=t.company_id AND r.id=t.run_id AND r.discovered AND t.run_id=$1
 AND t.company_id=(SELECT min(company_id) FROM tasks WHERE run_id=$1 AND NOT done) RETURNING c.name`, id).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	trace(id, "Se omite "+name+" después de 3 intentos fallidos", "")
	_, err = conn.ExecContext(context.Background(), "UPDATE runs SET attempts=0,available_at=now() WHERE id=$1", id)
	return true, err
}
func step(conn *sql.Conn, id, campaign int, discovered bool, raw []byte) error {
	ctx := context.Background()
	if !discovered {
		var found struct{ Companies []Candidate }
		var known string
		if err := conn.QueryRowContext(ctx, "SELECT coalesce(string_agg(c.domain, ', '),'') FROM companies c JOIN leads l ON l.company_id=c.id WHERE l.campaign_id=$1", campaign).Scan(&known); err != nil {
			return err
		}
		_, err := search(conn, id, "Buscá hasta cinco marcas nuevas que cumplan esta campaña. Para cada empresa incluí una página consultada de su dominio oficial. Dominios ya investigados: "+known+". Campaña: "+string(raw), researchInstructions, discovery, &found)
		if err != nil {
			return err
		}
		tx, err := conn.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		defer tx.Rollback()
		accepted := 0
		for i, c := range found.Companies {
			if i >= 5 {
				break
			}
			host := domain(c.URL)
			// The single discovery search rarely opens every brand's own site, so
			// the site is verified when the company is researched.
			if host == "" || c.Name == "" || socialNetwork(host) {
				reason := "dirección inválida o de una red social"
				if c.Name == "" {
					reason = "sin nombre"
				}
				trace(id, "Marca descartada: "+c.Name+" — "+reason, c.URL)
				continue
			}
			var company int
			err = tx.QueryRow("INSERT INTO companies(name,domain) VALUES($1,$2) ON CONFLICT(domain) DO UPDATE SET domain=excluded.domain RETURNING id", c.Name, host).Scan(&company)
			if err != nil {
				return err
			}
			if _, err = tx.Exec("INSERT INTO tasks(run_id,company_id,source_url) VALUES($1,$2,$3) ON CONFLICT DO NOTHING", id, company, c.URL); err != nil {
				return err
			}
			accepted++
			trace(id, "Marca aceptada: "+c.Name+" ("+host+")", c.URL)
		}
		note := ""
		if accepted == 0 {
			note = fmt.Sprintf("Sin empresas: la búsqueda propuso %d y ninguna tenía un nombre y sitio propio válidos", len(found.Companies))
		}
		if _, err = tx.Exec("UPDATE runs SET discovered=true,attempts=0,error=$2::text,status=CASE WHEN $2::text='' THEN status ELSE 'completed' END WHERE id=$1", id, note); err != nil {
			return err
		}
		if err = tx.Commit(); err != nil {
			return err
		}
		trace(id, fmt.Sprintf("Descubrimiento terminado: %d propuestas, %d aceptadas", len(found.Companies), accepted), note)
		return nil
	}
	var company int
	var name, host, source string
	err := conn.QueryRowContext(ctx, "SELECT c.id,c.name,c.domain,t.source_url FROM tasks t JOIN companies c ON c.id=t.company_id WHERE run_id=$1 AND NOT done ORDER BY c.id LIMIT 1", id).Scan(&company, &name, &host, &source)
	if errors.Is(err, sql.ErrNoRows) {
		// A task without a lead from this run is one that was skipped.
		_, err = conn.ExecContext(ctx, `UPDATE runs SET status='completed',error=coalesce((SELECT 'No se pudieron investigar: '||string_agg(c.name, ', ')
 FROM tasks t JOIN companies c ON c.id=t.company_id WHERE t.run_id=$1 AND NOT EXISTS(SELECT 1 FROM leads l WHERE l.company_id=c.id AND l.run_id=$1)),'') WHERE id=$1`, id)
		trace(id, "Ejecución completada", "")
		return err
	}
	if err != nil {
		return err
	}
	trace(id, "Investigando "+name+" ("+host+")", "")
	var c Config
	if err = json.Unmarshal(raw, &c); err != nil {
		return err
	}
	var r Research
	investigate := func() (map[string]bool, error) {
		r = Research{}
		return search(conn, id, fmt.Sprintf("Investigá %s en %s. Campaña: %s. Usá solo fuentes del dominio oficial. Incluí un criterio únicamente si la fuente lo demuestra de forma directa y explícita; ante la duda, omitilo. Tener sitio web, redes sociales o promociones no demuestra inversión en publicidad paga. Invitar a creadoras a inscribirse no demuestra colaboraciones ya realizadas. Organizar eventos o tener una comunidad no es colaborar con creadoras. En evidence devolvé un hecho breve en español por criterio demostrado, usando su nombre exacto. Usá criterion ICP solo si la evidencia confirma mercado e ICP completos. Para decisores profesionales públicos copiá el pasaje literal en quote con nombre, cargo y correo si está publicado. Si no hay email dejalo vacío.", name, host, raw), researchInstructions, research, &r)
	}
	sources, err := investigate()
	if err != nil {
		return err
	}
	if !consultedDomain(host, sources) {
		trace(id, name+": no se encontró "+host+"; se busca su sitio oficial", "")
		url, found, err := locate(conn, id, name, c.Market)
		if err != nil {
			return err
		}
		verified := false
		if found != "" && found != host {
			moved, ok, err := relocate(conn, id, company, name, found, url)
			if err != nil {
				return err
			}
			if ok {
				trace(id, name+": el sitio correcto es "+found, url)
				company, host, source = moved, found, url
				if sources, err = investigate(); err != nil {
					return err
				}
				verified = consultedDomain(host, sources)
			}
		}
		if !verified {
			trace(id, name+": no se pudo verificar su sitio; no se guarda", "")
			if _, err = conn.ExecContext(ctx, "UPDATE tasks SET done=true WHERE run_id=$1 AND company_id=$2", id, company); err != nil {
				return err
			}
			_, err = conn.ExecContext(ctx, "UPDATE runs SET attempts=0,error='' WHERE id=$1", id)
			return err
		}
	}
	weights := map[string]int{}
	for _, k := range c.Criteria {
		weights[k.Name] = k.Weight
	}
	facts := []Fact{}
	score := 0
	fit := false
	seen := map[string]bool{}
	for _, f := range r.Evidence {
		f.Criterion = matchCriterion(f.Criterion, weights)
		weight, ok := weights[f.Criterion]
		if !sources[canonical(f.URL)] || domain(f.URL) != host || f.Fact == "" || (!ok && f.Criterion != "ICP") {
			trace(id, "Hallazgo descartado de "+name+": "+f.Criterion+" (fuente no consultada, de otro dominio, vacío o criterio desconocido)", f.Fact+"\n"+f.URL)
			continue
		}
		facts = append(facts, f)
		if !seen[f.Criterion] {
			score += weight
			seen[f.Criterion] = true
		}
		if f.Criterion == "ICP" {
			fit = true
		}
	}
	social, proven, styled, err := checkSocial(conn, id, name, host, c)
	if err != nil {
		return err
	}
	// A lead cannot rank high without a confirmed profile, social proof and,
	// when the campaign asks for one, its brand style.
	qualified := fit && proven && styled
	if !qualified {
		score = min(score, unconfirmedCap)
	}
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var lead int
	err = tx.QueryRow(`INSERT INTO leads(campaign_id,company_id,score,fit,run_id) VALUES($1,$2,$3,$4,$5) ON CONFLICT(campaign_id,company_id) DO UPDATE SET score=excluded.score,fit=excluded.fit,run_id=excluded.run_id RETURNING id`, campaign, company, score, fit, id).Scan(&lead)
	if err != nil {
		return err
	}
	facts = append(facts, social...)
	facts = append(facts, Fact{"Descubrimiento", "Dominio oficial encontrado durante la búsqueda", source})
	for i, f := range facts {
		var eid int
		err = tx.QueryRow(`INSERT INTO evidence(lead_id,criterion,fact,url) VALUES($1,$2,$3,$4) ON CONFLICT(lead_id,criterion,fact,url) DO UPDATE SET url=excluded.url RETURNING id`, lead, f.Criterion, f.Fact, f.URL).Scan(&eid)
		if err != nil {
			return err
		}
		if i == 0 && qualified {
			body := fmt.Sprintf("Hola, equipo de %s. %s. Desde Visto nos gustaría conversar sobre esta propuesta: %s. ¿Podemos coordinar una reunión breve?", name, f.Fact, c.Value)
			_, err = tx.Exec("INSERT INTO outreach(lead_id,evidence_id,body) VALUES($1,$2,$3) ON CONFLICT(lead_id) DO NOTHING", lead, eid, body)
			if err != nil {
				return err
			}
		}
	}
	for _, p := range r.Contacts {
		if !validContact(p, host, sources) {
			trace(id, "Contacto descartado de "+name+": sin cita o fuente verificable", p.Name+" · "+p.Role+"\n"+p.URL)
		} else {
			_, err = tx.Exec("INSERT INTO contacts(company_id,name,role,email,url,quote) VALUES($1,$2,$3,$4,$5,$6) ON CONFLICT DO NOTHING", company, p.Name, p.Role, p.Email, p.URL, p.Quote)
			if err != nil {
				return err
			}
		}
	}
	if _, err = tx.Exec("UPDATE tasks SET done=true WHERE run_id=$1 AND company_id=$2", id, company); err != nil {
		return err
	}
	if _, err = tx.Exec("UPDATE runs SET attempts=0,error='' WHERE id=$1", id); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	trace(id, fmt.Sprintf("%s: score %d/100, ICP confirmado: %t", name, score, fit), "")
	return nil
}
