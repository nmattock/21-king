# 21 King

Blackjack / 21 probability calculator: exact dealer finish odds, player action EV, and precomputed basic-strategy charts with house edge.

## Requirements

- Go 1.26+
- Optional: Docker (Postgres for persisted rules and charts)

## Run locally

### Quick start (no database)

```bash
SKIP_DB=1 go run .
```

Open [http://localhost:8080](http://localhost:8080).

Rules and strategy charts stay in memory / on disk. Named rulesets are not persisted across restarts unless you use Postgres.

### With Postgres

```bash
docker compose up -d
DATABASE_URL='postgres://blackjack:blackjack@localhost:55432/blackjack?sslmode=disable' go run .
```

Default listen address is `:8080` (`ADDR` overrides). Migrations under `internal/store/migrations/` run automatically on startup.

### Tests

```bash
go test ./...
```

### Precompute / resume a strategy chart (CLI)

Builds are sequential and checkpointed under `data/strategy/jobs/<name>/` so a crash can resume:

```bash
go run ./cmd/genstrategy -name 4d-s17-das
```

Or use **Strategy → Save & queue build** in the UI (`POST /api/strategy/jobs`).

Published charts land in `data/strategy/<name>.json` and are embedded / synced to Postgres when available.

## Main features

### Calculator

- Table rules: decks, H17/S17, DAS, surrender, split-aces one card, max split hands (2–4), BJ 3:2 / 6:5
- Player hand entry with random suits for display; dealer upcard A (optional compare dealer B)
- Per-dealer deck count and remaining-rank shoe (before the deal)
- Player action EV and finish distributions: stand / hit / double / split / surrender
- Dealer finish odds (17–21, BJ, bust) and avg non-bust total
- Stake → expected £ and RTP for the selected play

### Strategy

- Precomputed EV colour maps for hard totals, soft hands, and pairs vs dealer upcard (fresh shoe)
- Best-play overlay (S / H / D / P / R) and house edge for the ruleset
- Named rulesets in the DB; switch between them; queue new builds from table settings
- Hover tooltips translate cell EV into expected £ for an example stake
- Resumable background jobs (one at a time, low parallelism to avoid OOM)

### Engine notes

- Suit-agnostic ranks (A=1 … T=10); exact `big.Rat` maths where used
- Natural blackjack only for an unsplit two-card 21; dealer BJ beats other 21s
- Chart hard totals use representative two-card compositions (e.g. hard 16 as T+6)

## API (high level)

| Method | Path | Purpose |
|--------|------|---------|
| GET | `/api/health` | Liveness |
| POST | `/api/dealer/probs` | Dealer finish probs |
| POST | `/api/player/actions` | All player actions for a hand |
| GET/PUT | `/api/rules` | Load / save a named ruleset |
| GET | `/api/rules/list` | List rulesets |
| GET | `/api/strategy` | Precomputed chart JSON |
| GET | `/api/strategy/catalog` | Rulesets + chart/job status |
| POST | `/api/strategy/jobs` | Start or resume a chart build |

## Project layout

```
cmd/genstrategy/   CLI chart builder
internal/cards/    shoe / hand helpers
internal/dealer/   dealer finish probabilities
internal/player/   action EV + finish charts
internal/strategy/ chart build + resumable jobs
internal/rules/    table-rules model
internal/store/    Postgres
internal/api/      HTTP API
web/               Calculator + Strategy UI
internal/store/migrations/  SQL
data/strategy/     published charts (jobs/ is gitignored)
```

## Hosted app

Grok Build hosting serves the static `public/` build. The calculator engine runs in the browser as WebAssembly; published strategy charts are included. Chart rebuild jobs stay on the local Go server.

```bash
./scripts/build-app.sh
node scripts/serve-app.mjs
```

## Still to build

- More seeded rulesets beyond `4d-s17-das` (e.g. 6D H17, surrender on/off)
- App Docker image / one-command full stack (compose currently only runs Postgres)
- Job queue for multiple chart builds (today: one in-process job at a time)
- Richer hard-total modelling (composition-dependent hands beyond the classic chart rows)
- Insurance and other side bets
- Wire Calculator “table rules” more tightly to Strategy catalog (shared picker / apply)
- Deploy / hosting docs and CI
