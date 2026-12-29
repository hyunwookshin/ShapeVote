// SPDX-License-Identifier: MIT

package main

import (
	"os"
	"path/filepath"
	"testing"
)

// TestExamples checks that examples/after is what the tool writes today.
func TestExamples(t *testing.T) {
	for _, name := range []string{"basket", "shapes", "greet"} {
		outDir := filepath.Join(t.TempDir(), name)
		if err := run(filepath.Join("examples/before", name), "brotli", outDir, false); err != nil {
			t.Fatal(err)
		}
		got, err := os.ReadFile(filepath.Join(outDir, name+".go"))
		if err != nil {
			t.Fatal(err)
		}
		want, err := os.ReadFile(filepath.Join("examples/after", name, name+".go"))
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != string(want) {
			t.Errorf("%s changed:\n%s", name, got)
		}
	}
}
