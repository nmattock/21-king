package player

import (
	"fmt"
	"math/big"
	"sort"

	"21-king/internal/cards"
	"21-king/internal/dealer"
)

// Chart / finish buckets for the UI.
const (
	BucketBelow17 = iota
	Bucket17
	Bucket18
	Bucket19
	Bucket20
	Bucket21
	BucketBJ
	BucketBust
	numBuckets
)

// Rules that affect player actions and payoffs.
type Rules struct {
	DoubleAfterSplit  bool
	SurrenderAllowed  bool
	SplitAcesOneCard  bool
	BlackjackPays3to2 bool
	MaxSplits         int // max hands from splitting (2–4); 1 treated as 2
}

func (r Rules) maxSplitHands() int {
	n := r.MaxSplits
	if n < 2 {
		return 2
	}
	if n > 4 {
		return 4
	}
	return n
}

// Config is a full player-vs-dealer evaluation request.
type Config struct {
	PlayerCards []int // ranks 1–10
	Upcard      int
	Decks       int
	HitSoft17   bool
	Counts      map[int]int // shoe before dealing this hand; nil → full decks
	Rules       Rules
	Action      string // stand|hit|double|surrender|split
	// ExactSplit forces the full shoe-coupled resplit tree. When false (default),
	// split uses a fast approximation: one hand played with fixed shoe weights
	// (no depletion / resplits), EV doubled. Close on multi-deck shoes.
	ExactSplit bool
}

// Fraction is an exact rational plus decimal for JSON.
type Fraction struct {
	Num     string  `json:"num"`
	Den     string  `json:"den"`
	Decimal float64 `json:"decimal"`
}

func fromRat(r *big.Rat) Fraction {
	if r == nil {
		r = new(big.Rat)
	}
	f, _ := r.Float64()
	return Fraction{Num: r.Num().String(), Den: r.Denom().String(), Decimal: f}
}

// Outcomes is the player's finish distribution for the chosen action.
type Outcomes struct {
	Below17   Fraction `json:"below_17"`
	Seventeen Fraction `json:"seventeen"`
	Eighteen  Fraction `json:"eighteen"`
	Nineteen  Fraction `json:"nineteen"`
	Twenty    Fraction `json:"twenty"`
	TwentyOne Fraction `json:"twenty_one"`
	Blackjack Fraction `json:"blackjack"`
	Bust      Fraction `json:"bust"`
}

// PathExample is a concrete finishing hand that contributes mass to a bucket.
type PathExample struct {
	Cards       []int    `json:"cards"`
	Labels      []string `json:"labels"`
	Probability Fraction `json:"probability"`
}

// Result is EV + finish chart for one action.
type Result struct {
	Action          string                   `json:"action"`
	EV              Fraction                 `json:"ev"`
	Outcomes        Outcomes                 `json:"outcomes"`
	OutcomeExamples map[string][]PathExample `json:"outcome_examples,omitempty"`
	HandTotal       int                      `json:"hand_total"`
	Soft            bool                     `json:"soft"`
	IsPair          bool                     `json:"is_pair"`
	IsBJ            bool                     `json:"is_blackjack"`
	// SplitApprox is true when split used the independent-hand shortcut.
	SplitApprox bool `json:"split_approx,omitempty"`
}

