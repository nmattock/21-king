package cards

import "fmt"

// Rank values used throughout the engine. Ace is 1; tens/faces are 10.
const (
	Ace = 1
	Ten = 10
	Min = Ace
	Max = Ten
)

// Shoe counts remaining cards by rank (index 1–10). Index 0 is unused.
type Shoe [11]int

// NewShoe returns a full shoe with the given number of decks.
func NewShoe(decks int) Shoe {
	var s Shoe
	for r := Ace; r <= 9; r++ {
		s[r] = 4 * decks
	}
	s[Ten] = 16 * decks // 10, J, Q, K × 4 suits × decks
	return s
}

// MaxCount is the maximum number of a rank in a full n-deck shoe.
func MaxCount(decks, rank int) int {
	if rank == Ten {
		return 16 * decks
	}
	if rank >= Ace && rank <= 9 {
		return 4 * decks
	}
	return 0
}

// ShoeFromCounts builds a shoe from rank→count (keys 1–10).
func ShoeFromCounts(counts map[int]int) (Shoe, error) {
	var s Shoe
	for r := Ace; r <= Ten; r++ {
		n, ok := counts[r]
		if !ok {
			return s, fmt.Errorf("missing count for rank %d", r)
		}
		if n < 0 {
			return s, fmt.Errorf("count for rank %d cannot be negative", r)
		}
		s[r] = n
	}
	return s, nil
}

// ValidateAgainstDecks ensures counts do not exceed a full n-deck shoe.
func (s Shoe) ValidateAgainstDecks(decks int) error {
	if decks < 1 || decks > 20 {
		return fmt.Errorf("decks must be between 1 and 20")
	}
	for r := Ace; r <= Ten; r++ {
		if s[r] > MaxCount(decks, r) {
			return fmt.Errorf("rank %d count %d exceeds max %d for %d decks",
				r, s[r], MaxCount(decks, r), decks)
		}
	}
	if s.Total() == 0 {
		return fmt.Errorf("shoe is empty")
	}
	return nil
}

// CountsMap returns rank→count for JSON/API use.
func (s Shoe) CountsMap() map[int]int {
	out := make(map[int]int, 10)
	for r := Ace; r <= Ten; r++ {
		out[r] = s[r]
	}
	return out
}

// Total returns cards remaining in the shoe.
func (s Shoe) Total() int {
	n := 0
	for r := Ace; r <= Ten; r++ {
		n += s[r]
	}
	return n
}

// Remove returns a copy with one card of the given rank removed.
func (s Shoe) Remove(rank int) Shoe {
	s[rank]--
	return s
}

// Hand tracks a running blackjack total.
type Hand struct {
	Total int
	Soft  int // number of aces currently counted as 11
}

// Add applies a card to the hand, converting soft aces to hard as needed.
func (h Hand) Add(rank int) Hand {
	if rank == Ace {
		if h.Total+11 <= 21 {
			return Hand{Total: h.Total + 11, Soft: h.Soft + 1}
		}
		return Hand{Total: h.Total + 1, Soft: h.Soft}
	}
	h.Total += rank
	for h.Total > 21 && h.Soft > 0 {
		h.Total -= 10
		h.Soft--
	}
	return h
}

// IsSoft17 is a soft 17 (Ace counted as 11).
func (h Hand) IsSoft17() bool {
	return h.Total == 17 && h.Soft > 0
}

// IsBlackjack is a natural 21 in exactly two cards.
func IsBlackjack(up, hole int) bool {
	return (up == Ace && hole == Ten) || (up == Ten && hole == Ace)
}

// Label returns a short display name for a rank.
func Label(rank int) string {
	switch rank {
	case Ace:
		return "A"
	case Ten:
		return "T"
	default:
		if rank >= 2 && rank <= 9 {
			return string(rune('0' + rank))
		}
		return "?"
	}
}
