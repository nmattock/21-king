package cards

import "testing"

func TestNewShoe(t *testing.T) {
	s := NewShoe(6)
	if s.Total() != 312 {
		t.Fatalf("total=%d want 312", s.Total())
	}
	if s[Ace] != 24 || s[Ten] != 96 {
		t.Fatalf("unexpected counts A=%d T=%d", s[Ace], s[Ten])
	}
}

func TestHandSoftHard(t *testing.T) {
	h := Hand{}.Add(Ace).Add(6) // soft 17
	if h.Total != 17 || h.Soft != 1 {
		t.Fatalf("soft 17: %+v", h)
	}
	h = h.Add(8) // 17 + 8 = 25 → ace converts → 15
	if h.Total != 15 || h.Soft != 0 {
		t.Fatalf("after 8: %+v", h)
	}
}

func TestIsBlackjack(t *testing.T) {
	if !IsBlackjack(Ace, Ten) || !IsBlackjack(Ten, Ace) {
		t.Fatal("expected naturals")
	}
	if IsBlackjack(Ace, 9) || IsBlackjack(Ten, Ten) {
		t.Fatal("unexpected natural")
	}
}