// Evaluate computes EV and finish distribution for one action.
func Evaluate(cfg Config) (Result, error) {
	if len(cfg.PlayerCards) < 2 {
		return Result{}, fmt.Errorf("player needs at least 2 cards")
	}
	for _, c := range cfg.PlayerCards {
		if c < cards.Ace || c > cards.Ten {
			return Result{}, fmt.Errorf("invalid player card %d", c)
		}
	}
	if cfg.Upcard < cards.Ace || cfg.Upcard > cards.Ten {
		return Result{}, fmt.Errorf("invalid upcard")
	}
	if cfg.Decks < 1 || cfg.Decks > 20 {
		return Result{}, fmt.Errorf("decks must be 1–20")
	}

	shoe, err := buildShoe(cfg)
	if err != nil {
		return Result{}, err
	}
	for _, c := range cfg.PlayerCards {
		if shoe[c] <= 0 {
			return Result{}, fmt.Errorf("not enough rank-%d cards in shoe for player hand", c)
		}
		shoe = shoe.Remove(c)
	}
	if shoe[cfg.Upcard] <= 0 {
		return Result{}, fmt.Errorf("not enough rank-%d cards in shoe for dealer upcard", cfg.Upcard)
	}

	hand := makeHand(cfg.PlayerCards)
	dealerMasses, err := dealer.CalculateMasses(dealer.Config{
		Decks:     cfg.Decks,
		Upcard:    cfg.Upcard,
		HitSoft17: cfg.HitSoft17,
		Counts:    shoe.CountsMap(),
	})
	if err != nil {
		return Result{}, err
	}
	drawShoe := shoe.Remove(cfg.Upcard)

	bjPay := big.NewRat(3, 2)
	if !cfg.Rules.BlackjackPays3to2 {
		bjPay = big.NewRat(6, 5)
	}

	eng := &engine{
		dealer:     dealerMasses,
		bjPay:      bjPay,
		rules:      cfg.Rules,
		upcard:     cfg.Upcard,
		hitSoft:    cfg.HitSoft17,
		exactSplit: cfg.ExactSplit,
		// Path examples make deep hit/split trees expensive; skip on split.
		trackPaths: cfg.Action != "split",
		memo:       map[string]memoVal{},
		splitMemo:  map[string]memoVal{},
	}

	var (
		ev          *big.Rat
		dist        dist
		splitApprox bool
	)

	switch cfg.Action {
	case "stand":
		ev, dist = eng.stand(hand, false)
	case "hit":
		if hand.IsNatural(false) {
			return Result{}, fmt.Errorf("cannot hit blackjack")
		}
		ev, dist = eng.hit(drawShoe, hand, false, false)
	case "double":
		if hand.N != 2 {
			return Result{}, fmt.Errorf("double only on first two cards")
		}
		if hand.IsNatural(false) {
			return Result{}, fmt.Errorf("cannot double blackjack")
		}
		ev, dist = eng.double(drawShoe, hand, false)
	case "surrender":
		if !cfg.Rules.SurrenderAllowed {
			return Result{}, fmt.Errorf("surrender not allowed")
		}
		if hand.N != 2 {
			return Result{}, fmt.Errorf("surrender only on first two cards")
		}
		ev = big.NewRat(-1, 2)
		dist = emptyDist()
	case "split":
		if !hand.IsPair() {
			return Result{}, fmt.Errorf("split requires a pair")
		}
		if hand.N != 2 {
			return Result{}, fmt.Errorf("split only on first two cards")
		}
		ev, dist = eng.split(drawShoe, hand.Cards[0])
		splitApprox = !cfg.ExactSplit
	default:
		return Result{}, fmt.Errorf("unknown action %q", cfg.Action)
	}

	return Result{
		Action:          cfg.Action,
		EV:              fromRat(ev),
		Outcomes:        dist.toOutcomes(),
		OutcomeExamples: dist.toExamples(),
		HandTotal:       hand.Total,
		Soft:            hand.Soft > 0,
		IsPair:          hand.IsPair(),
		IsBJ:            hand.IsNatural(false),
		SplitApprox:     splitApprox,
	}, nil
}

func buildShoe(cfg Config) (cards.Shoe, error) {
	if cfg.Counts != nil {
		s, err := cards.ShoeFromCounts(cfg.Counts)
		if err != nil {
			return s, err
		}
		return s, s.ValidateAgainstDecks(cfg.Decks)
	}
	return cards.NewShoe(cfg.Decks), nil
}

type pHand struct {
	cards.Hand
	N     int
	Cards []int
}

func makeHand(ranks []int) pHand {
	h := pHand{Cards: append([]int(nil), ranks...)}
	for _, r := range ranks {
		h.Hand = h.Hand.Add(r)
		h.N++
	}
	return h
}

// IsNatural is a true blackjack: two-card 21 that was not created by splitting.
func (h pHand) IsNatural(fromSplit bool) bool {
	return !fromSplit && h.N == 2 && h.Total == 21
}

func (h pHand) IsPair() bool {
	return h.N == 2 && h.Cards[0] == h.Cards[1]
}

