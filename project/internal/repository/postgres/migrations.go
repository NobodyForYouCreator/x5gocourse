package postgres

import (
	"context"
	"database/sql"
	_ "embed"
	"fmt"
)

//go:embed migrations/001_orders.up.sql
var ordersUp string

func Migrate(ctx context.Context, db *sql.DB) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(502045)`); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS order_schema_migrations (version integer PRIMARY KEY)
	`); err != nil {
		return err
	}

	var applied bool
	if err := tx.QueryRowContext(ctx, `
		SELECT EXISTS (SELECT 1 FROM order_schema_migrations WHERE version = 1)
	`).Scan(&applied); err != nil {
		return err
	}
	if !applied {
		if _, err := tx.ExecContext(ctx, ordersUp); err != nil {
			return fmt.Errorf("migration 001: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO order_schema_migrations VALUES (1)`); err != nil {
			return err
		}
	}
	return tx.Commit()
}
