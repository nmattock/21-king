package main

import (
	"fmt"
	"time"

	"21-king/internal/player"
)

func main() {
	rules := player.Rules{
		DoubleAfterSplit: true, SurrenderAllowed: false, SplitAcesOneCard: true,
		BlackjackPays3to2: true, MaxSplits: 4,
	}
	start := time.Now()
	n := 0
	for _, a := range []string{"stand", "hit", "double"} {
		_, err := player.Evaluate(player.Config{
			PlayerCards: []int{10, 6}, Upcard: 10, Decks: 4, HitSoft17: false,
			Rules: rules, Action: a,
		})
		if err != nil {
			panic(err)
		}
		n++
	}
	t1 := time.Since(start)
	fmt.Printf("hard16 vs T (3 acts): %s\n", t1)
	s2 := time.Now()
	_, err := player.Evaluate(player.Config{
		PlayerCards: []int{8, 8}, Upcard: 6, Decks: 4, HitSoft17: false,
		Rules: rules, Action: "split",
	})
	if err != nil {
		panic(err)
	}
	fmt.Printf("split 8s vs 6: %s\n", time.Since(s2))
	fmt.Printf("total %d evals in %s\n", n+1, time.Since(start))
}