func (h pHand) Add(rank int) pHand {
	return pHand{
		Hand:  h.Hand.Add(rank),
		N:     h.N + 1,
		Cards: append(append([]int(nil), h.Cards...), rank),
	}
}

type finishPath struct {
	Cards  []int
	Weight *big.Rat
}

type dist struct {
	m         [numBuckets]*big.Rat
	paths     [numBuckets]map[string]*finishPath
	skipPaths bool // when true, only outcome masses are tracked
}

// minPathShare is the minimum fraction of a finish bucket a hand must contribute
// to be listed in outcome_examples (2% of ways to that total).
const minPathShareNum = 2
const minPathShareDen = 100

// maxTrackedPaths caps candidates per bucket while searching (more than enough
// for any set of ≥2% paths, which is at most 50).
const maxTrackedPaths = 64

func emptyDist() dist {
	d := dist{}
	for i := range d.m {
		d.m[i] = new(big.Rat)
	}
	return d
}

func cardsKey(cards []int) string {
	b := make([]byte, 0, len(cards)*3)
	for i, c := range cards {
		if i > 0 {
			b = append(b, ',')
		}
		b = append(b, byte('0'+c/10), byte('0'+c%10))
	}
	return string(b)
}

func (d *dist) notePath(bucket int, w *big.Rat, cards []int) {
	if w == nil || w.Sign() <= 0 || len(cards) == 0 {
		return
	}
	key := cardsKey(cards)
	if d.paths[bucket] == nil {
		d.paths[bucket] = map[string]*finishPath{}
	}
	if p, ok := d.paths[bucket][key]; ok {
		p.Weight.Add(p.Weight, w)
	} else {
		d.paths[bucket][key] = &finishPath{
			Cards:  append([]int(nil), cards...),
			Weight: new(big.Rat).Set(w),
		}
	}
	d.trimPaths(bucket)
}

func (d *dist) trimPaths(bucket int) {
	m := d.paths[bucket]
	if len(m) <= maxTrackedPaths {
		return
	}
	list := make([]finishPath, 0, len(m))
	for _, p := range m {
		list = append(list, finishPath{Cards: p.Cards, Weight: p.Weight})
	}
	sort.Slice(list, func(a, b int) bool {
		return list[a].Weight.Cmp(list[b].Weight) > 0
	})
	next := make(map[string]*finishPath, maxTrackedPaths)
	for _, p := range list[:maxTrackedPaths] {
		next[cardsKey(p.Cards)] = &finishPath{
			Cards:  p.Cards,
			Weight: p.Weight,
		}
	}
	d.paths[bucket] = next
}

func (d *dist) add(bucket int, w *big.Rat, cards []int) {
	d.m[bucket].Add(d.m[bucket], w)
	if d.skipPaths {
		return
	}
	d.notePath(bucket, w, cards)
}

func (d *dist) addDist(other dist, w *big.Rat) {
	for i := range d.m {
		if other.m[i].Sign() != 0 {
			term := new(big.Rat).Mul(other.m[i], w)
			d.m[i].Add(d.m[i], term)
		}
		if d.skipPaths {
			continue
		}
		for _, p := range other.paths[i] {
			d.notePath(i, new(big.Rat).Mul(p.Weight, w), p.Cards)
		}
	}
}

func rankLabel(r int) string {
	if r == 1 {
		return "A"
	}
	if r == 10 {
		return "T"
	}
	return fmt.Sprintf("%d", r)
}

func (d dist) toOutcomes() Outcomes {
	return Outcomes{
		Below17:   fromRat(d.m[BucketBelow17]),
		Seventeen: fromRat(d.m[Bucket17]),
		Eighteen:  fromRat(d.m[Bucket18]),
		Nineteen:  fromRat(d.m[Bucket19]),
		Twenty:    fromRat(d.m[Bucket20]),
		TwentyOne: fromRat(d.m[Bucket21]),
		Blackjack: fromRat(d.m[BucketBJ]),
		Bust:      fromRat(d.m[BucketBust]),
	}
}

