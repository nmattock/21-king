package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"sort"
	"strconv"
	"sync"

	"21-king/internal/cards"
	"21-king/internal/dealer"
	"21-king/internal/player"
	"21-king/internal/rules"
	"21-king/internal/store"
	"21-king/internal/strategy"
)

// Server wires HTTP handlers.
type Server struct {
	Store   *store.Store // optional; nil → in-memory default rules
	mem     rules.TableRules
	memList []rules.TableRules
	charts  map[string]json.RawMessage // rules_name → full chart JSON
	Jobs    *strategy.Runner
}

func New(st *store.Store) *Server {
	return &Server{
		Store:   st,
		mem:     rules.Default(),
		memList: []rules.TableRules{rules.Default(), rules.FourDeckS17DAS()},
		charts:  map[string]json.RawMessage{},
		Jobs:    strategy.NewRunner(strategy.DefaultJobsRoot()),
	}
}

// SetCharts registers precomputed strategy charts (from embed / files).
func (s *Server) SetCharts(charts map[string]json.RawMessage) {
	if charts == nil {
		return
	}
	s.charts = charts
}

func (s *Server) Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/health", s.handleHealth)
	mux.HandleFunc("GET /api/dealer/probs", s.handleDealerProbsGET)
	mux.HandleFunc("POST /api/dealer/probs", s.handleDealerProbsPOST)
	mux.HandleFunc("POST /api/player/action", s.handlePlayerAction)
	mux.HandleFunc("POST /api/player/actions", s.handlePlayerActions)
	mux.HandleFunc("GET /api/rules", s.handleGetRules)
	mux.HandleFunc("GET /api/rules/list", s.handleListRules)
	mux.HandleFunc("PUT /api/rules", s.handlePutRules)
	mux.HandleFunc("GET /api/strategy", s.handleGetStrategy)
	mux.HandleFunc("GET /api/strategy/list", s.handleListStrategy)
	mux.HandleFunc("GET /api/strategy/catalog", s.handleStrategyCatalog)
	mux.HandleFunc("GET /api/strategy/jobs", s.handleGetStrategyJob)
	mux.HandleFunc("POST /api/strategy/jobs", s.handlePostStrategyJob)
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

type dealerProbsRequest struct {
	Upcard    int            `json:"upcard"`
	Decks     int            `json:"decks"`
	HitSoft17 bool           `json:"hit_soft_17"`
	Counts    map[string]int `json:"counts"` // optional rank→count; keys "1"…"10"
}

type dealerProbsResponse struct {
	Upcard    int           `json:"upcard"`
	Decks     int           `json:"decks"`
	HitSoft17 bool          `json:"hit_soft_17"`
	Counts    map[int]int   `json:"counts"`
	Custom    bool          `json:"custom"`
	Outcomes  dealer.Result `json:"outcomes"`
}

func (s *Server) handleDealerProbsGET(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	upcard, err := strconv.Atoi(q.Get("upcard"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "upcard is required (1–10, Ace=1, Ten=10)")
		return
	}
	decks := 6
	if v := q.Get("decks"); v != "" {
		decks, err = strconv.Atoi(v)
		if err != nil {
			writeErr(w, http.StatusBadRequest, "invalid decks")
			return
		}
	}
	hitSoft17 := true
	if v := q.Get("hit_soft_17"); v != "" {
		hitSoft17, err = strconv.ParseBool(v)
		if err != nil {
			writeErr(w, http.StatusBadRequest, "invalid hit_soft_17")
			return
		}
	}
	s.respondProbs(w, dealerProbsRequest{
		Upcard:    upcard,
		Decks:     decks,
		HitSoft17: hitSoft17,
	})
}

func (s *Server) handleDealerProbsPOST(w http.ResponseWriter, r *http.Request) {
	var body dealerProbsRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	if body.Decks == 0 {
		body.Decks = 6
	}
	s.respondProbs(w, body)
}

func (s *Server) respondProbs(w http.ResponseWriter, req dealerProbsRequest) {
	cfg := dealer.Config{
		Decks:     req.Decks,
		Upcard:    req.Upcard,
		HitSoft17: req.HitSoft17,
	}

	custom := false
	if len(req.Counts) > 0 {
		counts, err := parseCounts(req.Counts)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		cfg.Counts = counts
		custom = !isFullShoe(counts, req.Decks)
	}

	res, err := dealer.Calculate(cfg)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}

	outCounts := cards.NewShoe(req.Decks).CountsMap()
	if cfg.Counts != nil {
		outCounts = cfg.Counts
	}

	writeJSON(w, http.StatusOK, dealerProbsResponse{
		Upcard:    req.Upcard,
		Decks:     req.Decks,
		HitSoft17: req.HitSoft17,
		Counts:    outCounts,
		Custom:    custom,
		Outcomes:  res,
	})
}

