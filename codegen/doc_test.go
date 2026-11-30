package codegen

import (
	"go/doc"
	"go/doc/comment"
	"go/parser"
	"go/token"
	"os"
	"slices"
	"strings"
	"testing"
)

// TestEntryPointExcerpts pins the package doc's "# Entry point" code blocks to
// what they quote (STYLE D3): the schema block is a run of consecutive lines
// of testdata/example.xsd, and the generated block a run of consecutive lines
// of ExampleGenerate's Output, which go test pins to the file Generate writes.
func TestEntryPointExcerpts(t *testing.T) {
	src, err := os.ReadFile("testdata/example.xsd")
	if err != nil {
		t.Fatal(err)
	}
	file, err := parser.ParseFile(token.NewFileSet(), "example_test.go", nil, parser.ParseComments)
	if err != nil {
		t.Fatalf("parse example_test.go: %v", err)
	}
	examples := doc.Examples(file)
	i := slices.IndexFunc(examples, func(e *doc.Example) bool { return e.Name == "Generate" })
	if i < 0 {
		t.Fatal("example_test.go declares no ExampleGenerate")
	}
	for _, tc := range []struct {
		label, source, text string
	}{
		{"For a schema document", "testdata/example.xsd", string(src)},
		{"on it write", "ExampleGenerate's Output", examples[i].Output},
	} {
		block := packageDocBlockAfter(t, tc.label)
		code, ok := block.(*comment.Code)
		if !ok {
			t.Errorf("the block after %q is a %T, want a *comment.Code", tc.label, block)
			continue
		}
		if !quotesRun(code.Text, tc.text) {
			t.Errorf("the code block after %q is not a run of consecutive lines of %s, less their common indentation:\n%s", tc.label, tc.source, code.Text)
		}
	}
}

// quotesRun reports whether excerpt, a code block's newline-terminated text,
// equals a run of consecutive lines of text once the indentation common to
// the run's non-blank lines is removed from each, as go/doc/comment removes a
// code block's.
func quotesRun(excerpt, text string) bool {
	want := strings.Split(strings.TrimSuffix(excerpt, "\n"), "\n")
	lines := strings.Split(text, "\n")
	for start := 0; start+len(want) <= len(lines); start++ {
		run := slices.Clone(lines[start : start+len(want)])
		indent, first := "", true
		for k, line := range run {
			if strings.TrimSpace(line) == "" {
				run[k] = ""
				continue
			}
			lead := line[:len(line)-len(strings.TrimLeft(line, " \t"))]
			if first {
				indent, first = lead, false
			}
			for !strings.HasPrefix(lead, indent) {
				indent = indent[:len(indent)-1]
			}
		}
		for k := range run {
			run[k] = strings.TrimPrefix(run[k], indent)
		}
		if slices.Equal(run, want) {
			return true
		}
	}
	return false
}
