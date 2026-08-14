CREATE TABLE IF NOT EXISTS table_rules (
    id                    BIGSERIAL PRIMARY KEY,
    name                  TEXT NOT NULL UNIQUE,
    decks                 INT  NOT NULL CHECK (decks BETWEEN 1 AND 20),
    hit_soft_17           BOOLEAN NOT NULL DEFAULT TRUE,
    double_after_split    BOOLEAN NOT NULL DEFAULT TRUE,
    surrender_allowed     BOOLEAN NOT NULL DEFAULT FALSE,
    split_aces_one_card   BOOLEAN NOT NULL DEFAULT TRUE,
    max_splits            INT  NOT NULL DEFAULT 4 CHECK (max_splits BETWEEN 2 AND 4),
    blackjack_pays_3_to_2 BOOLEAN NOT NULL DEFAULT TRUE,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at            TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

INSERT INTO table_rules (
    name, decks, hit_soft_17, double_after_split, surrender_allowed,
    split_aces_one_card, max_splits, blackjack_pays_3_to_2
) VALUES (
    'default', 6, TRUE, TRUE, FALSE, TRUE, 4, TRUE
) ON CONFLICT (name) DO NOTHING;
