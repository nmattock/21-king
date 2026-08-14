package dealer

import (
	"math"
	"testing"
)

func TestDealerProbsSumToOne(t *testing.T) {
	for _, decks := range []int{1, 2, 6, 8} {
		for up := 1; up <= 10; up++ {
			for _, h17 := range []bool{false, true} {
				res, err := Calculate(Config{Decks: decks, Upcard: up, HitSoft17: h17})
				if err != nil {
					t.Fatalf("decks=%d up=%d h17=%v: %v", decks, up, h17, err)
				}
				sum := res.SumDecimals()
				if math.Abs(sum-1) > 1e-9 {
					t.Errorf("decks=%d up=%d h17=%v: sum=%v want 1", decks, up, h17, sum)
				}
			}
		}
	}
}

func TestDealerAceS17SingleDeck(t *testing.T) {
	res, err := Calculate(Config{Decks: 1, Upcard: 1, HitSoft17: false})
	if err != nil {
		t.Fatal(err)
	}

	// Natural BJ with Ace up is exactly 16/51.
	if res.Blackjack.Num != "16" || res.Blackjack.Den != "51" {
		t.Errorf("BJ fraction: got %s/%s want 16/51", res.Blackjack.Num, res.Blackjack.Den)
	}

	// Regression snapshot for single-deck S17 Ace up (exact engine output).
	want := map[string]float64{
		"17":   0.126127604788,
		"18":   0.131003055106,
		"19":   0.129486205433,
		"20":   0.131553330732,
		"21":   0.051564646924,
		"bust": 0.116539666820,
	}
	got := map[string]float64{
		"17": res.Seventeen.Decimal, "18": res.Eighteen.Decimal,
		"19": res.Nineteen.Decimal, "20": res.Twenty.Decimal,
		"21": res.TwentyOne.Decimal, "bust": res.Bust.Decimal,
	}
	for k, w := range want {
		if math.Abs(got[k]-w) > 1e-5 {
			t.Errorf("%s: got %.6f want %.6f", k, got[k], w)
		}
	}
}

func TestHitSoft17ChangesAceUp(t *testing.T) {
	s17, err := Calculate(Config{Decks: 6, Upcard: 1, HitSoft17: false})
	if err != nil {
		t.Fatal(err)
	}
	h17, err := Calculate(Config{Decks: 6, Upcard: 1, HitSoft17: true})
	if err != nil {
		t.Fatal(err)
	}
	// H17 must reduce P(17) and increase bust / other totals vs S17.
	if !(h17.Seventeen.Decimal < s17.Seventeen.Decimal) {
		t.Fatalf("expected H17 P(17) < S17 P(17): h17=%.6f s17=%.6f",
			h17.Seventeen.Decimal, s17.Seventeen.Decimal)
	}
	if !(h17.Bust.Decimal > s17.Bust.Decimal) {
		t.Fatalf("expected H17 bust > S17 bust: h17=%.6f s17=%.6f",
			h17.Bust.Decimal, s17.Bust.Decimal)
	}
	// BJ is decided before soft-17 policy matters.
	if s17.Blackjack.Decimal != h17.Blackjack.Decimal {
		t.Fatal("BJ should be identical for H17/S17")
	}
}

func TestBlackjackExact(t *testing.T) {
	res, err := Calculate(Config{Decks: 1, Upcard: 10, HitSoft17: false})
	if err != nil {
		t.Fatal(err)
	}
	if res.Blackjack.Num != "4" || res.Blackjack.Den != "51" {
		t.Errorf("BJ fraction: got %s/%s want 4/51", res.Blackjack.Num, res.Blackjack.Den)
	}
}

func TestCustomShoeRemovesTens(t *testing.T) {
	// 1-deck shoe with all tens removed except we need the upcard 5.
	counts := map[int]int{
		1: 4, 2: 4, 3: 4, 4: 4, 5: 4, 6: 4, 7: 4, 8: 4, 9: 4, 10: 0,
	}
	res, err := Calculate(Config{Decks: 1, Upcard: 5, HitSoft17: false, Counts: counts})
	if err != nil {
		t.Fatal(err)
	}
	if res.Blackjack.Decimal != 0 {
		t.Fatalf("expected no BJ with zero tens, got %v", res.Blackjack.Decimal)
	}
	if math.Abs(res.SumDecimals()-1) > 1e-9 {
		t.Fatalf("sum=%v", res.SumDecimals())
	}
}

func TestAvgNonBust(t *testing.T) {
	res, err := Calculate(Config{Decks: 1, Upcard: 10, HitSoft17: false})
	if err != nil {
		t.Fatal(err)
	}
	// Manual check from outcome decimals.
	o := res
	mass := 1 - o.Bust.Decimal
	want := (17*o.Seventeen.Decimal + 18*o.Eighteen.Decimal + 19*o.Nineteen.Decimal +
		20*o.Twenty.Decimal + 21*o.TwentyOne.Decimal + 21*o.Blackjack.Decimal) / mass
	if math.Abs(res.AvgNonBust.Decimal-want) > 1e-9 {
		t.Fatalf("avg non-bust: got %.10f want %.10f", res.AvgNonBust.Decimal, want)
	}
	if res.AvgNonBust.Decimal < 17 || res.AvgNonBust.Decimal > 21 {
		t.Fatalf("avg non-bust out of range: %v", res.AvgNonBust.Decimal)
	}
}

func TestInvalidInput(t *testing.T) {
	if _, err := Calculate(Config{Decks: 0, Upcard: 1}); err == nil {
		t.Fatal("expected decks error")
	}
	if _, err := Calculate(Config{Decks: 1, Upcard: 11}); err == nil {
		t.Fatal("expected upcard error")
	}
}
