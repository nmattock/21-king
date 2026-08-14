package player

import (
	"math"
	"math/big"
	"testing"

	"21-king/internal/cards"
	"21-king/internal/dealer"
)

func TestQuarterDeckNaturalBlackjackEV(t *testing.T) {
	// Quarter deck. Player takes the only Ace + a Ten → natural BJ.
	// Upcard Ten: after removing A,T (player) and T (up), no Ace remains
	// so dealer BJ is impossible → payoff is always +3/2.
	res, err := Evaluate(Config{
		PlayerCards: []int{cards.Ace, cards.Ten},
		Upcard:      cards.Ten,
		Decks:       1,
		HitSoft17:   false,
		Counts:      cards.QuarterDeck(),
		Action:      "stand",
		Rules:       Rules{BlackjackPays3to2: true, MaxSplits: 4},
	})
	if err != nil {
		t.Fatal(err)
	}
	assertPlayerFrac(t, "BJ EV", res.EV, 3, 2)
	assertPlayerFrac(t, "BJ mass", res.Outcomes.Blackjack, 1, 1)
}

func TestQuarterDeckStandPushAndWin(t *testing.T) {
	// Thin shoe carved from quarter-deck ranks so the dealer always finishes 18.
	// After player cards + Ten up are removed, only 8s remain for the hole.

	// Player 9,9 (=18), dealer Ten up → hole is always 8 → dealer 18 → push → EV 0.
	push, err := Evaluate(Config{
		PlayerCards: []int{9, 9},
		Upcard:      cards.Ten,
		Decks:       1,
		HitSoft17:   false,
		Counts:      map[int]int{1: 0, 2: 0, 3: 0, 4: 0, 5: 0, 6: 0, 7: 0, 8: 2, 9: 2, 10: 1},
		Action:      "stand",
		Rules:       Rules{BlackjackPays3to2: true, MaxSplits: 4},
	})
	if err != nil {
		t.Fatal(err)
	}
	assertPlayerFrac(t, "18 vs 18 EV", push.EV, 0, 1)

	// Player Ten,9 (=19) vs Ten up → dealer always 18 → EV +1.
	win, err := Evaluate(Config{
		PlayerCards: []int{cards.Ten, 9},
		Upcard:      cards.Ten,
		Decks:       1,
		HitSoft17:   false,
		Counts:      map[int]int{1: 0, 2: 0, 3: 0, 4: 0, 5: 0, 6: 0, 7: 0, 8: 2, 9: 1, 10: 2},
		Action:      "stand",
		Rules:       Rules{BlackjackPays3to2: true, MaxSplits: 4},
	})
	if err != nil {
		t.Fatal(err)
	}
	assertPlayerFrac(t, "19 vs 18 EV", win.EV, 1, 1)
}

func TestQuarterDeckStandLoseToDealerBJ(t *testing.T) {
	// Quarter deck. Player 20 (T,T), dealer Ace up.
	// After removing T,T and A: 10 cards left (2–9×1, T×2).
	// Dealer BJ iff hole is T: 2/10 = 1/5.
	// Against BJ player loses; otherwise compare 20 vs dealer total/bust.
	//
	// We check the BJ component exactly via dealer masses, and the total EV
	// against an independent recomputation using the same fixed dealer masses.
	res, err := Evaluate(Config{
		PlayerCards: []int{cards.Ten, cards.Ten},
		Upcard:      cards.Ace,
		Decks:       1,
		HitSoft17:   false,
		Counts:      cards.QuarterDeck(),
		Action:      "stand",
		Rules:       Rules{BlackjackPays3to2: true, MaxSplits: 4},
	})
	if err != nil {
		t.Fatal(err)
	}

	shoe := mustShoe(t, cards.QuarterDeck())
	shoe = shoe.Remove(cards.Ten).Remove(cards.Ten)
	masses, err := dealer.CalculateMasses(dealer.Config{
		Decks: 1, Upcard: cards.Ace, HitSoft17: false, Counts: shoe.CountsMap(),
	})
	if err != nil {
		t.Fatal(err)
	}
	assertRat(t, "dealer BJ", masses.M[dealer.OutBJ], 2, 10)

	want := standEVVsMasses(20, false, masses)
	got := mustRat(t, res.EV.Num, res.EV.Den)
	if got.Cmp(want) != 0 {
		t.Fatalf("EV got %s want %s", got.RatString(), want.RatString())
	}
}

