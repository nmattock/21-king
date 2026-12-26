-- Named strategy ruleset: 4 decks, S17, DAS, max 4 hands, no surrender, one card on split aces.
INSERT INTO table_rules (
    name, decks, hit_soft_17, double_after_split, surrender_allowed,
    split_aces_one_card, max_splits, blackjack_pays_3_to_2
) VALUES (
    '4d-s17-das', 4, FALSE, TRUE, FALSE, TRUE, 4, TRUE
) ON CONFLICT (name) DO UPDATE SET
    decks = EXCLUDED.decks,
    hit_soft_17 = EXCLUDED.hit_soft_17,
    double_after_split = EXCLUDED.double_after_split,
    surrender_allowed = EXCLUDED.surrender_allowed,
    split_aces_one_card = EXCLUDED.split_aces_one_card,
    max_splits = EXCLUDED.max_splits,
    blackjack_pays_3_to_2 = EXCLUDED.blackjack_pays_3_to_2,
    updated_at = NOW();

CREATE TABLE IF NOT EXISTS strategy_charts (
    id           BIGSERIAL PRIMARY KEY,
    rules_name   TEXT NOT NULL UNIQUE,
    house_edge   DOUBLE PRECISION NOT NULL,
    player_edge  DOUBLE PRECISION NOT NULL,
    chart_json   JSONB NOT NULL,
    computed_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
