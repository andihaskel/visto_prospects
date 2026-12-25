package main

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
)

var errBudget = errors.New("El saldo de la ejecución no cubre otra consulta a OpenAI")

const defaultModel = "gpt-6-luna"

// Reasoning models spend part of this on reasoning before the answer.
const maxOutputTokens = 6000

// One web tool call can require a model pass before and after the search.
// Reserve two full context windows plus search and output, rounded up to cents.
// Standard USD pricing. Keep unknown models disabled until priced explicitly.
func reserveCents(model string) (int, error) {
	switch model {
	case "gpt-6-luna":
		return 6, nil
	case "gpt-4o-mini", "gpt-4o-mini-2024-07-18":
		return 6, nil
	case "gpt-4.1", "gpt-4.1-2025-04-14":
		return 430, nil
	default:
		return 0, errors.New("OPENAI_MODEL no tiene una tarifa configurada para el tope")
	}
}

func runBudgetCents() (int, error) {
	cents, err := strconv.Atoi(env("OPENAI_RUN_BUDGET_CENTS", "130"))
	if err != nil || cents < 1 || cents > 100000 {
		return 0, errors.New("OPENAI_RUN_BUDGET_CENTS debe estar entre 1 y 100000")
	}
	return cents, nil
}

func reserveRequest(conn *sql.Conn, id, cents int) error {
	res, err := conn.ExecContext(context.Background(), `UPDATE runs SET reserved_cents=reserved_cents+$2
 WHERE id=$1 AND status='running' AND reserved_cents+$2<=budget_cents`, id, cents)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return errBudget
	}
	return nil
}
