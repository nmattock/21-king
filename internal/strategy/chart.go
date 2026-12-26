package strategy

import (
	"fmt"
	"math"
	"sort"

	"21-king/internal/player"
	"21-king/internal/rules"
)

// Action codes for the overlay.
const (
	ActionStand     = "S"
	ActionHit       = "H"
	ActionDouble    = "D"
	ActionSplit     = "P"
	ActionSurrender = "R"
)

var actionOrder = []string{"stand", "hit", "double", "surrender", "split"}

var actionCode = map[string]string{
	"stand":     ActionStand,
	"hit":       ActionHit,
	"double":    ActionDouble,
	"split":     ActionSplit,
	"surrender": ActionSurrender,
}

// Cell is one chart square: best play + EV of that play (and optional rivals).
type Cell struct {
	Label      string             `json:"label"`
	Cards      []int              `json:"cards"`
	Upcard     int                `json:"upcard"`
	Best       string             `json:"best"`       // S|H|D|P|R
	BestAction string             `json:"best_action"` // stand|hit|…
	EV         float64            `json:"ev"`
	EVs        map[string]float64 `json:"evs"`
}

// Block is a chart section (hard / soft / pairs).
type Block struct {
	Kind  string           `json:"kind"` // hard|soft|pairs
	Rows  []string         `json:"rows"`
	Cells map[string]Cell  `json:"cells"` // keyed "row|upcard"
}

// Chart is a full basic-strategy map for one ruleset on a fresh shoe.
type Chart struct {
	RulesName  string           `json:"rules_name"`
	Rules      rules.TableRules `json:"rules"`
	HouseEdge  float64          `json:"house_edge"`  // positive ⇒ house advantage
	PlayerEdge float64          `json:"player_edge"` // −house_edge
	Hard       Block            `json:"hard"`
	Soft       Block            `json:"soft"`
	Pairs      Block            `json:"pairs"`
}

func upcards() []int {
	return []int{2, 3, 4, 5, 6, 7, 8, 9, 10, 1} // 2–T, A last
}

func cellKey(row string, up int) string {
	return fmt.Sprintf("%s|%d", row, up)
}

func hardRows() []string {
	rows := make([]string, 0, 13)
	for t := 5; t <= 17; t++ {
		rows = append(rows, fmt.Sprintf("%d", t))
	}
	return rows
}

func softRows() []string {
	return []string{"A,2", "A,3", "A,4", "A,5", "A,6", "A,7", "A,8", "A,9"}
}

func pairRows() []string {
	return []string{"A,A", "2,2", "3,3", "4,4", "5,5", "6,6", "7,7", "8,8", "9,9", "T,T"}
}

func hardCards(total int) []int {
	if total >= 12 && total <= 20 {
		return []int{10, total - 10}
	}
	a := 2
	b := total - a
	if b > 10 {
		a = total - 10
		b = 10
	}
	return []int{a, b}
}

func softCards(row string) []int {
	m := map[string]int{
		"A,2": 2, "A,3": 3, "A,4": 4, "A,5": 5,
		"A,6": 6, "A,7": 7, "A,8": 8, "A,9": 9,
	}
	return []int{1, m[row]}
}

func pairCards(row string) []int {
	m := map[string]int{
		"A,A": 1, "2,2": 2, "3,3": 3, "4,4": 4, "5,5": 5,
		"6,6": 6, "7,7": 7, "8,8": 8, "9,9": 9, "T,T": 10,
	}
	r := m[row]
	return []int{r, r}
}

func toPlayerRules(r rules.TableRules) player.Rules {
	return player.Rules{
		DoubleAfterSplit:  r.DoubleAfterSplit,
		SurrenderAllowed:  r.SurrenderAllowed,
		SplitAcesOneCard:  r.SplitAcesOneCard,
		BlackjackPays3to2: r.BlackjackPays3to2,
		MaxSplits:         r.MaxSplits,
	}
}

func handKey(cardList []int, up int) string {
	cp := append([]int(nil), cardList...)
	sort.Ints(cp)
	return fmt.Sprintf("%d-%d-%d", cp[0], cp[1], up)
}

// BestCell evaluates all legal actions for a two-card hand vs an upcard.
func BestCell(r rules.TableRules, cs []int, up int) (Cell, error) {
	pr := toPlayerRules(r)
	evs := map[string]float64{}
	var bestAct string
	bestEV := math.Inf(-1)

	for _, act := range actionOrder {
		res, err := player.Evaluate(player.Config{
			PlayerCards: cs,
			Upcard:      up,
			Decks:       r.Decks,
			HitSoft17:   r.HitSoft17,
			Rules:       pr,
			Action:      act,
			ExactSplit:  true, // strategy charts keep the full split tree
		})
		if err != nil {
			continue
		}
		ev := res.EV.Decimal
		evs[act] = ev
		if ev > bestEV {
			bestEV = ev
			bestAct = act
		}
	}
	if bestAct == "" {
		return Cell{}, fmt.Errorf("no legal actions for %v vs %d", cs, up)
	}
	return Cell{
		Cards:      append([]int(nil), cs...),
		Upcard:     up,
		Best:       actionCode[bestAct],
		BestAction: bestAct,
		EV:         bestEV,
		EVs:        evs,
	}, nil
}
