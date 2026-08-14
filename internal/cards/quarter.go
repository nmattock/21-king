package cards

// QuarterDeck is 1/4 of a standard 52-card deck by rank:
// one of each A–9 and four tens (13 cards).
func QuarterDeck() map[int]int {
	return map[int]int{
		Ace: 1, 2: 1, 3: 1, 4: 1, 5: 1, 6: 1, 7: 1, 8: 1, 9: 1, Ten: 4,
	}
}
