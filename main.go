// SPDX-License-Identifier: MIT

// Command shapevote minifies a Go package and chooses variable names by voting
// to make the source compress more effectively.
package main

import (
	"bytes"
	"compress/gzip"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/andybalholm/brotli"

	"shapevote/gosrc"
	"shapevote/vote"
)

func main() {
	target := flag.String("target", "brotli", "compressor to aim for: brotli or gzip")
	private := flag.Bool("private", false, "also shorten unexported names (can break code that looks them up at run time)")
	out := flag.String("o", "", "write a copy of the package directory, with the new names, to this new directory")
	flag.Usage = func() {
		fmt.Fprintf(flag.CommandLine.Output(), "usage: shapevote [flags] package-directory\n")
		flag.PrintDefaults()
	}
	flag.Parse()
	if flag.NArg() != 1 {
		flag.Usage()
		os.Exit(2)
	}
	if err := run(flag.Arg(0), *target, *out, *private); err != nil {
		fmt.Fprintln(os.Stderr, "shapevote:", err)
		os.Exit(1)
	}
}

func run(dir, target, out string, private bool) error {
	opt, size := vote.Defaults(), brotliSize
	switch target {
	case "brotli":
	case "gzip":
		opt.Reach, size = vote.GzipReach, gzipSize
	default:
		return fmt.Errorf("unknown target %q", target)
	}
	if out != "" {
		if _, err := os.Stat(out); !os.IsNotExist(err) {
			return fmt.Errorf("%s already exists", out)
		}
	}
	p, err := gosrc.Load(dir, gosrc.Options{Private: private})
	if err != nil {
		return err
	}
	problem := p.Problem()
	best, least := problem.Start, size(p.Text(problem.Start))
	first := least
	for _, names := range vote.Run(problem, opt) {
		if n := size(p.Text(names)); n < least {
			best, least = names, n
		}
	}
	if err := p.Check(best); err != nil {
		return fmt.Errorf("the renamed code is not equivalent, please report this: %w", err)
	}
	fmt.Printf("%s, bytes\n", target)
	fmt.Printf("  original source  %8d\n", size(p.Source))
	fmt.Printf("  minified         %8d\n", size(p.Text(p.Original)))
	fmt.Printf("  first-use names  %8d\n", first)
	fmt.Printf("  names by vote    %8d  (%+.1f%% vs. first-use)\n", least, 100*(float64(least)/float64(first)-1))
	if out == "" {
		return nil
	}
	files := p.Render(best)
	for name, text := range p.Tests {
		files[name] = text
	}
	return write(dir, out, files)
}

// write copies dir into out, substituting the specified files.
func write(dir, out string, files map[string]string) error {
	return filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		to := filepath.Join(out, rel)
		if d.IsDir() {
			if d.Name() == ".git" {
				return filepath.SkipDir
			}
			return os.MkdirAll(to, 0o777)
		}
		if !d.Type().IsRegular() {
			return nil
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if text, ok := files[rel]; ok {
			b = []byte(text)
		}
		return os.WriteFile(to, b, 0o666)
	})
}

func brotliSize(s string) int {
	return compressed(s, func(w io.Writer) io.WriteCloser {
		return brotli.NewWriterOptions(w, brotli.WriterOptions{Quality: 11, LGWin: 24})
	})
}

func gzipSize(s string) int {
	return compressed(s, func(w io.Writer) io.WriteCloser {
		z, _ := gzip.NewWriterLevel(w, gzip.BestCompression) // this compression level is supported
		return z
	})
}

func compressed(s string, open func(io.Writer) io.WriteCloser) int {
	var b bytes.Buffer
	w := open(&b)
	io.WriteString(w, s) // the in-memory write cannot fail
	w.Close()
	return b.Len()
}
