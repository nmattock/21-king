package store

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

	"21-king/internal/rules"
)

// Store is a Postgres-backed rules repository.
type Store struct {
	db *sql.DB
}

// Connect opens a Postgres pool from DATABASE_URL (or a local default).
func Connect(ctx context.Context) (*Store, error) {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		dsn = "postgres://blackjack:blackjack@localhost:55432/blackjack?sslmode=disable"
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(8)
	db.SetConnMaxLifetime(time.Hour)

	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := db.PingContext(pingCtx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("ping postgres: %w", err)
	}
	return &Store{db: db}, nil
}

func (s *Store) Close() error {
	return s.db.Close()
}

// Migrate applies raw SQL migration text.
func (s *Store) Migrate(ctx context.Context, sqlText string) error {
	_, err := s.db.ExecContext(ctx, sqlText)
	return err
}

func (s *Store) GetByName(ctx context.Context, name string) (rules.TableRules, error) {
	const q = `
SELECT id, name, decks, hit_soft_17, double_after_split, surrender_allowed,
       split_aces_one_card, max_splits, blackjack_pays_3_to_2
FROM table_rules WHERE name = $1`
	var r rules.TableRules
	err := s.db.QueryRowContext(ctx, q, name).Scan(
		&r.ID, &r.Name, &r.Decks, &r.HitSoft17, &r.DoubleAfterSplit,
		&r.SurrenderAllowed, &r.SplitAcesOneCard, &r.MaxSplits, &r.BlackjackPays3to2,
	)
	return r, err
}

func (s *Store) List(ctx context.Context) ([]rules.TableRules, error) {
	const q = `
SELECT id, name, decks, hit_soft_17, double_after_split, surrender_allowed,
       split_aces_one_card, max_splits, blackjack_pays_3_to_2
FROM table_rules ORDER BY id`
	rows, err := s.db.QueryContext(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []rules.TableRules
	for rows.Next() {
		var r rules.TableRules
		if err := rows.Scan(
			&r.ID, &r.Name, &r.Decks, &r.HitSoft17, &r.DoubleAfterSplit,
			&r.SurrenderAllowed, &r.SplitAcesOneCard, &r.MaxSplits, &r.BlackjackPays3to2,
		); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) Upsert(ctx context.Context, r rules.TableRules) (rules.TableRules, error) {
	if err := r.Validate(); err != nil {
		return r, err
	}
	const q = `
INSERT INTO table_rules (
    name, decks, hit_soft_17, double_after_split, surrender_allowed,
    split_aces_one_card, max_splits, blackjack_pays_3_to_2
) VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
ON CONFLICT (name) DO UPDATE SET
    decks = EXCLUDED.decks,
    hit_soft_17 = EXCLUDED.hit_soft_17,
    double_after_split = EXCLUDED.double_after_split,
    surrender_allowed = EXCLUDED.surrender_allowed,
    split_aces_one_card = EXCLUDED.split_aces_one_card,
    max_splits = EXCLUDED.max_splits,
    blackjack_pays_3_to_2 = EXCLUDED.blackjack_pays_3_to_2,
    updated_at = NOW()
RETURNING id, name, decks, hit_soft_17, double_after_split, surrender_allowed,
          split_aces_one_card, max_splits, blackjack_pays_3_to_2`
	err := s.db.QueryRowContext(ctx, q,
		r.Name, r.Decks, r.HitSoft17, r.DoubleAfterSplit, r.SurrenderAllowed,
		r.SplitAcesOneCard, r.MaxSplits, r.BlackjackPays3to2,
	).Scan(
		&r.ID, &r.Name, &r.Decks, &r.HitSoft17, &r.DoubleAfterSplit,
		&r.SurrenderAllowed, &r.SplitAcesOneCard, &r.MaxSplits, &r.BlackjackPays3to2,
	)
	return r, err
}

// StrategyChartRow is a persisted precomputed chart.
type StrategyChartRow struct {
	RulesName  string
	HouseEdge  float64
	PlayerEdge float64
	ChartJSON  []byte
	ComputedAt time.Time
}

func (s *Store) UpsertStrategyChart(ctx context.Context, rulesName string, houseEdge, playerEdge float64, chartJSON []byte) error {
	const q = `
INSERT INTO strategy_charts (rules_name, house_edge, player_edge, chart_json)
VALUES ($1, $2, $3, $4::jsonb)
ON CONFLICT (rules_name) DO UPDATE SET
    house_edge = EXCLUDED.house_edge,
    player_edge = EXCLUDED.player_edge,
    chart_json = EXCLUDED.chart_json,
    computed_at = NOW()`
	_, err := s.db.ExecContext(ctx, q, rulesName, houseEdge, playerEdge, chartJSON)
	return err
}

func (s *Store) GetStrategyChart(ctx context.Context, rulesName string) (StrategyChartRow, error) {
	const q = `
SELECT rules_name, house_edge, player_edge, chart_json, computed_at
FROM strategy_charts WHERE rules_name = $1`
	var row StrategyChartRow
	err := s.db.QueryRowContext(ctx, q, rulesName).Scan(
		&row.RulesName, &row.HouseEdge, &row.PlayerEdge, &row.ChartJSON, &row.ComputedAt,
	)
	return row, err
}

func (s *Store) ListStrategyNames(ctx context.Context) ([]string, error) {
	const q = `SELECT rules_name FROM strategy_charts ORDER BY rules_name`
	rows, err := s.db.QueryContext(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		out = append(out, name)
	}
	return out, rows.Err()
}