func TestQuarterDeckDoubleExact(t *testing.T) {
	// Player 5+6 soft/hard 11, dealer 9, quarter deck.
	// Double draws exactly one card from the 10-card post-deal shoe, then stands at 2×.
	// Verify EV equals the manual average of 2×payoff against fixed dealer masses.
	cfg := Config{
		PlayerCards: []int{5, 6},
		Upcard:      9,
		Decks:       1,
		HitSoft17:   false,
		Counts:      cards.QuarterDeck(),
		Action:      "double",
		Rules:       Rules{BlackjackPays3to2: true, MaxSplits: 4},
	}
	res, err := Evaluate(cfg)
	if err != nil {
		t.Fatal(err)
	}

	shoe := mustShoe(t, cards.QuarterDeck())
	shoe = shoe.Remove(5).Remove(6)
	masses, err := dealer.CalculateMasses(dealer.Config{
		Decks: 1, Upcard: 9, HitSoft17: false, Counts: shoe.CountsMap(),
	})
	if err != nil {
		t.Fatal(err)
	}
	draw := shoe.Remove(9)
	total := draw.Total() // 10
	if total != 10 {
		t.Fatalf("draw shoe total=%d want 10", total)
	}

	want := new(big.Rat)
	outSum := new(big.Rat)
	for r := cards.Ace; r <= cards.Ten; r++ {
		n := draw[r]
		if n == 0 {
			continue
		}
		w := new(big.Rat).SetFrac64(int64(n), int64(total))
		h := makeHand([]int{5, 6, r})
		pay := standEVVsMasses(h.Total, false, masses) // 11+card never natural BJ
		term := new(big.Rat).Mul(pay, big.NewRat(2, 1))
		want.Add(want, new(big.Rat).Mul(term, w))
		outSum.Add(outSum, w)
	}
	if outSum.Cmp(big.NewRat(1, 1)) != 0 {
		t.Fatalf("weights sum %s", outSum.RatString())
	}

	got := mustRat(t, res.EV.Num, res.EV.Den)
	if got.Cmp(want) != 0 {
		t.Fatalf("double EV got %s want %s (decimal got %.6f)", got.RatString(), want.RatString(), res.EV.Decimal)
	}

	// Finish chart must sum to 1 and cannot include natural BJ.
	assertPlayerFrac(t, "double BJ mass", res.Outcomes.Blackjack, 0, 1)
	sum := res.Outcomes.Below17.Decimal + res.Outcomes.Seventeen.Decimal +
		res.Outcomes.Eighteen.Decimal + res.Outcomes.Nineteen.Decimal +
		res.Outcomes.Twenty.Decimal + res.Outcomes.TwentyOne.Decimal +
		res.Outcomes.Blackjack.Decimal + res.Outcomes.Bust.Decimal
	if math.Abs(sum-1) > 1e-12 {
		t.Fatalf("outcome sum=%v", sum)
	}
}

func TestQuarterDeckThreeCard21LosesToDealerBJ(t *testing.T) {
	// 7+7+7 = 21 (not a natural). Vs Ace on quarter deck, dealer BJ mass > 0
	// and that mass contributes −1 (not a push).
	res, err := Evaluate(Config{
		PlayerCards: []int{7, 7, 7},
		Upcard:      cards.Ace,
		Decks:       1,
		HitSoft17:   false,
		Counts: map[int]int{ // enough sevens + ace + tens from a thin shoe
			1: 1, 2: 0, 3: 0, 4: 0, 5: 0, 6: 0, 7: 3, 8: 0, 9: 0, 10: 4,
		},
		Action: "stand",
		Rules:  Rules{BlackjackPays3to2: true, MaxSplits: 4},
	})
	if err != nil {
		t.Fatal(err)
	}
	assertPlayerFrac(t, "not BJ", res.Outcomes.Blackjack, 0, 1)
	assertPlayerFrac(t, "is 21", res.Outcomes.TwentyOne, 1, 1)

	// After removing 7,7,7 and Ace up: 4 tens left only → dealer always BJ → EV -1.
	assertPlayerFrac(t, "EV vs certain dealer BJ", res.EV, -1, 1)
}

func standEVVsMasses(total int, natural bool, masses dealer.Masses) *big.Rat {
	dm := masses.M
	ev := new(big.Rat)
	if natural {
		nonBJ := new(big.Rat).Sub(big.NewRat(1, 1), dm[dealer.OutBJ])
		return new(big.Rat).Mul(nonBJ, big.NewRat(3, 2))
	}
	ev.Add(ev, new(big.Rat).Mul(dm[dealer.OutBJ], big.NewRat(-1, 1)))
	ev.Add(ev, new(big.Rat).Mul(dm[dealer.OutBust], big.NewRat(1, 1)))
	for _, row := range []struct {
		out   int
		score int
	}{
		{dealer.Out17, 17}, {dealer.Out18, 18}, {dealer.Out19, 19},
		{dealer.Out20, 20}, {dealer.Out21, 21},
	} {
		cmp := 0
		if total > row.score {
			cmp = 1
		} else if total < row.score {
			cmp = -1
		}
		if cmp != 0 {
			ev.Add(ev, new(big.Rat).Mul(dm[row.out], big.NewRat(int64(cmp), 1)))
		}
	}
	return ev
}

func mustShoe(t *testing.T, counts map[int]int) cards.Shoe {
	t.Helper()
	s, err := cards.ShoeFromCounts(counts)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func mustRat(t *testing.T, num, den string) *big.Rat {
	t.Helper()
	r := new(big.Rat)
	if _, ok := r.SetString(num + "/" + den); !ok {
		t.Fatalf("bad rat %s/%s", num, den)
	}
	return r
}

func assertRat(t *testing.T, name string, got *big.Rat, num, den int64) {
	t.Helper()
	want := new(big.Rat).SetFrac64(num, den)
	if got.Cmp(want) != 0 {
		t.Fatalf("%s: got %s want %s", name, got.RatString(), want.RatString())
	}
}

func assertPlayerFrac(t *testing.T, name string, f Fraction, num, den int64) {
	t.Helper()
	want := new(big.Rat).SetFrac64(num, den)
	got := mustRat(t, f.Num, f.Den)
	if got.Cmp(want) != 0 {
		t.Fatalf("%s: got %s/%s want %s", name, f.Num, f.Den, want.RatString())
	}
}
