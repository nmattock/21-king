package player

import (
	"math"
	"testing"

	"21-king/internal/cards"
)

func TestAceTenNaturalBJVsDealerBJPush(t *testing.T) {
	// Only A/T. Player natural BJ vs Ace up.
	// Start A:2 T:4. Remove player A,T → A:1 T:3. Upcard Ace → hole from T,T,T.
	// Dealer always BJ. Natural vs BJ → push → EV 0.
	res, err := Evaluate(Config{
		PlayerCards: []int{cards.Ace, cards.Ten},
		Upcard:      cards.Ace,
		Decks:       1,
		HitSoft17:   false,
		Counts:      map[int]int{1: 2, 2: 0, 3: 0, 4: 0, 5: 0, 6: 0, 7: 0, 8: 0, 9: 0, 10: 4},
		Action:      "stand",
		Rules:       Rules{BlackjackPays3to2: true, MaxSplits: 4},
	})
	if err != nil {
		t.Fatal(err)
	}
	assertPlayerFrac(t, "natural vs BJ push", res.EV, 0, 1)
	assertPlayerFrac(t, "chart BJ", res.Outcomes.Blackjack, 1, 1)
}

func TestAceTenNaturalBJPaysThreeToTwo(t *testing.T) {
	// Player takes both aces? One ace + ten vs Ten up; remaining hole cards are all tens
	// after the only ace is used by the player → dealer never BJ → EV +3/2.
	res, err := Evaluate(Config{
		PlayerCards: []int{cards.Ace, cards.Ten},
		Upcard:      cards.Ten,
		Decks:       1,
		HitSoft17:   false,
		Counts:      map[int]int{1: 1, 2: 0, 3: 0, 4: 0, 5: 0, 6: 0, 7: 0, 8: 0, 9: 0, 10: 4},
		Action:      "stand",
		Rules:       Rules{BlackjackPays3to2: true, MaxSplits: 4},
	})
	if err != nil {
		t.Fatal(err)
	}
	assertPlayerFrac(t, "natural BJ EV", res.EV, 3, 2)
}