func (d dist) toExamples() map[string][]PathExample {
	names := [numBuckets]string{
		BucketBelow17: "below_17",
		Bucket17:      "seventeen",
		Bucket18:      "eighteen",
		Bucket19:      "nineteen",
		Bucket20:      "twenty",
		Bucket21:      "twenty_one",
		BucketBJ:      "blackjack",
		BucketBust:    "bust",
	}
	out := map[string][]PathExample{}
	share := big.NewRat(minPathShareNum, minPathShareDen)
	for b := 0; b < numBuckets; b++ {
		if len(d.paths[b]) == 0 || d.m[b].Sign() <= 0 {
			continue
		}
		thresh := new(big.Rat).Mul(d.m[b], share)
		list := make([]finishPath, 0, len(d.paths[b]))
		for _, p := range d.paths[b] {
			if p.Weight.Cmp(thresh) >= 0 {
				list = append(list, finishPath{Cards: p.Cards, Weight: p.Weight})
			}
		}
		if len(list) == 0 {
			continue
		}
		sort.Slice(list, func(a, b int) bool {
			return list[a].Weight.Cmp(list[b].Weight) > 0
		})
		ex := make([]PathExample, 0, len(list))
		for _, p := range list {
			labels := make([]string, len(p.Cards))
			for i, c := range p.Cards {
				labels[i] = rankLabel(c)
			}
			ex = append(ex, PathExample{
				Cards:       append([]int(nil), p.Cards...),
				Labels:      labels,
				Probability: fromRat(p.Weight),
			})
		}
		out[names[b]] = ex
	}
	return out
}

func bucketOf(h pHand, fromSplit bool) int {
	if h.Total > 21 {
		return BucketBust
	}
	if h.IsNatural(fromSplit) {
		return BucketBJ
	}
	switch h.Total {
	case 17:
		return Bucket17
	case 18:
		return Bucket18
	case 19:
		return Bucket19
	case 20:
		return Bucket20
	case 21:
		return Bucket21
	default:
		return BucketBelow17
	}
}

type engine struct {
	dealer     dealer.Masses
	bjPay      *big.Rat
	rules      Rules
	upcard     int
	hitSoft    bool
	exactSplit bool
	trackPaths bool
	memo       map[string]memoVal
	splitMemo  map[string]memoVal
}

func (e *engine) newDist() dist {
	d := emptyDist()
	d.skipPaths = !e.trackPaths
	return d
}

type memoVal struct {
	ev   *big.Rat
	dist dist
}

func (e *engine) stand(h pHand, fromSplit bool) (*big.Rat, dist) {
	d := e.newDist()
	one := big.NewRat(1, 1)
	d.add(bucketOf(h, fromSplit), one, h.Cards)
	return e.payoffEV(h, fromSplit), d
}

// payoffEV is expected profit at 1× stake for a finished (or standing) hand.
// Dealer blackjack beats any non-natural player 21 (including 3+ card 21 and post-split 21).
func (e *engine) payoffEV(h pHand, fromSplit bool) *big.Rat {
	if h.Total > 21 {
		return big.NewRat(-1, 1)
	}
	total := big.NewRat(0, 1)
	dm := e.dealer.M

	if h.IsNatural(fromSplit) {
		nonBJ := new(big.Rat).Sub(big.NewRat(1, 1), dm[dealer.OutBJ])
		total.Add(total, new(big.Rat).Mul(nonBJ, e.bjPay))
		return total
	}

	// Dealer BJ → player loses (including non-natural 21).
	total.Add(total, new(big.Rat).Mul(dm[dealer.OutBJ], big.NewRat(-1, 1)))
	total.Add(total, new(big.Rat).Mul(dm[dealer.OutBust], big.NewRat(1, 1)))

	for _, row := range []struct {
		out   int
		score int
	}{
		{dealer.Out17, 17}, {dealer.Out18, 18}, {dealer.Out19, 19},
		{dealer.Out20, 20}, {dealer.Out21, 21},
	} {
		cmp := 0
		if h.Total > row.score {
			cmp = 1
		} else if h.Total < row.score {
			cmp = -1
		}
		if cmp != 0 {
			total.Add(total, new(big.Rat).Mul(dm[row.out], big.NewRat(int64(cmp), 1)))
		}
	}
	return total
}

