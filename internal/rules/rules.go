package rules

// TableRules describes common blackjack table options.
// Player EV uses these later; dealer probs currently use Decks + HitSoft17.
type TableRules struct {
	ID                 int64  `json:"id"`
	Name               string `json:"name"`
	Decks              int    `json:"decks"`
	HitSoft17          bool   `json:"hit_soft_17"`
	DoubleAfterSplit   bool   `json:"double_after_split"`
	SurrenderAllowed   bool   `json:"surrender_allowed"`
	SplitAcesOneCard   bool   `json:"split_aces_one_card"`
	MaxSplits          int    `json:"max_splits"`
	BlackjackPays3to2  bool   `json:"blackjack_pays_3_to_2"`
}

// Default returns a common 6-deck H17 casino ruleset.
func Default() TableRules {
	return TableRules{
		Name:              "default",
		Decks:             6,
		HitSoft17:         true,
		DoubleAfterSplit:  true,
		SurrenderAllowed:  false,
		SplitAcesOneCard:  true,
		MaxSplits:         4,
		BlackjackPays3to2: true,
	}
}

// FourDeckS17DAS is the first seeded strategy-chart ruleset.
func FourDeckS17DAS() TableRules {
	return TableRules{
		Name:              "4d-s17-das",
		Decks:             4,
		HitSoft17:         false,
		DoubleAfterSplit:  true,
		SurrenderAllowed:  false,
		SplitAcesOneCard:  true,
		MaxSplits:         4,
		BlackjackPays3to2: true,
	}
}

// EqualSettings compares game parameters (ignores ID).
func EqualSettings(a, b TableRules) bool {
	return a.Decks == b.Decks &&
		a.HitSoft17 == b.HitSoft17 &&
		a.DoubleAfterSplit == b.DoubleAfterSplit &&
		a.SurrenderAllowed == b.SurrenderAllowed &&
		a.SplitAcesOneCard == b.SplitAcesOneCard &&
		a.MaxSplits == b.MaxSplits &&
		a.BlackjackPays3to2 == b.BlackjackPays3to2
}

// Validate checks rule bounds.
func (r TableRules) Validate() error {
	if r.Decks < 1 || r.Decks > 20 {
		return errf("decks must be between 1 and 20")
	}
	if r.MaxSplits < 2 || r.MaxSplits > 4 {
		return errf("max_splits must be between 2 and 4 (max hands after splitting)")
	}
	if r.Name == "" {
		return errf("name is required")
	}
	return nil
}

type rulesError string

func (e rulesError) Error() string { return string(e) }

func errf(msg string) error { return rulesError(msg) }