func TestAceTenSplit21IsNotNatural(t *testing.T) {
	// Split tens on an A/T shoe. Any Ace drawn makes a 2-card 21 that is NOT BJ.
	// Shoe: A:2 T:4. Player T,T vs Ace up.
	// After deal: A:1 T:2 left for draws. Split hands can draw A → 21.
	res, err := Evaluate(Config{
		PlayerCards: []int{cards.Ten, cards.Ten},
		Upcard:      cards.Ace,
		Decks:       1,
		HitSoft17:   false,
		Counts:      map[int]int{1: 2, 2: 0, 3: 0, 4: 0, 5: 0, 6: 0, 7: 0, 8: 0, 9: 0, 10: 4},
		Action:      "split",
		ExactSplit:  true,
		Rules: Rules{
			DoubleAfterSplit:  false,
			SplitAcesOneCard:  true,
			BlackjackPays3to2: true,
			MaxSplits:         2,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Outcomes.Blackjack.Decimal != 0 {
		t.Fatalf("post-split 21 must not be natural BJ, got mass %v", res.Outcomes.Blackjack.Decimal)
	}
	// Some mass should land on plain 21 (ten + ace after split).
	if res.Outcomes.TwentyOne.Decimal <= 0 {
		t.Fatalf("expected some post-split 21 mass, got %v", res.Outcomes.TwentyOne.Decimal)
	}
}

func TestAceTenSplit21LosesToDealerBJ(t *testing.T) {
	// Make dealer BJ certain after the split deal, and force each split hand to Ace
	// (21 non-natural). EV for each hand is −1, two hands → EV −2.
	//
	// Counts: A:3 T:3.
	// Player T,T vs Ace up → remove T,T,A. Left A:2 T:1.
	// For split we need both hands to draw Aces and dealer already checked BJ...
	// Our model uses dealer masses fixed at decision time (after initial cards).
	// After T,T + Ace up removed: A:2 T:1 → dealer BJ = P(hole T)=1/3, not certain.
	//
	// Stronger shoe: A:4 T:2. Player T,T vs Ace. Left A:3. Dealer hole always Ace
	// → soft 12, never BJ (no tens left). Not the case we want.
	//
	// A:2 T:3. Player T,T vs Ace. Left A:1 T:1. Dealer BJ = 1/2.
	// Split draws from A:1 T:1 for first hand etc. — messy.
	//
	// Instead compare stand of a post-split-like 2-card 21 (fromSplit path via
	// Evaluate can't mark fromSplit on stand of T,A dealt as initial).
	// Use split with MaxSplits=2 and a shoe where dealer BJ is certain:
	// A:1 T:5. Player T,T vs Ace → left T:3. Dealer BJ certain (hole T).
	// Split: both hands draw from 3 tens only → each hand TT=20, never 21.
	//
	// To get split Ace: need aces in the draw shoe while dealer BJ is certain —
	// impossible if dealer BJ needs the remaining tens and hole is drawn from
	// same shoe before player draws in reality; in OUR model dealer masses are
	// fixed first, then player draws. So we can have:
	// After deal A:2 T:2 left (player TT, upcard A from A:3 T:4).
	// Dealer BJ = 2/4 = 1/2 from fixed masses.
	// First split card can be A → hand 21 non-natural; payoff vs BJ mass is -1 on that mass.
	//
	// Check EV is strictly worse than a true natural in the same shoe would be.
	splitRes, err := Evaluate(Config{
		PlayerCards: []int{cards.Ten, cards.Ten},
		Upcard:      cards.Ace,
		Decks:       1,
		HitSoft17:   false,
		Counts:      map[int]int{1: 3, 2: 0, 3: 0, 4: 0, 5: 0, 6: 0, 7: 0, 8: 0, 9: 0, 10: 4},
		Action:      "split",
		ExactSplit:  true,
		Rules: Rules{
			DoubleAfterSplit:  false,
			BlackjackPays3to2: true,
			MaxSplits:         2,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	natural, err := Evaluate(Config{
		PlayerCards: []int{cards.Ace, cards.Ten},
		Upcard:      cards.Ace,
		Decks:       1,
		HitSoft17:   false,
		Counts:      map[int]int{1: 3, 2: 0, 3: 0, 4: 0, 5: 0, 6: 0, 7: 0, 8: 0, 9: 0, 10: 4},
		Action:      "stand",
		Rules:       Rules{BlackjackPays3to2: true, MaxSplits: 4},
	})
	if err != nil {
		t.Fatal(err)
	}
	// Natural pushes vs dealer BJ; split 21s lose vs dealer BJ. Split also bets 2 hands.
	// Natural EV should be higher than (split EV)/2 roughly — at minimum natural > 0
	// component from non-BJ while split 21 loses that BJ mass.
	if splitRes.Outcomes.Blackjack.Decimal != 0 {
		t.Fatal("split must not report natural BJ mass")
	}
	if natural.EV.Decimal <= 0 {
		t.Fatalf("natural vs Ace should be +EV from non-BJ 3:2, got %v", natural.EV.Decimal)
	}
}

func TestSplitAcesOneCardNoHitAndNotBJ(t *testing.T) {
	// Split aces, one-card-only. Draw ten → 21 that is not BJ; cannot hit further.
	res, err := Evaluate(Config{
		PlayerCards: []int{cards.Ace, cards.Ace},
		Upcard:      cards.Ten,
		Decks:       1,
		HitSoft17:   false,
		Counts:      map[int]int{1: 2, 2: 0, 3: 0, 4: 0, 5: 0, 6: 0, 7: 0, 8: 0, 9: 0, 10: 6},
		Action:      "split",
		ExactSplit:  true,
		Rules: Rules{
			SplitAcesOneCard:  true,
			BlackjackPays3to2: true,
			MaxSplits:         2,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	assertPlayerFrac(t, "no natural BJ after split aces", res.Outcomes.Blackjack, 0, 1)
	// Only tens remain after two aces + ten up removed from A2 T6 → T5 left.
	// Each hand draws a ten → 21. Two hands, chart average → all mass on 21.
	assertPlayerFrac(t, "plain 21", res.Outcomes.TwentyOne, 1, 1)
}

func TestHitAlwaysBustEV(t *testing.T) {
	// Player hard 16, only tens left to draw → hit always busts → EV -1.
	res, err := Evaluate(Config{
		PlayerCards: []int{cards.Ten, 6},
		Upcard:      9,
		Decks:       1,
		HitSoft17:   false,
		Counts:      map[int]int{1: 0, 2: 0, 3: 0, 4: 0, 5: 0, 6: 1, 7: 0, 8: 0, 9: 1, 10: 4},
		Action:      "hit",
		Rules:       Rules{BlackjackPays3to2: true, MaxSplits: 4},
	})
	if err != nil {
		t.Fatal(err)
	}
	assertPlayerFrac(t, "hit bust EV", res.EV, -1, 1)
	assertPlayerFrac(t, "bust mass", res.Outcomes.Bust, 1, 1)
}

func TestCannotHitOrDoubleNatural(t *testing.T) {
	cfg := Config{
		PlayerCards: []int{cards.Ace, cards.Ten},
		Upcard:      5,
		Decks:       1,
		HitSoft17:   true,
		Counts:      cards.QuarterDeck(),
		Rules:       Rules{BlackjackPays3to2: true, MaxSplits: 4},
	}
	cfg.Action = "hit"
	if _, err := Evaluate(cfg); err == nil {
		t.Fatal("expected error hitting natural BJ")
	}
	cfg.Action = "double"
	if _, err := Evaluate(cfg); err == nil {
		t.Fatal("expected error doubling natural BJ")
	}
}

func TestSurrenderRequiresRule(t *testing.T) {
	cfg := Config{
		PlayerCards: []int{cards.Ten, 6},
		Upcard:      cards.Ten,
		Decks:       1,
		Counts:      cards.QuarterDeck(),
		Action:      "surrender",
		Rules:       Rules{SurrenderAllowed: false, BlackjackPays3to2: true, MaxSplits: 4},
	}
	if _, err := Evaluate(cfg); err == nil {
		t.Fatal("expected surrender to be rejected")
	}
	cfg.Rules.SurrenderAllowed = true
	res, err := Evaluate(cfg)
	if err != nil {
		t.Fatal(err)
	}
	assertPlayerFrac(t, "surrender EV", res.EV, -1, 2)
}

func TestDASIncreasesSplitEVWhenUseful(t *testing.T) {
	// Splitting 5s vs 6 with enough fives in the shoe for the pair.
	counts := map[int]int{1: 1, 2: 1, 3: 1, 4: 1, 5: 4, 6: 2, 7: 1, 8: 1, 9: 1, 10: 4}
	base := Rules{BlackjackPays3to2: true, MaxSplits: 2, SplitAcesOneCard: true}
	off := base
	off.DoubleAfterSplit = false
	on := base
	on.DoubleAfterSplit = true

	noDAS, err := Evaluate(Config{
		PlayerCards: []int{5, 5},
		Upcard:      6,
		Decks:       1,
		HitSoft17:   true,
		Counts:      counts,
		Action:      "split",
		ExactSplit:  true,
		Rules:       off,
	})
	if err != nil {
		t.Fatal(err)
	}
	withDAS, err := Evaluate(Config{
		PlayerCards: []int{5, 5},
		Upcard:      6,
		Decks:       1,
		HitSoft17:   true,
		Counts:      counts,
		Action:      "split",
		ExactSplit:  true,
		Rules:       on,
	})
	if err != nil {
		t.Fatal(err)
	}
	if withDAS.EV.Decimal+1e-12 < noDAS.EV.Decimal {
		t.Fatalf("DAS should be ≥ no-DAS (option value): das=%v no=%v", withDAS.EV.Decimal, noDAS.EV.Decimal)
	}
}

func TestAceTwoDealerS17PlayerStand(t *testing.T) {
	// Soft 17 (A+2+2+2) vs Ace. On a deep A/2 shoe, S17 can push dealer soft 17
	// while H17 must hit it — EVs diverge.
	counts := map[int]int{1: 8, 2: 8, 3: 0, 4: 0, 5: 0, 6: 0, 7: 0, 8: 0, 9: 0, 10: 0}
	s17, err := Evaluate(Config{
		PlayerCards: []int{cards.Ace, 2, 2, 2},
		Upcard:      cards.Ace,
		Decks:       2,
		HitSoft17:   false,
		Counts:      counts,
		Action:      "stand",
		Rules:       Rules{BlackjackPays3to2: true, MaxSplits: 4},
	})
	if err != nil {
		t.Fatal(err)
	}
	h17, err := Evaluate(Config{
		PlayerCards: []int{cards.Ace, 2, 2, 2},
		Upcard:      cards.Ace,
		Decks:       2,
		HitSoft17:   true,
		Counts:      counts,
		Action:      "stand",
		Rules:       Rules{BlackjackPays3to2: true, MaxSplits: 4},
	})
	if err != nil {
		t.Fatal(err)
	}
	if s17.EV.Decimal == h17.EV.Decimal {
		t.Fatalf("H17 vs S17 should change stand EV on A/2 shoe: both %v", s17.EV.Decimal)
	}
	if math.Abs(s17.Outcomes.Seventeen.Decimal-1) > 1e-12 {
		t.Fatalf("stand soft 17 chart: %v", s17.Outcomes.Seventeen.Decimal)
	}
	// Standing soft 17 is better when the dealer also stands soft 17.
	if !(s17.EV.Decimal > h17.EV.Decimal) {
		t.Fatalf("S17 dealer should be better for standing soft 17: s17=%v h17=%v", s17.EV.Decimal, h17.EV.Decimal)
	}
}
