package dealer

import (
	"math"
	"math/big"
	"testing"

	"21-king/internal/cards"
)

func TestQuarterDeckDealerBlackjackExact(t *testing.T) {
	// Quarter deck: A×1, 2–9×1, T×4 (13 cards).
	//
	// Ten up → 12 cards left. BJ iff hole is Ace: 1/12.
	ten, err := Calculate(Config{
		Decks: 1, Upcard: cards.Ten, HitSoft17: false, Counts: cards.QuarterDeck(),
	})
	if err != nil {
		t.Fatal(err)
	}
	assertFrac(t, "T-up BJ", ten.Blackjack, 1, 12)

	// Ace up → 12 cards left. BJ iff hole is Ten: 4/12 = 1/3.
	ace, err := Calculate(Config{
		Decks: 1, Upcard: cards.Ace, HitSoft17: false, Counts: cards.QuarterDeck(),
	})
	if err != nil {
		t.Fatal(err)
	}
	assertFrac(t, "A-up BJ", ace.Blackjack, 1, 3)

	// Five up → never BJ (hole cannot make a natural).
	five, err := Calculate(Config{
		Decks: 1, Upcard: 5, HitSoft17: false, Counts: cards.QuarterDeck(),
	})
	if err != nil {
		t.Fatal(err)
	}
	assertFrac(t, "5-up BJ", five.Blackjack, 0, 1)
}

func TestQuarterDeckDealerTenUpHoleEnumeration(t *testing.T) {
	// Ten up on a quarter deck. After removing T, 12 cards remain.
	// BJ iff hole Ace: exactly 1/12. Further hits from hard 12–16 make
	// 17–21/bust masses path-dependent, so only BJ is asserted exact here.
	res, err := Calculate(Config{
		Decks: 1, Upcard: cards.Ten, HitSoft17: false, Counts: cards.QuarterDeck(),
	})
	if err != nil {
		t.Fatal(err)
	}
	assertFrac(t, "BJ", res.Blackjack, 1, 12)
	if math.Abs(res.SumDecimals()-1) > 1e-12 {
		t.Fatalf("sum=%v", res.SumDecimals())
	}
}

func TestQuarterDeckDealerNoHitShoeExactFinishes(t *testing.T) {
	// Strip the quarter deck down so every hole card finishes without a hit:
	// only A,7,8,9,T left with a Ten up. Still Decks=1-valid counts.
	// Composition: A1, 7:1, 8:1, 9:1, T:4  (and zeros elsewhere) = 8 cards.
	counts := map[int]int{
		1: 1, 2: 0, 3: 0, 4: 0, 5: 0, 6: 0, 7: 1, 8: 1, 9: 1, 10: 4,
	}
	// Ten up → 7 cards left: A,7,8,9,T,T,T
	//   A → BJ   1/7
	//   7 → 17   1/7
	//   8 → 18   1/7
	//   9 → 19   1/7
	//   T → 20   3/7
	res, err := Calculate(Config{
		Decks: 1, Upcard: cards.Ten, HitSoft17: false, Counts: counts,
	})
	if err != nil {
		t.Fatal(err)
	}
	assertFrac(t, "BJ", res.Blackjack, 1, 7)
	assertFrac(t, "17", res.Seventeen, 1, 7)
	assertFrac(t, "18", res.Eighteen, 1, 7)
	assertFrac(t, "19", res.Nineteen, 1, 7)
	assertFrac(t, "20", res.Twenty, 3, 7)
	assertFrac(t, "21", res.TwentyOne, 0, 1)
	assertFrac(t, "bust", res.Bust, 0, 1)

	avg := res.AvgNonBust.Decimal
	// E[score|not bust] = (21·1 + 17·1 + 18·1 + 19·1 + 20·3) / 7 = 135/7
	wantAvg := 135.0 / 7.0
	if math.Abs(avg-wantAvg) > 1e-12 {
		t.Fatalf("avg non-bust got %v want %v", avg, wantAvg)
	}
}

func assertFrac(t *testing.T, name string, f Fraction, num, den int64) {
	t.Helper()
	want := new(big.Rat).SetFrac64(num, den)
	got := new(big.Rat)
	if _, ok := got.SetString(f.Num + "/" + f.Den); !ok {
		t.Fatalf("%s: bad fraction %s/%s", name, f.Num, f.Den)
	}
	if got.Cmp(want) != 0 {
		t.Fatalf("%s: got %s/%s want %s", name, f.Num, f.Den, want.RatString())
	}
}
