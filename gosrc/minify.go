// SPDX-License-Identifier: MIT

package gosrc

import (
	"fmt"
	"go/scanner"
	"go/token"
	"go/types"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"shapevote/vote"
)

// lexeme represents a Go token or a //go: comment.
type lexeme struct {
	tok    token.Token
	text   string
	offset int
}

func lex(src string) ([]lexeme, error) {
	fset := token.NewFileSet()
	file := fset.AddFile("", -1, len(src))
	var s scanner.Scanner
	var first error
	s.Init(file, []byte(src), func(pos token.Position, msg string) {
		if first == nil {
			first = fmt.Errorf("%s: %s", pos, msg)
		}
	}, scanner.ScanComments)
	var out []lexeme
	for {
		pos, tok, text := s.Scan()
		if tok == token.EOF {
			return out, first
		}
		if tok == token.COMMENT && !isDirective(text) {
			continue
		}
		if tok.IsOperator() && tok != token.SEMICOLON {
			text = tok.String()
		}
		out = append(out, lexeme{tok, text, file.Offset(pos)})
	}
}

// isDirective reports whether a comment directs the Go tools, for example
// with //go:build, //go:embed or //go:linkname. Removing one may alter program
// behavior.
func isDirective(comment string) bool { return strings.HasPrefix(comment, "//go:") }

// minify removes comments and unnecessary whitespace, and marks names for
// replacement. All other tokens remain unchanged.
func minify(src string, edits map[int]edit) ([]vote.Token, error) {
	toks, err := lex(src)
	if err != nil {
		return nil, err
	}
	var out []vote.Token
	var text strings.Builder // unchanged text since the previous variable
	last := ""               // prior token on this line, or empty at line start
	var lastTok token.Token
	flush := func() {
		for _, w := range split(text.String()) {
			out = append(out, vote.Token{Text: w, Var: -1})
		}
		text.Reset()
	}
	for i, t := range toks {
		switch {
		case t.tok == token.COMMENT:
			if last != "" {
				text.WriteString("\n")
			}
			text.WriteString(t.text + "\n")
			if strings.HasPrefix(t.text, "//go:build") {
				text.WriteString("\n")
			}
			last = ""
			continue
		case t.tok == token.SEMICOLON:
			if n := i + 1; n < len(toks) && (toks[n].tok == token.RBRACE || toks[n].tok == token.RPAREN) {
				continue
			}
			if t.text == ";" {
				text.WriteString(";")
				last, lastTok = ";", t.tok
			} else {
				text.WriteString("\n")
				last = ""
			}
			continue
		}
		if last != "" && needSpace(last, lastTok, t) {
			text.WriteString(" ")
		}
		last, lastTok = t.text, t.tok
		if e, ok := edits[t.offset]; ok && t.tok == token.IDENT {
			if e.v >= 0 {
				flush()
				out = append(out, vote.Token{Var: e.v})
				continue
			}
			t.text = e.text
		}
		text.WriteString(t.text)
	}
	flush()
	return out, nil
}

func needSpace(last string, lastTok token.Token, t lexeme) bool {
	a, _ := utf8.DecodeLastRuneInString(last)
	b, _ := utf8.DecodeRuneInString(t.text)
	switch {
	case word(a) && word(b):
		return true
	case lastTok == token.INT && b == '.', a == '/' && (b == '/' || b == '*'):
		return true
	case !word(a) && !word(b) && lastTok.IsOperator() && t.tok.IsOperator():
		// Would joining these operators produce a different operator?
		pair, err := lex(last + t.text)
		return err != nil || len(pair) < 2 || pair[0].text != last || pair[1].text != t.text
	}
	return false
}

func word(r rune) bool { return r == '_' || unicode.IsLetter(r) || unicode.IsNumber(r) }

// split separates text into words, space runs, and individual symbols.
func split(s string) []string {
	var out []string
	for s != "" {
		r, n := utf8.DecodeRuneInString(s)
		same := func(rune) bool { return false }
		if word(r) {
			same = word
		} else if r == ' ' {
			same = func(r rune) bool { return r == ' ' }
		}
		for n < len(s) {
			r, k := utf8.DecodeRuneInString(s[n:])
			if !same(r) {
				break
			}
			n += k
		}
		out = append(out, s[:n])
		s = s[n:]
	}
	return out
}

// apply applies fixed-text edits to source without minifying it.
func apply(src string, edits map[int]edit) string {
	var at []int
	for o := range edits {
		at = append(at, o)
	}
	slices.Sort(at)
	var b strings.Builder
	done := 0
	for _, o := range at {
		b.WriteString(src[done:o] + edits[o].text)
		done = o + edits[o].size
	}
	return b.String() + src[done:]
}

const (
	upper = "ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	lower = "abcdefghijklmnopqrstuvwxyz"
)

var shortNames = func() []string {
	var out []string
	for _, a := range upper + lower {
		out = append(out, string(a))
	}
	for _, a := range upper + lower {
		for _, b := range lower + upper {
			if n := string(a) + string(b); !reserved(n) {
				out = append(out, n)
			}
		}
	}
	for _, a := range upper + lower {
		for _, b := range lower + upper {
			for _, c := range lower + upper {
				if n := string(a) + string(b) + string(c); !reserved(n) {
					out = append(out, n)
				}
			}
		}
	}
	return out
}()

// ShortName returns the variable name at index i, from A, B, ..., z, Aa, Ab, ...
func ShortName(i int) string { return shortNames[i] }

// privateName returns the name at index i for an unexported item: a, b, ..., aa, ...
func privateName(i int) string {
	const rest = lower + upper + "0123456789"
	size, n := 1, len(lower)
	for i >= n {
		i -= n
		n *= len(rest)
		size++
	}
	b := make([]byte, size)
	for k := size - 1; k > 0; k-- {
		b[k] = rest[i%len(rest)]
		i /= len(rest)
	}
	b[0] = lower[i]
	return string(b)
}

func reserved(name string) bool {
	return token.IsKeyword(name) || types.Universe.Lookup(name) != nil || name == "init" || name == "main"
}
