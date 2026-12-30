// SPDX-License-Identifier: MIT

// Package gosrc minifies a Go package and identifies names that can be safely
// changed.
package gosrc

import (
	"fmt"
	"go/ast"
	"go/build"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"shapevote/vote"
)

// File represents a minified source file.
type File struct {
	Name   string
	Tokens []vote.Token
}

// Package represents a minified package with replaceable function-local names.
type Package struct {
	Files     []File            // non-test files, in name order
	Tests     map[string]string // test files; only changed when Options.Private is set
	Source    string            // the original non-test source, for size comparison
	Original  []string          // original name of each variable
	Func      []int             // function that owns each variable
	FuncAvoid []map[string]bool // names each function must not use

	dir string
}

// Options specifies which names Load may rename.
type Options struct {
	// Private also shortens unexported package-level names, fields, and methods.
	// This can break code that looks up its own names at runtime.
	Private bool
}

// edit replaces the identifier at a byte offset, either by a variable or by
// fixed text.
type edit struct {
	size, v int
	text    string
}

// Load reads the package in dir using the current platform's build settings.
func Load(dir string, opt Options) (*Package, error) {
	bp, err := build.ImportDir(dir, 0)
	if err != nil {
		return nil, err
	}
	if len(bp.CgoFiles) > 0 {
		return nil, fmt.Errorf("%s uses cgo, which is not supported", dir)
	}
	if opt.Private && len(bp.SFiles) > 0 {
		return nil, fmt.Errorf("%s has assembly files, so private names must be kept", dir)
	}
	p := &Package{Tests: map[string]string{}, dir: dir}
	fset, src := token.NewFileSet(), map[string]string{}
	var files, tests []*ast.File
	for i, name := range append(slices.Clone(bp.GoFiles), bp.TestGoFiles...) {
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return nil, err
		}
		f, err := parser.ParseFile(fset, name, b, parser.ParseComments|parser.SkipObjectResolution)
		if err != nil {
			return nil, err
		}
		src[name] = string(b)
		if i < len(bp.GoFiles) {
			files = append(files, f)
		} else if opt.Private {
			tests = append(tests, f)
		}
	}
	info := &types.Info{Defs: map[*ast.Ident]types.Object{}, Uses: map[*ast.Ident]types.Object{}}
	pkg, err := check(dir, bp.ImportPath, fset, append(slices.Clone(files), tests...), info)
	if err != nil {
		return nil, err
	}
	r := &renamer{Package: p, info: info, pkg: pkg, fset: fset}
	r.edits = map[string]map[int]edit{}
	if opt.Private {
		r.shortenPrivate(files, tests)
	}
	for _, f := range files {
		r.localNames(f)
	}
	var originals []string
	for _, name := range bp.GoFiles {
		toks, err := minify(src[name], r.edits[name])
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		p.Files = append(p.Files, File{name, toks})
		originals = append(originals, src[name])
	}
	p.Source = strings.Join(originals, "\n")
	for _, f := range tests {
		name := fset.Position(f.Package).Filename
		p.Tests[name] = apply(src[name], r.edits[name])
	}
	return p, nil
}

// Problem returns the renaming problem initialized with first-use names.
func (p *Package) Problem() vote.Problem {
	q := vote.Problem{Func: p.Func, Avoid: p.FuncAvoid}
	for i, f := range p.Files {
		if i > 0 {
			q.Tokens = append(q.Tokens, vote.Token{Text: "\n", Var: -1})
		}
		q.Tokens = append(q.Tokens, f.Tokens...)
	}
	// Variables are indexed by first use, assigning A to each function's first
	// variable, B to its second, and so forth.
	used, largest := make([]map[string]bool, len(p.FuncAvoid)), 0
	for v, f := range p.Func {
		if used[f] == nil {
			used[f] = map[string]bool{}
		}
		for i := 0; ; i++ {
			n := ShortName(i)
			if !used[f][n] && !p.FuncAvoid[f][n] {
				q.Start = append(q.Start, n)
				used[f][n] = true
				break
			}
		}
		largest = max(largest, len(used[f]))
		if !slices.Contains(q.Names, q.Start[v]) {
			q.Names = append(q.Names, q.Start[v])
		}
	}
	for i := range 54 + largest {
		if n := ShortName(i); !slices.Contains(q.Names, n) {
			q.Names = append(q.Names, n)
		}
	}
	return q
}

