package main

import (
	"context"
	"database/sql"
	"fmt"
)

var siteSchema = obj(object{"url": str})

// locate searches for a brand's own site, for when the proposed address was
// guessed. It returns empty values unless the answer is a consulted page.
func locate(conn *sql.Conn, id int, name, market string) (url, host string, err error) {
	var r struct{ URL string }
	sources, err := search(conn, id, fmt.Sprintf("Sitio web oficial y tienda en línea de la marca %s (%s)", name, market), researchInstructions+" Devolvé la portada del sitio propio de la marca, no de medios, marketplaces ni redes. Si no aparece, devolvé url vacía.", siteSchema, &r)
	if err != nil {
		return "", "", err
	}
	host = domain(r.URL)
	if host == "" || socialNetwork(host) || !consultedDomain(host, sources) {
		return "", "", nil
	}
	return r.URL, host, nil
}

// relocate points the task at the company with the right domain. ok is false
// when this run already had that company.
func relocate(conn *sql.Conn, id, company int, name, host, source string) (moved int, ok bool, err error) {
	ctx := context.Background()
	err = conn.QueryRowContext(ctx, "INSERT INTO companies(name,domain) VALUES($1,$2) ON CONFLICT(domain) DO UPDATE SET domain=excluded.domain RETURNING id", name, host).Scan(&moved)
	if err != nil {
		return 0, false, err
	}
	res, err := conn.ExecContext(ctx, "UPDATE tasks SET company_id=$3,source_url=$4 WHERE run_id=$1 AND company_id=$2 AND NOT EXISTS(SELECT 1 FROM tasks WHERE run_id=$1 AND company_id=$3)", id, company, moved, source)
	if err != nil {
		return 0, false, err
	}
	n, err := res.RowsAffected()
	return moved, n == 1, err
}