func (e *engine) double(shoe cards.Shoe, h pHand, fromSplit bool) (*big.Rat, dist) {
	return e.drawOne(shoe, h, true, fromSplit)
}

func (e *engine) hit(shoe cards.Shoe, h pHand, fromSplit bool, splitAcesOneCard bool) (*big.Rat, dist) {
	return e.drawOneThenBest(shoe, h, fromSplit, splitAcesOneCard)
}

func (e *engine) drawOne(shoe cards.Shoe, h pHand, doubled bool, fromSplit bool) (*big.Rat, dist) {
	ev := new(big.Rat)
	out := e.newDist()
	total := shoe.Total()
	if total == 0 {
		sev, sd := e.stand(h, fromSplit)
		if doubled {
			sev = new(big.Rat).Mul(sev, big.NewRat(2, 1))
		}
		return sev, sd
	}
	for rank := cards.Ace; rank <= cards.Ten; rank++ {
		n := shoe[rank]
		if n == 0 {
			continue
		}
		w := new(big.Rat).SetFrac64(int64(n), int64(total))
		nh := h.Add(rank)
		cardEV := e.payoffEV(nh, fromSplit)
		if doubled {
			cardEV = new(big.Rat).Mul(cardEV, big.NewRat(2, 1))
		}
		ev.Add(ev, new(big.Rat).Mul(cardEV, w))
		out.add(bucketOf(nh, fromSplit), w, nh.Cards)
	}
	return ev, out
}

func (e *engine) drawOneThenBest(shoe cards.Shoe, h pHand, fromSplit bool, splitAcesOneCard bool) (*big.Rat, dist) {
	ev := new(big.Rat)
	out := e.newDist()
	total := shoe.Total()
	if total == 0 {
		return e.stand(h, fromSplit)
	}
	for rank := cards.Ace; rank <= cards.Ten; rank++ {
		n := shoe[rank]
		if n == 0 {
			continue
		}
		w := new(big.Rat).SetFrac64(int64(n), int64(total))
		nh := h.Add(rank)
		ns := shoe.Remove(rank)
		var cardEV *big.Rat
		var cardDist dist
		if nh.Total > 21 {
			cardEV = big.NewRat(-1, 1)
			cardDist = e.newDist()
			cardDist.add(BucketBust, big.NewRat(1, 1), nh.Cards)
		} else if splitAcesOneCard {
			cardEV, cardDist = e.stand(nh, fromSplit)
		} else {
			cardEV, cardDist = e.bestAfter(ns, nh, fromSplit)
		}
		ev.Add(ev, new(big.Rat).Mul(cardEV, w))
		out.addDist(cardDist, w)
	}
	return ev, out
}

func (e *engine) bestAfter(shoe cards.Shoe, h pHand, fromSplit bool) (*big.Rat, dist) {
	key := memoKey(shoe, h, fromSplit)
	if v, ok := e.memo[key]; ok {
		return new(big.Rat).Set(v.ev), cloneDist(v.dist)
	}

	standEV, standDist := e.stand(h, fromSplit)
	hitEV, hitDist := e.hit(shoe, h, fromSplit, false)

	ev, d := standEV, standDist
	if hitEV.Cmp(standEV) > 0 {
		ev, d = hitEV, hitDist
	}
	if fromSplit && e.rules.DoubleAfterSplit && h.N == 2 && h.Total <= 21 {
		dEV, dDist := e.double(shoe, h, fromSplit)
		if dEV.Cmp(ev) > 0 {
			ev, d = dEV, dDist
		}
	}

	e.memo[key] = memoVal{ev: new(big.Rat).Set(ev), dist: cloneDist(d)}
	return ev, d
}

func (e *engine) split(shoe cards.Shoe, rank int) (*big.Rat, dist) {
	if !e.exactSplit {
		return e.splitIndependent(shoe, rank)
	}
	maxHands := e.rules.maxSplitHands()
	// After splitting the pair we have 2 pending one-card hands.
	return e.resolvePending(shoe, rank, 2, 2, maxHands)
}