func parseCounts(raw map[string]int) (map[int]int, error) {
	out := make(map[int]int, 10)
	for r := cards.Ace; r <= cards.Ten; r++ {
		key := strconv.Itoa(r)
		n, ok := raw[key]
		if !ok {
			return nil, fmt.Errorf("counts missing rank %s", key)
		}
		out[r] = n
	}
	return out, nil
}

func isFullShoe(counts map[int]int, decks int) bool {
	full := cards.NewShoe(decks)
	for r := cards.Ace; r <= cards.Ten; r++ {
		if counts[r] != full[r] {
			return false
		}
	}
	return true
}

type playerActionRequest struct {
	PlayerCards []int          `json:"player_cards"`
	Upcard      int            `json:"upcard"`
	Decks       int            `json:"decks"`
	HitSoft17   bool           `json:"hit_soft_17"`
	Counts      map[string]int `json:"counts"`
	Action      string         `json:"action"`
	Rules       playerRulesIn  `json:"rules"`
	// ExactSplit opts into the slow full split tree. Default false = fast approx.
	ExactSplit bool `json:"exact_split"`
}

type playerRulesIn struct {
	DoubleAfterSplit  bool `json:"double_after_split"`
	SurrenderAllowed  bool `json:"surrender_allowed"`
	SplitAcesOneCard  bool `json:"split_aces_one_card"`
	BlackjackPays3to2 bool `json:"blackjack_pays_3_to_2"`
	MaxSplits         int  `json:"max_splits"`
}

func (s *Server) handlePlayerAction(w http.ResponseWriter, r *http.Request) {
	var body playerActionRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	cfg, err := playerConfigFrom(body)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	res, err := player.Evaluate(cfg)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

type actionEntry struct {
	Action    string `json:"action"`
	Available bool   `json:"available"`
	Error     string `json:"error,omitempty"`
	Result    *player.Result `json:"result,omitempty"`
}

func (s *Server) handlePlayerActions(w http.ResponseWriter, r *http.Request) {
	var body playerActionRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	base, err := playerConfigFrom(body)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}

	actions := []string{"stand", "hit", "double", "surrender", "split"}
	out := make([]actionEntry, len(actions))
	var wg sync.WaitGroup
	for i, a := range actions {
		wg.Add(1)
		go func(i int, a string) {
			defer wg.Done()
			cfg := base
			cfg.Action = a
			res, err := player.Evaluate(cfg)
			entry := actionEntry{Action: a, Available: err == nil}
			if err != nil {
				entry.Error = err.Error()
			} else {
				cp := res
				entry.Result = &cp
			}
			out[i] = entry
		}(i, a)
	}
	wg.Wait()
	writeJSON(w, http.StatusOK, map[string]any{
		"hand_total": baseHandMeta(body.PlayerCards),
		"actions":    out,
	})
}

func baseHandMeta(cardsIn []int) map[string]any {
	h := cards.Hand{}
	for _, c := range cardsIn {
		h = h.Add(c)
	}
	isPair := len(cardsIn) == 2 && cardsIn[0] == cardsIn[1]
	isBJ := len(cardsIn) == 2 && h.Total == 21
	return map[string]any{
		"total":        h.Total,
		"soft":         h.Soft > 0,
		"is_pair":      isPair,
		"is_blackjack": isBJ,
	}
}

func playerConfigFrom(body playerActionRequest) (player.Config, error) {
	if body.Decks == 0 {
		body.Decks = 6
	}
	cfg := player.Config{
		PlayerCards: body.PlayerCards,
		Upcard:      body.Upcard,
		Decks:       body.Decks,
		HitSoft17:   body.HitSoft17,
		Action:      body.Action,
		ExactSplit:  body.ExactSplit,
		Rules: player.Rules{
			DoubleAfterSplit:  body.Rules.DoubleAfterSplit,
			SurrenderAllowed:  body.Rules.SurrenderAllowed,
			SplitAcesOneCard:  body.Rules.SplitAcesOneCard,
			BlackjackPays3to2: body.Rules.BlackjackPays3to2,
			MaxSplits:         body.Rules.MaxSplits,
		},
	}
	if cfg.Rules.MaxSplits == 0 {
		cfg.Rules.MaxSplits = 4
	}
	if len(body.Counts) > 0 {
		counts, err := parseCounts(body.Counts)
		if err != nil {
			return cfg, err
		}
		cfg.Counts = counts
	}
	return cfg, nil
}

