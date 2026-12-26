//go:build js && wasm

package main

import (
	"encoding/json"
	"fmt"
	"strconv"
	"syscall/js"

	"21-king/internal/cards"
	"21-king/internal/dealer"
	"21-king/internal/player"
	"21-king/internal/rules"
)

func main() {
	js.Global().Set("kingEngine", js.FuncOf(handle))
	select {}
}

func handle(_ js.Value, args []js.Value) any {
	if len(args) < 1 {
		return errJSON("missing request")
	}
	path := args[0].String()
	method := "GET"
	body := ""
	if len(args) > 1 {
		method = args[1].String()
	}
	if len(args) > 2 {
		body = args[2].String()
	}
	status, payload := dispatch(method, path, body)
	out, _ := json.Marshal(map[string]any{
		"status": status,
		"body":   json.RawMessage(payload),
	})
	return string(out)
}

func dispatch(method, path, body string) (int, []byte) {
	switch {
	case path == "/api/health":
		return 200, mustJSON(map[string]string{"status": "ok"})
	case path == "/api/dealer/probs" && method == "POST":
		return dealerPOST(body)
	case path == "/api/player/action" && method == "POST":
		return playerAction(body)
	case path == "/api/player/actions" && method == "POST":
		return playerActions(body)
	default:
		return 404, errBytes("not found")
	}
}

type dealerProbsRequest struct {
	Upcard    int            `json:"upcard"`
	Decks     int            `json:"decks"`
	HitSoft17 bool           `json:"hit_soft_17"`
	Counts    map[string]int `json:"counts"`
}

func dealerPOST(body string) (int, []byte) {
	var req dealerProbsRequest
	if err := json.Unmarshal([]byte(body), &req); err != nil {
		return 400, errBytes("invalid JSON")
	}
	if req.Decks == 0 {
		req.Decks = 6
	}
	cfg := dealer.Config{Decks: req.Decks, Upcard: req.Upcard, HitSoft17: req.HitSoft17}
	custom := false
	if len(req.Counts) > 0 {
		counts, err := parseCounts(req.Counts)
		if err != nil {
			return 400, errBytes(err.Error())
		}
		cfg.Counts = counts
		custom = !isFullShoe(counts, req.Decks)
	}
	res, err := dealer.Calculate(cfg)
	if err != nil {
		return 400, errBytes(err.Error())
	}
	outCounts := cards.NewShoe(req.Decks).CountsMap()
	if cfg.Counts != nil {
		outCounts = cfg.Counts
	}
	return 200, mustJSON(map[string]any{
		"upcard":      req.Upcard,
		"decks":       req.Decks,
		"hit_soft_17": req.HitSoft17,
		"counts":      outCounts,
		"custom":      custom,
		"outcomes":    res,
	})
}

type playerActionRequest struct {
	PlayerCards []int          `json:"player_cards"`
	Upcard      int            `json:"upcard"`
	Decks       int            `json:"decks"`
	HitSoft17   bool           `json:"hit_soft_17"`
	Counts      map[string]int `json:"counts"`
	Action      string         `json:"action"`
	Rules       playerRulesIn  `json:"rules"`
	ExactSplit  bool           `json:"exact_split"`
}

type playerRulesIn struct {
	DoubleAfterSplit  bool `json:"double_after_split"`
	SurrenderAllowed  bool `json:"surrender_allowed"`
	SplitAcesOneCard  bool `json:"split_aces_one_card"`
	BlackjackPays3to2 bool `json:"blackjack_pays_3_to_2"`
	MaxSplits         int  `json:"max_splits"`
}

func playerAction(body string) (int, []byte) {
	cfg, err := playerConfigFromJSON(body)
	if err != nil {
		return 400, errBytes(err.Error())
	}
	res, err := player.Evaluate(cfg)
	if err != nil {
		return 400, errBytes(err.Error())
	}
	return 200, mustJSON(res)
}

func playerActions(body string) (int, []byte) {
	base, err := playerConfigFromJSON(body)
	if err != nil {
		return 400, errBytes(err.Error())
	}
	var raw playerActionRequest
	_ = json.Unmarshal([]byte(body), &raw)

	actions := []string{"stand", "hit", "double", "surrender", "split"}
	out := make([]map[string]any, 0, len(actions))
	for _, a := range actions {
		cfg := base
		cfg.Action = a
		res, err := player.Evaluate(cfg)
		entry := map[string]any{"action": a, "available": err == nil}
		if err != nil {
			entry["error"] = err.Error()
		} else {
			entry["result"] = res
		}
		out = append(out, entry)
	}
	h := cards.Hand{}
	for _, c := range raw.PlayerCards {
		h = h.Add(c)
	}
	isPair := len(raw.PlayerCards) == 2 && raw.PlayerCards[0] == raw.PlayerCards[1]
	isBJ := len(raw.PlayerCards) == 2 && h.Total == 21
	return 200, mustJSON(map[string]any{
		"hand_total": map[string]any{
			"total":        h.Total,
			"soft":         h.Soft > 0,
			"is_pair":      isPair,
			"is_blackjack": isBJ,
		},
		"actions": out,
	})
}

func playerConfigFromJSON(body string) (player.Config, error) {
	var bodyReq playerActionRequest
	if err := json.Unmarshal([]byte(body), &bodyReq); err != nil {
		return player.Config{}, fmt.Errorf("invalid JSON")
	}
	if bodyReq.Decks == 0 {
		bodyReq.Decks = 6
	}
	cfg := player.Config{
		PlayerCards: bodyReq.PlayerCards,
		Upcard:      bodyReq.Upcard,
		Decks:       bodyReq.Decks,
		HitSoft17:   bodyReq.HitSoft17,
		Action:      bodyReq.Action,
		ExactSplit:  bodyReq.ExactSplit,
		Rules: player.Rules{
			DoubleAfterSplit:  bodyReq.Rules.DoubleAfterSplit,
			SurrenderAllowed:  bodyReq.Rules.SurrenderAllowed,
			SplitAcesOneCard:  bodyReq.Rules.SplitAcesOneCard,
			BlackjackPays3to2: bodyReq.Rules.BlackjackPays3to2,
			MaxSplits:         bodyReq.Rules.MaxSplits,
		},
	}
	if cfg.Rules.MaxSplits == 0 {
		cfg.Rules.MaxSplits = 4
	}
	if len(bodyReq.Counts) > 0 {
		counts, err := parseCounts(bodyReq.Counts)
		if err != nil {
			return cfg, err
		}
		cfg.Counts = counts
	}
	_ = rules.Default()
	return cfg, nil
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

func mustJSON(v any) []byte {
	b, err := json.Marshal(v)
	if err != nil {
		return errBytes(err.Error())
	}
	return b
}

func errBytes(msg string) []byte {
	b, _ := json.Marshal(map[string]string{"error": msg})
	return b
}

func errJSON(msg string) string {
	b, _ := json.Marshal(map[string]any{"status": 400, "body": map[string]string{"error": msg}})
	return string(b)
}
