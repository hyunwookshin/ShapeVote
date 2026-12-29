package shapes

import "testing"

func Test(t *testing.T) {
	path := []Point{{0, 0}, {3, 4}, {3, 5}}
	if n := Length(path); n != 6 {
		t.Error(n)
	}
	if n := Longest(2, path); n != 5 {
		t.Error(n)
	}
	if n := Near(Point{3, 3}, 2, path); n != 2 {
		t.Error(n)
	}
}