func (s *Server) handleGetRules(w http.ResponseWriter, r *http.Request) {
	name := r.URL.Query().Get("name")
	if name == "" {
		name = "default"
	}
	if s.Store == nil {
		for _, rr := range s.memList {
			if rr.Name == name {
				writeJSON(w, http.StatusOK, rr)
				return
			}
		}
		if name == s.mem.Name {
			writeJSON(w, http.StatusOK, s.mem)
			return
		}
		writeErr(w, http.StatusNotFound, "rules not found")
		return
	}
	ruleset, err := s.Store.GetByName(r.Context(), name)
	if err != nil {
		writeErr(w, http.StatusNotFound, "rules not found")
		return
	}
	writeJSON(w, http.StatusOK, ruleset)
}

func (s *Server) handleListRules(w http.ResponseWriter, r *http.Request) {
	if s.Store == nil {
		writeJSON(w, http.StatusOK, map[string]any{"rules": s.memList})
		return
	}
	list, err := s.Store.List(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"rules": list})
}

func (s *Server) handlePutRules(w http.ResponseWriter, r *http.Request) {
	var body rules.TableRules
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	if body.Name == "" {
		body.Name = "default"
	}
	if err := body.Validate(); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if s.Store == nil {
		s.mem = body
		found := false
		for i := range s.memList {
			if s.memList[i].Name == body.Name {
				s.memList[i] = body
				found = true
				break
			}
		}
		if !found {
			s.memList = append(s.memList, body)
		}
		writeJSON(w, http.StatusOK, s.mem)
		return
	}
	saved, err := s.Store.Upsert(r.Context(), body)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleGetStrategy(w http.ResponseWriter, r *http.Request) {
	name := r.URL.Query().Get("name")
	if name == "" {
		name = "4d-s17-das"
	}
	if s.Store != nil {
		row, err := s.Store.GetStrategyChart(r.Context(), name)
		if err == nil {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(row.ChartJSON)
			return
		}
	}
	if raw, ok := s.charts[name]; ok && len(raw) > 50 {
		// Skip tiny stubs (empty chart placeholder).
		var probe struct {
			Hard struct {
				Rows []string `json:"rows"`
			} `json:"hard"`
		}
		if json.Unmarshal(raw, &probe) == nil && len(probe.Hard.Rows) > 0 {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(raw)
			return
		}
	}
	if raw, err := os.ReadFile(strategy.PublishedChartPath(name)); err == nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(raw)
		return
	}
	writeErr(w, http.StatusNotFound, "strategy chart not found (job may still be running)")
}

func (s *Server) handleListStrategy(w http.ResponseWriter, r *http.Request) {
	names := map[string]struct{}{}
	if s.Store != nil {
		list, err := s.Store.ListStrategyNames(r.Context())
		if err == nil {
			for _, n := range list {
				names[n] = struct{}{}
			}
		}
	}
	for n, raw := range s.charts {
		var probe struct {
			Hard struct {
				Rows []string `json:"rows"`
			} `json:"hard"`
		}
		if json.Unmarshal(raw, &probe) == nil && len(probe.Hard.Rows) > 0 {
			names[n] = struct{}{}
		}
	}
	// Include completed on-disk publishes and known job names.
	names["4d-s17-das"] = struct{}{}
	if raw, err := os.ReadFile(strategy.PublishedChartPath("4d-s17-das")); err == nil {
		_ = raw
		names["4d-s17-das"] = struct{}{}
	}
	out := make([]string, 0, len(names))
	for n := range names {
		out = append(out, n)
	}
	sort.Strings(out)
	writeJSON(w, http.StatusOK, map[string]any{"charts": out})
}

type strategyJobRequest struct {
	Name  string            `json:"name"`
	Rules *rules.TableRules `json:"rules,omitempty"`
}

type strategyCatalogEntry struct {
	Name     string                    `json:"name"`
	Rules    rules.TableRules          `json:"rules"`
	HasChart bool                      `json:"has_chart"`
	Job      *strategy.ProgressSnapshot `json:"job,omitempty"`
}

