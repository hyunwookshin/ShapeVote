// SPDX-License-Identifier: MIT

// Package vote selects variable names that make similar code identical
// text, helping general-purpose compressors store it more efficiently.
//
// Each short run of tokens (a window) is mapped to a shape by replacing
// variables with numbered slots. Windows with the same shape vote on the names
// in one another's slots. Each function chooses its names together, using the
// combination with the highest total vote.
package vote

import (
	"math"
	"slices"
	"unicode/utf8"
)

// Token represents one piece of source text. When Var >= 0, it refers to that
// variable and Text is ignored.
type Token struct {
	Text string
	Var  int
}

// Problem describes code with renameable variables. Variable and function
// indexes start at 0.
type Problem struct {
	Tokens []Token
	Func   []int             // function index for each variable
	Avoid  []map[string]bool // names unavailable to each function
	Start  []string          // initial name assigned to each variable
	Names  []string          // candidate names, including all initial names
}

// Options configure the vote. Use Defaults unless testing other settings.
type Options struct {
	Windows []int   // window sizes measured in tokens
	Common  float64 // added weight for frequently used names
	Length  float64 // per-use cost for each character after the first
	Passes  int     // pass limit
	Reach   int     // maximum byte distance for matches; 0 is unlimited
}

// GzipReach is the maximum backward distance gzip searches for repeated text.
const GzipReach = 32768

// Defaults returns the settings used by the test suite.
func Defaults() Options {
	return Options{Windows: []int{2, 3, 4, 6, 9, 14}, Common: 0.3, Length: 2, Passes: 8}
}

// window is a token run containing one or more variables.
type window struct {
	shape int32   // shape identifier
	index int32   // position among windows of this shape
	pos   int32   // byte offset used by Reach
	vars  []int32 // variable assigned to each slot
}

type solver struct {
	p       Problem
	o       Options
	name    []int // index into p.Names for each variable's current name
	uses    []int
	members [][]int // variables grouped by function
	windows []window
	shapes  [][]int32 // windows grouped by shape, in source order
	byFunc  [][]int32 // windows containing each function's variables
	tally   []slotCount
	first   []int32 // starting tally offset for shape s's slots
}

// Run returns one name per variable for every pass. The final pass is often,
// but not always, the best; compress each result and keep the smallest.
func Run(p Problem, o Options) [][]string {
	s := newSolver(p, o)
	var passes [][]string
	for range o.Passes {
		changed := false
		for f := range s.members {
			if len(s.members[f]) > 0 && len(s.byFunc[f]) > 0 && s.renameFunc(f) {
				changed = true
			}
		}
		names := make([]string, len(s.name))
		for v, n := range s.name {
			names[v] = p.Names[n]
		}
		passes = append(passes, names)
		if !changed {
			break
		}
	}
	return passes
}

func newSolver(p Problem, o Options) *solver {
	index := make(map[string]int, len(p.Names))
	for i, n := range p.Names {
		index[n] = i
	}
	s := &solver{p: p, o: o, name: make([]int, len(p.Func)), uses: make([]int, len(p.Func)),
		members: make([][]int, len(p.Avoid)), byFunc: make([][]int32, len(p.Avoid))}
	for v, f := range p.Func {
		s.name[v] = index[p.Start[v]]
		s.members[f] = append(s.members[f], v)
	}
	for _, t := range p.Tokens {
		if t.Var >= 0 {
			s.uses[t.Var]++
		}
	}
	s.findWindows()
	if o.Reach == 0 {
		s.first = make([]int32, len(s.shapes))
		for i, ws := range s.shapes {
			s.first[i] = int32(len(s.tally))
			s.tally = append(s.tally, make([]slotCount, len(s.windows[ws[0]].vars))...)
		}
		for i := range s.windows {
			s.count(&s.windows[i], 1)
		}
	}
	return s
}

