package basket

import "testing"

func Test(t *testing.T) {
	lines := []Line{{"tea", 300, 2}, {"jam", 450, 1}}
	if n, err := Total(lines); n != 1050 || err != nil {
		t.Error(n, err)
	}
	if n, err := Discounted(10, lines); n != 945 || err != nil {
		t.Error(n, err)
	}
	if s, err := Over(400, "p", lines); s != "450p" || err != nil {
		t.Error(s, err)
	}
	if _, err := Total([]Line{{"tea", 300, -1}}); err == nil {
		t.Error("no error for a negative count")
	}
}