func (s *Server) handleStrategyCatalog(w http.ResponseWriter, r *http.Request) {
	all := map[string]rules.TableRules{}

	if s.Store != nil {
		list, err := s.Store.List(r.Context())
		if err == nil {
			for _, rr := range list {
				all[rr.Name] = rr
			}
		}
	} else {
		for _, rr := range s.memList {
			all[rr.Name] = rr
		}
	}
	for _, rr := range []rules.TableRules{rules.Default(), rules.FourDeckS17DAS()} {
		if _, ok := all[rr.Name]; !ok {
			all[rr.Name] = rr
		}
	}
	if jobs, err := strategy.ListJobNames(strategy.DefaultJobsRoot()); err == nil {
		for _, name := range jobs {
			if _, ok := all[name]; ok {
				continue
			}
			if snap, err := strategy.Snapshot(strategy.JobDir(strategy.DefaultJobsRoot(), name)); err == nil {
				all[name] = snap.Meta.Rules
			}
		}
	}

	out := make([]strategyCatalogEntry, 0, len(all))
	for name, rr := range all {
		entry := strategyCatalogEntry{Name: name, Rules: rr}
		if s.chartExists(r.Context(), name) {
			entry.HasChart = true
		}
		if s.Jobs != nil {
			if snap, err := s.Jobs.Status(name); err == nil {
				cp := snap
				entry.Job = &cp
			}
		}
		out = append(out, entry)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	writeJSON(w, http.StatusOK, map[string]any{"rulesets": out})
}

func (s *Server) chartExists(ctx context.Context, name string) bool {
	if s.Store != nil {
		if _, err := s.Store.GetStrategyChart(ctx, name); err == nil {
			return true
		}
	}
	if raw, ok := s.charts[name]; ok && len(raw) > 50 {
		var probe struct {
			Hard struct {
				Rows []string `json:"rows"`
			} `json:"hard"`
		}
		if json.Unmarshal(raw, &probe) == nil && len(probe.Hard.Rows) > 0 {
			return true
		}
	}
	if raw, err := os.ReadFile(strategy.PublishedChartPath(name)); err == nil && len(raw) > 50 {
		return true
	}
	return false
}

func (s *Server) handleGetStrategyJob(w http.ResponseWriter, r *http.Request) {
	name := r.URL.Query().Get("name")
	if name == "" {
		name = "4d-s17-das"
	}
	if s.Jobs == nil {
		writeErr(w, http.StatusServiceUnavailable, "jobs not configured")
		return
	}
	snap, err := s.Jobs.Status(name)
	if err != nil {
		writeErr(w, http.StatusNotFound, "job not found")
		return
	}
	writeJSON(w, http.StatusOK, snap)
}

func (s *Server) handlePostStrategyJob(w http.ResponseWriter, r *http.Request) {
	var body strategyJobRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	ruleset, err := s.resolveRulesForJob(r.Context(), body)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if s.Store != nil {
		saved, err := s.Store.Upsert(r.Context(), ruleset)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		ruleset = saved
	} else {
		found := false
		for i := range s.memList {
			if s.memList[i].Name == ruleset.Name {
				s.memList[i] = ruleset
				found = true
				break
			}
		}
		if !found {
			s.memList = append(s.memList, ruleset)
		}
	}
	if s.Jobs == nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"rules_saved": true,
			"rules":       ruleset,
			"queued":      false,
			"error":       "jobs not configured",
		})
		return
	}
	snap, err := s.Jobs.Start(ruleset)
	if err != nil {
		// Rules are already persisted — still return the new job snapshot so the UI can list it.
		writeJSON(w, http.StatusAccepted, map[string]any{
			"rules_saved": true,
			"rules":       ruleset,
			"queued":      false,
			"error":       err.Error(),
			"meta":        snap.Meta,
			"percent":     snap.Percent,
			"has_chart":   snap.HasChart,
		})
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{
		"rules_saved": true,
		"rules":       ruleset,
		"queued":      true,
		"meta":        snap.Meta,
		"percent":     snap.Percent,
		"has_chart":   snap.HasChart,
	})
}

func (s *Server) resolveRulesForJob(ctx context.Context, body strategyJobRequest) (rules.TableRules, error) {
	if body.Rules != nil {
		rr := *body.Rules
		if body.Name != "" {
			rr.Name = body.Name
		}
		if rr.Name == "" {
			return rr, fmt.Errorf("name is required")
		}
		if rr.MaxSplits == 0 {
			rr.MaxSplits = 4
		}
		if rr.Decks == 0 {
			rr.Decks = 6
		}
		return rr, rr.Validate()
	}
	name := body.Name
	if name == "" {
		name = "4d-s17-das"
	}
	if s.Store != nil {
		rr, err := s.Store.GetByName(ctx, name)
		if err == nil {
			return rr, nil
		}
	}
	for _, rr := range s.memList {
		if rr.Name == name {
			return rr, nil
		}
	}
	return rulesetByName(name)
}

func rulesetByName(name string) (rules.TableRules, error) {
	switch name {
	case "4d-s17-das":
		return rules.FourDeckS17DAS(), nil
	case "default":
		return rules.Default(), nil
	default:
		return rules.TableRules{}, fmt.Errorf("unknown ruleset %q", name)
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}