// findWindows gathers windows whose shape occurs at least twice.
func (s *solver) findWindows() {
	toks := s.p.Tokens
	text := map[string]uint64{}
	ids := make([]uint64, len(toks))
	pos := make([]int32, len(toks)+1)
	for i, t := range toks {
		size := 1 // count each variable as one byte
		if t.Var < 0 {
			id, ok := text[t.Text]
			if !ok {
				id = uint64(len(text))
				text[t.Text] = id
			}
			ids[i], size = id, len(t.Text)
		}
		pos[i+1] = pos[i] + int32(size)
	}
	for _, n := range s.o.Windows {
		var found []window
		var hashes []uint64
		seen := map[uint64]int{}
		for i := 0; i+n <= len(toks); i++ {
			var vars []int32
			h := uint64(n)
			for j := i; j < i+n; j++ {
				v := toks[j].Var
				if v < 0 {
					h = mix(h, ids[j])
					continue
				}
				slot := slices.Index(vars, int32(v))
				if slot < 0 {
					slot = len(vars)
					vars = append(vars, int32(v))
				}
				h = mix(h, 1_000_000_007+uint64(slot))
			}
			if len(vars) == 0 {
				continue
			}
			seen[h]++
			hashes = append(hashes, h)
			found = append(found, window{pos: pos[i], vars: vars})
		}
		ids := map[uint64]int32{}
		for i, w := range found {
			h := hashes[i]
			if seen[h] < 2 {
				continue
			}
			id, ok := ids[h]
			if !ok {
				id = int32(len(s.shapes))
				ids[h] = id
				s.shapes = append(s.shapes, nil)
			}
			w.shape, w.index = id, int32(len(s.shapes[id]))
			me := int32(len(s.windows))
			s.shapes[id] = append(s.shapes[id], me)
			s.windows = append(s.windows, w)
			for k, v := range w.vars {
				f := s.p.Func[v]
				if !slices.ContainsFunc(w.vars[:k], func(u int32) bool { return s.p.Func[u] == f }) {
					s.byFunc[f] = append(s.byFunc[f], me)
				}
			}
		}
	}
}

// renameFunc jointly chooses names for function f while holding other
// functions' current names fixed. It reports whether anything changed.
func (s *solver) renameFunc(f int) bool {
	vars := s.members[f]
	votes := make([][]float64, len(vars))
	row := make(map[int32][]float64, len(vars))
	for i, v := range vars {
		votes[i] = make([]float64, len(s.p.Names))
		row[int32(v)] = votes[i]
	}
	weight := func(n int) float64 { return 1 + s.o.Common*math.Log2(float64(n)) }

	if s.o.Reach == 0 {
		// Exclude f's windows so a function cannot vote for itself.
		for _, i := range s.byFunc[f] {
			s.count(&s.windows[i], -1)
		}
		for _, i := range s.byFunc[f] {
			w := &s.windows[i]
			for k, v := range w.vars {
				if r := row[v]; r != nil {
					for _, c := range s.tally[int(s.first[w.shape])+k] {
						r[c.name] += weight(c.n)
					}
				}
			}
		}
	} else {
		own := make(map[int32]bool, len(s.byFunc[f]))
		for _, i := range s.byFunc[f] {
			own[i] = true
		}
		count := make([]int, len(s.p.Names))
		var touched []int
		for _, i := range s.byFunc[f] {
			w := &s.windows[i]
			same := s.shapes[w.shape]
			lo, hi := int(w.index), int(w.index)
			for lo > 0 && int(w.pos-s.windows[same[lo-1]].pos) <= s.o.Reach {
				lo--
			}
			for hi+1 < len(same) && int(s.windows[same[hi+1]].pos-w.pos) <= s.o.Reach {
				hi++
			}
			for k, v := range w.vars {
				r := row[v]
				if r == nil {
					continue
				}
				touched = touched[:0]
				for _, j := range same[lo : hi+1] {
					if own[j] {
						continue
					}
					n := s.name[s.windows[j].vars[k]]
					if count[n] == 0 {
						touched = append(touched, n)
					}
					count[n]++
				}
				for _, n := range touched {
					r[n] += weight(count[n])
					count[n] = 0
				}
			}
		}
	}

	for i, v := range vars {
		votes[i][s.name[v]] += 1e-3 // break ties in favor of the current name
		for n, text := range s.p.Names {
			votes[i][n] -= s.o.Length * float64(s.uses[v]) * float64(utf8.RuneCountInString(text)-1)
			if s.p.Avoid[f][text] {
				votes[i][n] = -1e12
			}
		}
	}
	changed := false
	for i, n := range assign(votes) {
		if s.name[vars[i]] != n {
			s.name[vars[i]], changed = n, true
		}
	}
	if s.o.Reach == 0 {
		for _, i := range s.byFunc[f] {
			s.count(&s.windows[i], 1)
		}
	}
	return changed
}

// slotCount records how often each name occupies a slot for a shape.
type slotCount []struct{ name, n int }

func (s *solver) count(w *window, d int) {
	for k, v := range w.vars {
		c := &s.tally[int(s.first[w.shape])+k]
		name := s.name[v]
		i := slices.IndexFunc(*c, func(e struct{ name, n int }) bool { return e.name == name })
		if i < 0 {
			*c = append(*c, struct{ name, n int }{name, d})
			continue
		}
		(*c)[i].n += d
		if (*c)[i].n == 0 {
			last := len(*c) - 1
			(*c)[i] = (*c)[last]
			*c = (*c)[:last]
		}
	}
}

func mix(h, x uint64) uint64 {
	h ^= x + 0x9e3779b97f4a7c15 + h<<6 + h>>2
	h *= 0xff51afd7ed558ccd
	return h ^ h>>32
}
