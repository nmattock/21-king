package dealer

import (
	"math"
	"testing"

	"21-king/internal/cards"
)

func TestAceTenShoeDealerBlackjack(t *testing.T) {
	// Only aces and tens — naturals are common and easy to check exactly.
	counts := map[int]int{
		1: 2, 2: 0, 3: 0, 4: 0, 5: 0, 6: 0, 7: 0, 8: 0, 9: 0, 10: 4,
	}

	// Ten up → 5 cards left (A,A,T,T,T). BJ iff hole Ace: 2/5.
	ten, err := Calculate(Config{Decks: 1, Upcard: cards.Ten, HitSoft17: false, Counts: counts})
	if err != nil {
		t.Fatal(err)
	}
	assertFrac(t, "T-up BJ", ten.Blackjack, 2, 5)
	// Non-BJ hole is always another Ten → hard 20 stand. No busts possible.
	assertFrac(t, "T-up 20", ten.Twenty, 3, 5)
	assertFrac(t, "T-up bust", ten.Bust, 0, 1)

	// Ace up → 5 cards left (A,T,T,T,T). BJ iff hole Ten: 4/5.
	ace, err := Calculate(Config{Decks: 1, Upcard: cards.Ace, HitSoft17: false, Counts: counts})
	if err != nil {
		t.Fatal(err)
	}
	assertFrac(t, "A-up BJ", ace.Blackjack, 4, 5)
	// Non-BJ hole is the other Ace → soft 12, then must hit tens/ace only.
	if math.Abs(ace.SumDecimals()-1) > 1e-12 {
		t.Fatalf("sum=%v", ace.SumDecimals())
	}
}

func TestAceTwoShoeSoft17H17VsS17(t *testing.T) {
	// Only aces and twos. Soft 17 is reachable as A+2+2+2.
	counts := map[int]int{
		1: 4, 2: 4, 3: 0, 4: 0, 5: 0, 6: 0, 7: 0, 8: 0, 9: 0, 10: 0,
	}

	s17, err := Calculate(Config{Decks: 1, Upcard: cards.Ace, HitSoft17: false, Counts: counts})
	if err != nil {
		t.Fatal(err)
	}
	h17, err := Calculate(Config{Decks: 1, Upcard: cards.Ace, HitSoft17: true, Counts: counts})
	if err != nil {
		t.Fatal(err)
	}

	assertFrac(t, "S17 BJ", s17.Blackjack, 0, 1)
	assertFrac(t, "H17 BJ", h17.Blackjack, 0, 1)

	if !(h17.Seventeen.Decimal < s17.Seventeen.Decimal) {
		t.Fatalf("H17 should reduce P(17): h17=%v s17=%v", h17.Seventeen.Decimal, s17.Seventeen.Decimal)
	}
	// With only A/2, H17 often converts soft 17 into 18–21 rather than bust.
	if !(h17.Nineteen.Decimal > s17.Nineteen.Decimal || h17.Eighteen.Decimal > s17.Eighteen.Decimal ||
		h17.Twenty.Decimal > s17.Twenty.Decimal || h17.TwentyOne.Decimal > s17.TwentyOne.Decimal) {
		t.Fatalf("H17 should move mass from 17 into higher totals; s17=%+v h17=%+v", s17, h17)
	}
	if math.Abs(s17.SumDecimals()-1) > 1e-12 || math.Abs(h17.SumDecimals()-1) > 1e-12 {
		t.Fatal("masses must sum to 1")
	}
}

func TestAceTwoShoeSoft17Immediate(t *testing.T) {
	// Ace up and only twos left: forced soft 13→15→17.
	// S17 stands on 17. H17 hits one more 2 → soft 19.
	counts := map[int]int{
		1: 1, 2: 4, 3: 0, 4: 0, 5: 0, 6: 0, 7: 0, 8: 0, 9: 0, 10: 0,
	}
	s17, err := Calculate(Config{Decks: 1, Upcard: cards.Ace, HitSoft17: false, Counts: counts})
	if err != nil {
		t.Fatal(err)
	}
	h17, err := Calculate(Config{Decks: 1, Upcard: cards.Ace, HitSoft17: true, Counts: counts})
	if err != nil {
		t.Fatal(err)
	}

	assertFrac(t, "S17 finish 17", s17.Seventeen, 1, 1)
	assertFrac(t, "H17 finish 19", h17.Nineteen, 1, 1)
	assertFrac(t, "H17 finish 17", h17.Seventeen, 0, 1)
}