// Render returns every non-test file using the supplied variable names.
func (p *Package) Render(names []string) map[string]string {
	out := map[string]string{}
	for _, f := range p.Files {
		out[f.Name] = render(f.Tokens, names)
	}
	return out
}

// Text joins the non-test files into the source used for compressed-size reporting.
func (p *Package) Text(names []string) string {
	var parts []string
	for _, f := range p.Files {
		parts = append(parts, render(f.Tokens, names))
	}
	return strings.Join(parts, "\n")
}

func render(toks []vote.Token, names []string) string {
	var b strings.Builder
	for _, t := range toks {
		if t.Var >= 0 {
			b.WriteString(names[t.Var])
		} else {
			b.WriteString(t.Text)
		}
	}
	return b.String()
}

// Check type-checks the package with the proposed names and reports an error
// if any identifier resolves to a different entity.
func (p *Package) Check(names []string) error {
	var refs [2][]string
	for i, names := range [][]string{p.unique(), names} {
		fset := token.NewFileSet()
		var files []*ast.File
		for _, f := range p.Files {
			a, err := parser.ParseFile(fset, f.Name, render(f.Tokens, names), parser.ParseComments|parser.SkipObjectResolution)
			if err != nil {
				return err
			}
			files = append(files, a)
		}
		info := &types.Info{Defs: map[*ast.Ident]types.Object{}, Uses: map[*ast.Ident]types.Object{}}
		if _, err := check(p.dir, "p", fset, files, info); err != nil {
			return err
		}
		refs[i] = references(files, info)
	}
	if !slices.Equal(refs[0], refs[1]) {
		return fmt.Errorf("renaming changed what a name refers to")
	}
	return nil
}

// unique assigns each variable a name that cannot collide with another name.
func (p *Package) unique() []string {
	out := make([]string, len(p.Func))
	for v := range out {
		out[v] = fmt.Sprintf("shapevote_%d_", v)
	}
	return out
}

// references records what each identifier refers to, in order: the index of
// its definition or its full name when that definition is external.
func references(files []*ast.File, info *types.Info) []string {
	var ids []*ast.Ident
	def := map[types.Object]int{}
	for _, f := range files {
		ast.Inspect(f, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok {
				if o := info.Defs[id]; o != nil {
					def[o] = len(ids)
				}
				ids = append(ids, id)
			}
			return true
		})
	}
	var out []string
	for _, id := range ids {
		switch o := info.Uses[id]; {
		case o == nil:
			out = append(out, "-")
		case o.Pkg() == nil:
			out = append(out, "builtin "+o.Name())
		default:
			if i, ok := def[o]; ok {
				out = append(out, fmt.Sprint(i))
			} else if v, ok := o.(*types.Var); ok && !v.IsField() || o.Pkg().Path() == "p" {
				out = append(out, "local")
			} else {
				out = append(out, o.Pkg().Path()+"."+o.Name())
			}
		}
	}
	return out
}

func check(dir, path string, fset *token.FileSet, files []*ast.File, info *types.Info) (*types.Package, error) {
	// The source importer resolves modules relative to the current working directory.
	old, err := os.Getwd()
	if err != nil {
		return nil, err
	}
	if err := os.Chdir(dir); err != nil {
		return nil, err
	}
	defer os.Chdir(old)
	conf := types.Config{Importer: importer.ForCompiler(fset, "source", nil)}
	return conf.Check(path, fset, files, info)
}

type renamer struct {
	*Package
	info  *types.Info
	pkg   *types.Package
	fset  *token.FileSet
	edits map[string]map[int]edit
}

func (r *renamer) edit(id *ast.Ident, e edit) {
	pos := r.fset.Position(id.Pos())
	if r.edits[pos.Filename] == nil {
		r.edits[pos.Filename] = map[int]edit{}
	}
	e.size = len(id.Name)
	r.edits[pos.Filename][pos.Offset] = e
}

func (r *renamer) object(id *ast.Ident) types.Object {
	if o := r.info.Defs[id]; o != nil {
		return o
	}
	return r.info.Uses[id]
}