// splitIndependent plays one post-split hand with fixed shoe weights (no depletion
// during the hand) and doubles EV. Ignores resplits and the other hand's cards —
// accurate enough for multi-deck shoes, far cheaper than the exact tree.
func (e *engine) splitIndependent(shoe cards.Shoe, rank int) (*big.Rat, dist) {
	oneEV, oneDist := e.fixedShoeSplitHand(shoe, rank)
	return new(big.Rat).Mul(oneEV, big.NewRat(2, 1)), oneDist
}

func (e *engine) fixedShoeSplitHand(shoe cards.Shoe, rank int) (*big.Rat, dist) {
	h := makeHand([]int{rank})
	acesOneCard := rank == cards.Ace && e.rules.SplitAcesOneCard
	if acesOneCard {
		return e.fixedShoeDrawOne(shoe, h, false, true)
	}
	return e.fixedShoeDrawThenBest(shoe, h, true)
}

func (e *engine) fixedShoeDrawOne(shoe cards.Shoe, h pHand, doubled, fromSplit bool) (*big.Rat, dist) {
	ev := new(big.Rat)
	out := e.newDist()
	total := shoe.Total()
	if total == 0 {
		sev, sd := e.stand(h, fromSplit)
		if doubled {
			sev = new(big.Rat).Mul(sev, big.NewRat(2, 1))
		}
		return sev, sd
	}
	for rank := cards.Ace; rank <= cards.Ten; rank++ {
		n := shoe[rank]
		if n == 0 {
			continue
		}
		w := new(big.Rat).SetFrac64(int64(n), int64(total))
		nh := h.Add(rank)
		cardEV := e.payoffEV(nh, fromSplit)
		if doubled {
			cardEV = new(big.Rat).Mul(cardEV, big.NewRat(2, 1))
		}
		ev.Add(ev, new(big.Rat).Mul(cardEV, w))
		out.add(bucketOf(nh, fromSplit), w, nh.Cards)
	}
	return ev, out
}

func (e *engine) fixedShoeDrawThenBest(shoe cards.Shoe, h pHand, fromSplit bool) (*big.Rat, dist) {
	ev := new(big.Rat)
	out := e.newDist()
	total := shoe.Total()
	if total == 0 {
		return e.stand(h, fromSplit)
	}
	for rank := cards.Ace; rank <= cards.Ten; rank++ {
		n := shoe[rank]
		if n == 0 {
			continue
		}
		w := new(big.Rat).SetFrac64(int64(n), int64(total))
		nh := h.Add(rank)
		var cardEV *big.Rat
		var cardDist dist
		if nh.Total > 21 {
			cardEV = big.NewRat(-1, 1)
			cardDist = e.newDist()
			cardDist.add(BucketBust, big.NewRat(1, 1), nh.Cards)
		} else {
			cardEV, cardDist = e.fixedShoeBestAfter(shoe, nh, fromSplit)
		}
		ev.Add(ev, new(big.Rat).Mul(cardEV, w))
		out.addDist(cardDist, w)
	}
	return ev, out
}

func (e *engine) fixedShoeBestAfter(shoe cards.Shoe, h pHand, fromSplit bool) (*big.Rat, dist) {
	// Fixed shoe ⇒ future EV depends only on total/soft/N, not draw order.
	key := fmt.Sprintf("fx|%d|%d|%d|%v", h.Total, h.Soft, h.N, fromSplit)
	if v, ok := e.memo[key]; ok {
		return new(big.Rat).Set(v.ev), cloneDist(v.dist)
	}

	standEV, standDist := e.stand(h, fromSplit)
	hitEV, hitDist := e.fixedShoeDrawThenBest(shoe, h, fromSplit)

	ev, d := standEV, standDist
	if hitEV.Cmp(standEV) > 0 {
		ev, d = hitEV, hitDist
	}
	if fromSplit && e.rules.DoubleAfterSplit && h.N == 2 && h.Total <= 21 {
		dEV, dDist := e.fixedShoeDrawOne(shoe, h, true, fromSplit)
		if dEV.Cmp(ev) > 0 {
			ev, d = dEV, dDist
		}
	}

	e.memo[key] = memoVal{ev: new(big.Rat).Set(ev), dist: cloneDist(d)}
	return ev, d
}

