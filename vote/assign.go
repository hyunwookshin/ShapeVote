// SPDX-License-Identifier: MIT

package vote

import "math"

// assign matches each row to a distinct column to maximize the total score
// using the Hungarian algorithm. The number of columns must be at least the
// number of rows.
func assign(score [][]float64) []int {
	rows, cols := len(score), len(score[0])
	u, v := make([]float64, rows+1), make([]float64, cols+1)
	match, way := make([]int, cols+1), make([]int, cols+1) // 1-based indexes; 0 indicates no match
	for i := 1; i <= rows; i++ {
		match[0] = i
		least, used := make([]float64, cols+1), make([]bool, cols+1)
		for j := range least {
			least[j] = math.Inf(1)
		}
		at := 0
		for {
			used[at] = true
			r, next, delta := match[at], 0, math.Inf(1)
			for j := 1; j <= cols; j++ {
				if used[j] {
					continue
				}
				if c := -score[r-1][j-1] - u[r] - v[j]; c < least[j] {
					least[j], way[j] = c, at
				}
				if least[j] < delta {
					delta, next = least[j], j
				}
			}
			for j := range used {
				if used[j] {
					u[match[j]] += delta
					v[j] -= delta
				} else {
					least[j] -= delta
				}
			}
			at = next
			if match[at] == 0 {
				break
			}
		}
		for at != 0 {
			match[at] = match[way[at]]
			at = way[at]
		}
	}
	out := make([]int, rows)
	for j := 1; j <= cols; j++ {
		if match[j] > 0 {
			out[match[j]-1] = j - 1
		}
	}
	return out
}