// local reports whether o is a function-scoped variable, constant, or label.
// Types declared locally keep their names because they may appear in output.
func (r *renamer) local(o types.Object) bool {
	if o == nil || o.Pkg() != r.pkg || o.Parent() == r.pkg.Scope() {
		return false
	}
	switch o := o.(type) {
	case *types.Var:
		return !o.IsField()
	case *types.Const, *types.Label:
		return true
	}
	return false
}

// localNames finds names that can be renamed in each function. Same-named
// variables within a function are grouped together, which is always safe.
func (r *renamer) localNames(file *ast.File) {
	for _, d := range file.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok {
			continue
		}
		var ids []*ast.Ident
		avoid := map[string]bool{}
		switched := map[*ast.Ident]bool{} // x from "switch x := y.(type)"
		ast.Inspect(fn, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.TypeSwitchStmt:
				if a, ok := n.Assign.(*ast.AssignStmt); ok {
					switched[a.Lhs[0].(*ast.Ident)] = true
				}
			case *ast.Ident:
				if n.Name == "_" {
					break
				}
				if switched[n] || r.local(r.object(n)) {
					ids = append(ids, n)
				} else {
					avoid[n.Name] = true
					if e, ok := r.edits[r.fset.Position(n.Pos()).Filename][r.fset.Position(n.Pos()).Offset]; ok {
						avoid[e.text] = true
					}
				}
			}
			return true
		})
		slices.SortFunc(ids, func(a, b *ast.Ident) int { return int(a.Pos() - b.Pos()) })
		f, number := len(r.FuncAvoid), map[string]int{}
		r.FuncAvoid = append(r.FuncAvoid, avoid)
		for _, id := range ids {
			v, ok := number[id.Name]
			if !ok {
				v = len(r.Func)
				number[id.Name] = v
				r.Func = append(r.Func, f)
				r.Original = append(r.Original, id.Name)
			}
			r.edit(id, edit{v: v})
		}
	}
}

var directiveName = regexp.MustCompile(`\w+`)

// shortenPrivate assigns short names to package-private names, starting with
// the most frequently used.
func (r *renamer) shortenPrivate(files, tests []*ast.File) {
	keep := map[string]bool{"init": true, "main": true, "_": true}
	defined, all, uses := map[string]bool{}, map[string]bool{}, map[string]int{}
	var ids []*ast.Ident
	for i, f := range append(slices.Clone(files), tests...) {
		isTest := i >= len(files)
		for _, g := range f.Comments {
			for _, c := range g.List {
				if isDirective(c.Text) { // directives such as go:linkname may refer to names
					for _, w := range directiveName.FindAllString(c.Text, -1) {
						keep[w] = true
					}
				}
			}
		}
		ast.Inspect(f, func(n ast.Node) bool {
			id, ok := n.(*ast.Ident)
			if !ok {
				return true
			}
			all[id.Name] = true
			o := r.object(id)
			if id == f.Name || o == nil || r.local(o) {
				return true
			}
			_, isImport := o.(*types.PkgName)
			if isImport || o.Pkg() != r.pkg || o.Exported() || types.Universe.Lookup(id.Name) != nil {
				keep[id.Name] = true
				return true
			}
			if _, isType := o.(*types.TypeName); isType && o.Parent() != r.pkg.Scope() {
				keep[id.Name] = true // function-local type or type parameter
			}
			if r.info.Defs[id] != nil && !isTest {
				defined[id.Name] = true
			}
			if !isTest {
				uses[id.Name]++
			}
			ids = append(ids, id)
			return true
		})
	}
	var names []string
	for n := range defined {
		if !keep[n] {
			names = append(names, n)
		}
	}
	slices.SortFunc(names, func(a, b string) int {
		if uses[a] != uses[b] {
			return uses[b] - uses[a]
		}
		return strings.Compare(a, b)
	})
	// Leave the short names free for variables.
	for i := range 120 {
		all[ShortName(i)] = true
	}
	short, next := map[string]string{}, 0
	for _, n := range names {
		for {
			s := privateName(next)
			next++
			if !all[s] && !reserved(s) {
				short[n] = s
				break
			}
		}
	}
	for _, id := range ids {
		if s := short[id.Name]; s != "" {
			r.edit(id, edit{v: -1, text: s})
		}
	}
}