// resolvePending plays pending one-card split hands of `rank` (exact mode).
// pending = hands still waiting for a second card; hands = total hands in this split family.
func (e *engine) resolvePending(shoe cards.Shoe, rank, pending, hands, maxHands int) (*big.Rat, dist) {
	if pending == 0 {
		return new(big.Rat), e.newDist()
	}

	key := fmt.Sprintf("%v|r%d|p%d|h%d|m%d", shoe, rank, pending, hands, maxHands)
	if v, ok := e.splitMemo[key]; ok {
		return new(big.Rat).Set(v.ev), cloneDist(v.dist)
	}

	acesOneCard := rank == cards.Ace && e.rules.SplitAcesOneCard
	canResplit := !acesOneCard && hands < maxHands

	ev := new(big.Rat)
	out := e.newDist()
	total := shoe.Total()
	if total == 0 {
		h := makeHand([]int{rank})
		sev, sd := e.stand(h, true)
		restEV, restDist := e.resolvePending(shoe, rank, pending-1, hands, maxHands)
		ev := new(big.Rat).Add(sev, restEV)
		out := e.newDist()
		if pending == 1 {
			out.addDist(sd, big.NewRat(1, 1))
		} else {
			frac := new(big.Rat).SetFrac64(1, int64(pending))
			out.addDist(sd, frac)
			out.addDist(restDist, new(big.Rat).Sub(big.NewRat(1, 1), frac))
		}
		e.splitMemo[key] = memoVal{ev: new(big.Rat).Set(ev), dist: cloneDist(out)}
		return ev, out
	}

	for c := cards.Ace; c <= cards.Ten; c++ {
		n := shoe[c]
		if n == 0 {
			continue
		}
		w := new(big.Rat).SetFrac64(int64(n), int64(total))
		ns := shoe.Remove(c)

		if canResplit && c == rank {
			// Resplit: this pending hand becomes two pending hands; hands++.
			subEV, subDist := e.resolvePending(ns, rank, pending+1, hands+1, maxHands)
			ev.Add(ev, new(big.Rat).Mul(subEV, w))
			out.addDist(subDist, w)
			continue
		}

		hand := makeHand([]int{rank, c})
		var handEV *big.Rat
		var handDist dist
		if acesOneCard {
			handEV, handDist = e.stand(hand, true)
		} else {
			handEV, handDist = e.bestAfter(ns, hand, true)
		}

		restEV, restDist := e.resolvePending(ns, rank, pending-1, hands, maxHands)
		pathEV := new(big.Rat).Add(handEV, restEV)
		ev.Add(ev, new(big.Rat).Mul(pathEV, w))

		// Chart: weight this hand's finish by w/handsAmongFinished is hard;
		// use equal weight across hands completed on this path.
		// Approximate: average this hand with the rest distribution.
		if pending == 1 {
			out.addDist(handDist, w)
		} else {
			// Mix current hand finish with remaining hands' finishes.
			frac := new(big.Rat).SetFrac64(1, int64(pending))
			restFrac := new(big.Rat).Sub(big.NewRat(1, 1), frac)
			out.addDist(handDist, new(big.Rat).Mul(w, frac))
			out.addDist(restDist, new(big.Rat).Mul(w, restFrac))
		}
	}

	e.splitMemo[key] = memoVal{ev: new(big.Rat).Set(ev), dist: cloneDist(out)}
	return ev, out
}

func cloneDist(d dist) dist {
	out := emptyDist()
	out.skipPaths = d.skipPaths
	for i := range d.m {
		out.m[i].Set(d.m[i])
		if d.skipPaths || len(d.paths[i]) == 0 {
			continue
		}
		out.paths[i] = make(map[string]*finishPath, len(d.paths[i]))
		for k, p := range d.paths[i] {
			out.paths[i][k] = &finishPath{
				Cards:  append([]int(nil), p.Cards...),
				Weight: new(big.Rat).Set(p.Weight),
			}
		}
	}
	return out
}

func memoKey(shoe cards.Shoe, h pHand, fromSplit bool) string {
	return fmt.Sprintf("%v|%v|%v", shoe, h.Cards, fromSplit)
}
