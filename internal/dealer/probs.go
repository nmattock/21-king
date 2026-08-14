package dealer

import (
	"fmt"
	"math/big"

	"21-king/internal/cards"
)

// Outcome keys for dealer final results.
const (
	Out17 = iota
	Out18
	Out19
	Out20
	Out21
	OutBJ
	OutBust
	numOutcomes
)

// Result holds exact rational probabilities for each dealer finish.
type Result struct {
	Seventeen  Fraction `json:"seventeen"`
	Eighteen   Fraction `json:"eighteen"`
	Nineteen   Fraction `json:"nineteen"`
	Twenty     Fraction `json:"twenty"`
	TwentyOne  Fraction `json:"twenty_one"`
	Blackjack  Fraction `json:"blackjack"`
	Bust       Fraction `json:"bust"`
	AvgNonBust Fraction `json:"avg_non_bust"` // E[total | not bust]; BJ counts as 21
}

// Fraction is an exact rational that also exposes a decimal for the UI.
type Fraction struct {
	Num   string  `json:"num"`
	Den   string  `json:"den"`
	Decimal float64 `json:"decimal"`
}

func fromRat(r *big.Rat) Fraction {
	if r == nil {
		r = new(big.Rat)
	}
	f, _ := r.Float64()
	return Fraction{
		Num:     r.Num().String(),
		Den:     r.Denom().String(),
		Decimal: f,
	}
}

// Config controls dealer drawing rules for the probability calc.
// Counts, when non-nil, is the remaining shoe before the upcard is removed.
// Keys are ranks 1–10. When nil, a full Decks shoe is used.
type Config struct {
	Decks     int
	Upcard    int  // 1–10
	HitSoft17 bool // H17 vs S17
	Counts    map[int]int
}

// Masses are exact outcome probabilities (sum to 1).
type Masses struct {
	M [numOutcomes]*big.Rat
}

// CalculateMasses returns exact dealer finish masses.
func CalculateMasses(cfg Config) (Masses, error) {
	acc, err := run(cfg)
	if err != nil {
		return Masses{}, err
	}
	return Masses{M: acc.out}, nil
}

// Calculate returns dealer finish probabilities given a single upcard.
func Calculate(cfg Config) (Result, error) {
	acc, err := run(cfg)
	if err != nil {
		return Result{}, err
	}
	return acc.toResult(), nil
}

func run(cfg Config) (*accumulator, error) {
	if cfg.Decks < 1 || cfg.Decks > 20 {
		return nil, fmt.Errorf("decks must be between 1 and 20")
	}
	if cfg.Upcard < cards.Ace || cfg.Upcard > cards.Ten {
		return nil, fmt.Errorf("upcard must be 1 (A) through 10 (T)")
	}

	var shoe cards.Shoe
	var err error
	if cfg.Counts != nil {
		shoe, err = cards.ShoeFromCounts(cfg.Counts)
		if err != nil {
			return nil, err
		}
		if err := shoe.ValidateAgainstDecks(cfg.Decks); err != nil {
			return nil, err
		}
	} else {
		shoe = cards.NewShoe(cfg.Decks)
	}

	if shoe[cfg.Upcard] == 0 {
		return nil, fmt.Errorf("no cards of rank %d left in shoe", cfg.Upcard)
	}
	shoe = shoe.Remove(cfg.Upcard)

	acc := newAccumulator()
	up := cards.Hand{}.Add(cfg.Upcard)
	one := big.NewRat(1, 1)
	drawHole(shoe, up, cfg.Upcard, cfg.HitSoft17, one, acc)
	return acc, nil
}

type accumulator struct {
	out [numOutcomes]*big.Rat
}

func newAccumulator() *accumulator {
	a := &accumulator{}
	for i := range a.out {
		a.out[i] = new(big.Rat)
	}
	return a
}

func (a *accumulator) add(outcome int, weight *big.Rat) {
	a.out[outcome].Add(a.out[outcome], weight)
}

func (a *accumulator) toResult() Result {
	return Result{
		Seventeen:  fromRat(a.out[Out17]),
		Eighteen:   fromRat(a.out[Out18]),
		Nineteen:   fromRat(a.out[Out19]),
		Twenty:     fromRat(a.out[Out20]),
		TwentyOne:  fromRat(a.out[Out21]),
		Blackjack:  fromRat(a.out[OutBJ]),
		Bust:       fromRat(a.out[OutBust]),
		AvgNonBust: fromRat(a.avgNonBust()),
	}
}

// avgNonBust is Σ(score·P(score)) / P(not bust), with blackjack scored as 21.
func (a *accumulator) avgNonBust() *big.Rat {
	sum := new(big.Rat)
	mass := new(big.Rat)
	for _, row := range []struct {
		out   int
		score int64
	}{
		{Out17, 17}, {Out18, 18}, {Out19, 19}, {Out20, 20}, {Out21, 21}, {OutBJ, 21},
	} {
		mass.Add(mass, a.out[row.out])
		term := new(big.Rat).Mul(a.out[row.out], big.NewRat(row.score, 1))
		sum.Add(sum, term)
	}
	if mass.Sign() == 0 {
		return new(big.Rat)
	}
	return sum.Quo(sum, mass)
}

func drawHole(shoe cards.Shoe, up cards.Hand, upcard int, hitSoft17 bool, weight *big.Rat, acc *accumulator) {
	total := shoe.Total()
	if total == 0 {
		return
	}
	for rank := cards.Ace; rank <= cards.Ten; rank++ {
		n := shoe[rank]
		if n == 0 {
			continue
		}
		w := new(big.Rat).SetFrac64(int64(n), int64(total))
		w.Mul(w, weight)

		if cards.IsBlackjack(upcard, rank) {
			acc.add(OutBJ, w)
			continue
		}

		hand := up.Add(rank)
		play(shoe.Remove(rank), hand, hitSoft17, w, acc)
	}
}

func play(shoe cards.Shoe, hand cards.Hand, hitSoft17 bool, weight *big.Rat, acc *accumulator) {
	if hand.Total > 21 {
		acc.add(OutBust, weight)
		return
	}
	if !mustHit(hand, hitSoft17) {
		acc.add(standOutcome(hand.Total), weight)
		return
	}

	total := shoe.Total()
	if total == 0 {
		// No cards left; stand on whatever we have (degenerate shoe).
		acc.add(standOutcome(hand.Total), weight)
		return
	}

	for rank := cards.Ace; rank <= cards.Ten; rank++ {
		n := shoe[rank]
		if n == 0 {
			continue
		}
		w := new(big.Rat).SetFrac64(int64(n), int64(total))
		w.Mul(w, weight)
		play(shoe.Remove(rank), hand.Add(rank), hitSoft17, w, acc)
	}
}

func mustHit(h cards.Hand, hitSoft17 bool) bool {
	if h.Total < 17 {
		return true
	}
	if h.IsSoft17() && hitSoft17 {
		return true
	}
	return false
}

func standOutcome(total int) int {
	switch total {
	case 17:
		return Out17
	case 18:
		return Out18
	case 19:
		return Out19
	case 20:
		return Out20
	case 21:
		return Out21
	default:
		// Should not happen for a standing dealer hand under normal rules.
		return OutBust
	}
}

// SumDecimals returns the sum of outcome decimals (sanity check ≈ 1).
func (r Result) SumDecimals() float64 {
	return r.Seventeen.Decimal + r.Eighteen.Decimal + r.Nineteen.Decimal +
		r.Twenty.Decimal + r.TwentyOne.Decimal + r.Blackjack.Decimal + r.Bust.Decimal
}
