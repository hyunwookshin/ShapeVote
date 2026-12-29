// SPDX-License-Identifier: MIT

package vote

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

// TestAssign compares the Hungarian algorithm with trying every assignment.
func TestAssign(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	for range 300 {
		rows := 1 + r.IntN(5)
		cols := rows + r.IntN(3)
		score := make([][]float64, rows)
		for i := range score {
			for range cols {
				score[i] = append(score[i], float64(r.IntN(20)-10))
			}
		}
		used, total := make([]bool, cols), 0.0
		for i, j := range assign(score) {
			if used[j] {
				t.Fatal("a column was used twice")
			}
			used[j] = true
			total += score[i][j]
		}
		if best := bruteForce(score, make([]bool, cols)); math.Abs(best-total) > 1e-9 {
			t.Fatalf("got %v, best is %v for %v", total, best, score)
		}
	}
}

func bruteForce(score [][]float64, used []bool) float64 {
	if len(score) == 0 {
		return 0
	}
	best := math.Inf(-1)
	for j, s := range score[0] {
		if !used[j] {
			used[j] = true
			best = max(best, s+bruteForce(score[1:], used))
			used[j] = false
		}
	}
	return best
}

// TestRun has two functions with the same body. The second starts with other
// names, and must not use A.
func TestRun(t *testing.T) {
	var toks []Token
	for v := range 2 {
		x, y := v*2, v*2+1
		toks = append(toks, Token{"if ", -1}, Token{Var: x}, Token{">", -1}, Token{Var: y}, Token{"{", -1},
			Token{Var: x}, Token{"=", -1}, Token{Var: y}, Token{"}", -1})
	}
	p := Problem{Tokens: toks, Func: []int{0, 0, 1, 1}, Names: []string{"A", "B", "C", "D"},
		Start: []string{"A", "B", "C", "D"}, Avoid: []map[string]bool{{}, {"A": true}}}
	for _, reach := range []int{0, GzipReach} {
		o := Defaults()
		o.Reach = reach
		passes := Run(p, o)
		last := passes[len(passes)-1]
		if !slices.Equal(last[:2], last[2:]) || slices.Contains(last, "A") {
			t.Errorf("reach %d: got %v", reach, last)
		}
	}
}
