// SPDX-License-Identifier: MIT

package gosrc

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"shapevote/vote"
)

const tricky = `//go:build !never

// Package tricky collects cases that are easy to get wrong.
package tricky

import (
	"fmt"
	_ "unsafe" // for go:linkname
)

//go:linkname clock runtime.nanotime
func clock() int64

type box[T any] struct{ value T }

func (b *box[T]) set(value T) { b.value = value }

func Kind(x any) string {
	switch y := x.(type) {
	case int:
		y++
		return fmt.Sprint("int", y)
	case string:
		return "string" + y
	}
	return "other"
}

func Shadow(fmt int) (out int) {
	type inner struct{ count int }
	type outer struct{ inner }
	o := outer{inner{count: fmt}}
	count := o.inner.count
	{
		count := count + 1
		out += count
	}
loop:
	for i := range 3 {
		for {
			if i == 1 {
				continue loop
			}
			break
		}
		out += i - -count
	}
	return out + 1. /*comment*/ / 1
}

func Closure(n int) int {
	const step = 2
	add := func(m int) int { n += m * step; return n }
	add(1)
	b := &box[int]{}
	b.set(add(1))
	return b.value & ^1
}

//go:noinline
func Now() bool { return clock() > 0 }
`

const trickyTest = `package tricky

import "testing"

func Test(t *testing.T) {
	if s := Kind(1) + Kind("a") + Kind(nil); s != "int 2stringaother" && s != "int2stringaother" {
		t.Error(s)
	}
	if n := Shadow(4); n != 16 {
		t.Error(n)
	}
	if n := Closure(3); n != 6 {
		t.Error(n)
	}
	if !Now() || clock() == 0 {
		t.Error("no clock")
	}
}
`

func TestTricky(t *testing.T) {
	dir := t.TempDir()
	for name, text := range map[string]string{"go.mod": "module tricky\n\ngo 1.25\n", "tricky.go": tricky, "tricky_test.go": trickyTest} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o666); err != nil {
			t.Fatal(err)
		}
	}
	for _, private := range []bool{false, true} {
		p, err := Load(dir, Options{Private: private})
		if err != nil {
			t.Fatal(err)
		}
		problem := p.Problem()
		passes := vote.Run(problem, vote.Defaults())
		for _, names := range append(passes, problem.Start, p.Original) {
			if err := p.Check(names); err != nil {
				t.Fatal(err)
			}
		}
		text := p.Text(passes[len(passes)-1])
		for _, keep := range []string{"//go:build !never\n\n", "\n//go:linkname clock runtime.nanotime\n", "\n//go:noinline\nfunc Now"} {
			if !strings.Contains("\n"+text, keep) {
				t.Errorf("private=%v: %q is missing from\n%s", private, keep, text)
			}
		}
		if strings.Contains(text, "comment") {
			t.Error("a comment was kept")
		}
	}
}

// TestCheck makes sure a name clash is caught, not just compile errors.
func TestCheck(t *testing.T) {
	dir := t.TempDir()
	src := "package p\n\nfunc F(a int) int {\n\tb := a\n\t{\n\t\tc := 1\n\t\tb += a + c\n\t}\n\treturn b\n}\n"
	for name, text := range map[string]string{"go.mod": "module p\n", "p.go": src} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o666); err != nil {
			t.Fatal(err)
		}
	}
	p, err := Load(dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Check([]string{"A", "B", "C"}); err != nil {
		t.Error(err)
	}
	if err := p.Check([]string{"A", "B", "A"}); err == nil {
		t.Error("c took a's name, and Check did not notice")
	}
}
