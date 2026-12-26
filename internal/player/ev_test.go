package player

import (
	"math"
	"testing"
	"time"
)

func TestStandTwentyVsSix(t *testing.T) {
	res, err := Evaluate(Config{
		PlayerCards: []int{10, 10},
		Upcard:      6,
		Decks:       6,
		HitSoft17:   true,
		Action:      "stand",
		Rules:       Rules{BlackjackPays3to2: true, MaxSplits: 4},
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.EV.Decimal <= 0 {
		t.Fatalf("20 vs 6 should be +EV, got %v", res.EV.Decimal)
	}
	if math.Abs(res.Outcomes.Twenty.Decimal-1) > 1e-12 {
		t.Fatalf("stand 20 should be certain 20, got %v", res.Outcomes.Twenty.Decimal)
	}
}

func TestSurrenderEV(t *testing.T) {
	res, err := Evaluate(Config{
		PlayerCards: []int{10, 6},
		Upcard:      10,
		Decks:       6,
		HitSoft17:   true,
		Action:      "surrender",
		Rules:       Rules{SurrenderAllowed: true, BlackjackPays3to2: true, MaxSplits: 4},
	})
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(res.EV.Decimal+0.5) > 1e-12 {
		t.Fatalf("surrender EV want -0.5 got %v", res.EV.Decimal)
	}
}

func TestDealerBJBeatsNonNatural21(t *testing.T) {
	// Three-card 21 vs Ace: when dealer has BJ, player loses (not a push).
	res, err := Evaluate(Config{
		PlayerCards: []int{7, 7, 7},
		Upcard:      1,
		Decks:       1,
		HitSoft17:   false,
		Action:      "stand",
		Rules:       Rules{BlackjackPays3to2: true, MaxSplits: 4},
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Outcomes.Blackjack.Decimal != 0 {
		t.Fatal("3-card 21 must not count as BJ")
	}
	if math.Abs(res.Outcomes.TwentyOne.Decimal-1) > 1e-12 {
		t.Fatalf("want certain 21, got %v", res.Outcomes.TwentyOne.Decimal)
	}
	// Vs Ace, P(dealer BJ)=16/49 after removing 3 sevens and ace... shoe: remove 7,7,7,A from 52.
	// EV should be less than a natural BJ's EV vs Ace.
	natural, err := Evaluate(Config{
		PlayerCards: []int{1, 10},
		Upcard:      1,
		Decks:       1,
		HitSoft17:   false,
		Action:      "stand",
		Rules:       Rules{BlackjackPays3to2: true, MaxSplits: 4},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !(res.EV.Decimal < natural.EV.Decimal) {
		t.Fatalf("non-natural 21 EV (%v) should be < natural BJ EV (%v)", res.EV.Decimal, natural.EV.Decimal)
	}
}

func TestPostSplit21IsNotBlackjack(t *testing.T) {
	// Split tens: if a hand draws Ace it is 21, not BJ — chart should not put mass only in BJ from naturals.
	// Force a tiny shoe-like check via Evaluate split and ensure BJ mass is 0 (all fromSplit).
	res, err := Evaluate(Config{
		PlayerCards: []int{10, 10},
		Upcard:      6,
		Decks:       2,
		HitSoft17:   true,
		Action:      "split",
		ExactSplit:  true,
		Rules: Rules{
			DoubleAfterSplit:  true,
			SplitAcesOneCard:  true,
			BlackjackPays3to2: true,
			MaxSplits:         2, // no resplit
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Outcomes.Blackjack.Decimal != 0 {
		t.Fatalf("post-split 21 must not be BJ, got BJ mass %v", res.Outcomes.Blackjack.Decimal)
	}
}

func TestResplitChangesEV(t *testing.T) {
	base := Rules{
		DoubleAfterSplit:  true,
		SplitAcesOneCard:  true,
		BlackjackPays3to2: true,
	}
	noResplit := base
	noResplit.MaxSplits = 2
	withResplit := base
	withResplit.MaxSplits = 4

	a, err := Evaluate(Config{
		PlayerCards: []int{8, 8},
		Upcard:      6,
		Decks:       2,
		HitSoft17:   true,
		Action:      "split",
		ExactSplit:  true,
		Rules:       noResplit,
	})
	if err != nil {
		t.Fatal(err)
	}
	b, err := Evaluate(Config{
		PlayerCards: []int{8, 8},
		Upcard:      6,
		Decks:       2,
		HitSoft17:   true,
		Action:      "split",
		ExactSplit:  true,
		Rules:       withResplit,
	})
	if err != nil {
		t.Fatal(err)
	}
	if a.EV.Decimal == b.EV.Decimal {
		t.Fatalf("expected resplit (max 4 hands) to change EV vs no resplit; both %v", a.EV.Decimal)
	}
}

func TestHitBetterThanStandSometimes(t *testing.T) {
	stand, err := Evaluate(Config{
		PlayerCards: []int{2, 2},
		Upcard:      6,
		Decks:       2,
		HitSoft17:   true,
		Action:      "stand",
		Rules:       Rules{BlackjackPays3to2: true, MaxSplits: 4},
	})
	if err != nil {
		t.Fatal(err)
	}
	hit, err := Evaluate(Config{
		PlayerCards: []int{2, 2},
		Upcard:      6,
		Decks:       2,
		HitSoft17:   true,
		Action:      "hit",
		Rules:       Rules{BlackjackPays3to2: true, MaxSplits: 4},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !(hit.EV.Decimal > stand.EV.Decimal) {
		t.Fatalf("hit 4 vs 6 should beat stand: hit=%v stand=%v", hit.EV.Decimal, stand.EV.Decimal)
	}
}

func TestSplitIndependentApproxFast(t *testing.T) {
	cfg := Config{
		PlayerCards: []int{3, 3},
		Upcard:      8,
		Decks:       6,
		HitSoft17:   false,
		Action:      "split",
		Rules: Rules{
			DoubleAfterSplit:  true,
			SplitAcesOneCard:  true,
			BlackjackPays3to2: true,
			MaxSplits:         4,
		},
	}
	start := time.Now()
	res, err := Evaluate(cfg)
	elapsed := time.Since(start)
	if err != nil {
		t.Fatal(err)
	}
	if !res.SplitApprox {
		t.Fatal("default split should be approximate")
	}
	if elapsed > 300*time.Millisecond {
		t.Fatalf("approx split 3,3 vs 8 too slow: %s", elapsed)
	}
}

func TestSplitExactFlag(t *testing.T) {
	res, err := Evaluate(Config{
		PlayerCards: []int{8, 8},
		Upcard:      6,
		Decks:       1,
		HitSoft17:   false,
		Action:      "split",
		ExactSplit:  true,
		Rules: Rules{
			DoubleAfterSplit:  true,
			SplitAcesOneCard:  true,
			BlackjackPays3to2: true,
			MaxSplits:         2,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.SplitApprox {
		t.Fatal("ExactSplit should not mark approx")
	}
}
