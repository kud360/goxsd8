// This file enforces STYLE P5 module-wide: no Go string, rune or comment token,
// and no byte of a Markdown file in P5's scope, carries a raw invisible or
// non-ASCII whitespace character, because a raw U+00A0 reads as a plain space
// to every reviewer (#4317, #4353, #4419). Test rows feed checkInvisibleRunes
// and markdownInvisibleRunes in-memory sources whose offending bytes this file
// spells as escapes, so the module scan covers this file too.
package goxsd8_test

import (
	"fmt"
	"go/scanner"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"unicode"
)

// invisibleRuneSite is one raw invisible character inside a token: where it
// sits, which code point it is, and the token kind that holds it.
type invisibleRuneSite struct {
	pos  token.Position
	r    rune
	kind token.Token
}

// String names the site and the spelling that replaces the raw character: a Go
// escape inside a literal, the `U+XXXX` name inside a comment, which cannot
// hold an escape.
func (s invisibleRuneSite) String() string {
	fix := fmt.Sprintf(`\u%04x`, s.r)
	switch {
	case s.kind == token.COMMENT:
		fix = fmt.Sprintf("U+%04X", s.r)
	case s.r > 0xFFFF:
		fix = fmt.Sprintf(`\U%08x`, s.r)
	}
	return fmt.Sprintf("%s: raw U+%04X in %s token; spell it %s", s.pos, s.r, s.kind, fix)
}

// isInvisibleRune reports whether STYLE P5 forbids r raw.
func isInvisibleRune(r rune) bool {
	if r == ' ' {
		return false
	}
	return r == '\u0085' || unicode.In(r, unicode.Zs, unicode.Zl, unicode.Zp, unicode.Cf)
}

// checkInvisibleRunes scans src, named name in positions, with go/scanner and
// returns every forbidden character in a STRING, CHAR or COMMENT token's source
// text, in source order. It reads the token's source spelling, never its
// unquoted value, so an escape such as `\u00a0` passes.
func checkInvisibleRunes(name string, src []byte) ([]invisibleRuneSite, error) {
	fset := token.NewFileSet()
	file := fset.AddFile(name, fset.Base(), len(src))
	var errs scanner.ErrorList
	var s scanner.Scanner
	s.Init(file, src, func(pos token.Position, msg string) { errs.Add(pos, msg) }, scanner.ScanComments)
	var out []invisibleRuneSite
	for {
		pos, tok, lit := s.Scan()
		if tok == token.EOF {
			break
		}
		if tok != token.STRING && tok != token.CHAR && tok != token.COMMENT {
			continue
		}
		for i, r := range lit {
			if !isInvisibleRune(r) {
				continue
			}
			out = append(out, invisibleRuneSite{pos: file.Position(pos + token.Pos(i)), r: r, kind: tok})
		}
	}
	return out, errs.Err()
}

// TestNoInvisibleRunesInGoSources scans every .go file goSourceFiles yields —
// the module outside dot directories and testdata trees, this file included —
// and fails on each raw character STYLE P5 forbids.
func TestNoInvisibleRunesInGoSources(t *testing.T) {
	root := moduleRootDir(t)
	files := goSourceFiles(t, root)
	if len(files) < minGoFilesScanned {
		t.Fatalf("scanned %d .go files under %s, expected at least %d — the walk is not "+
			"reaching the module", len(files), root, minGoFilesScanned)
	}
	for _, rel := range files {
		src, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatalf("reading %s: %v", rel, err)
		}
		sites, err := checkInvisibleRunes(rel, src)
		if err != nil {
			t.Errorf("scanning %s: %v", rel, err)
		}
		for _, site := range sites {
			t.Error(site)
		}
	}
}

// TestCheckInvisibleRunes pins checkInvisibleRunes on in-memory sources. Each
// want is the whole report, so a row fails on a wrong position, code point,
// token kind or spelling as well as on a missed or extra site.
func TestCheckInvisibleRunes(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want []string
	}{
		{
			name: "raw U+00A0 in an interpreted string",
			src:  "package p\n\nvar s = \"\u00a0true\"\n",
			want: []string{`row.go:3:10: raw U+00A0 in STRING token; spell it \u00a0`},
		},
		{
			name: "escaped U+00A0 in an interpreted string",
			src:  "package p\n\nvar s = \"\\u00a0true\"\n",
		},
		{
			name: "raw U+2028 in a raw string",
			src:  "package p\n\nvar s = `a\u2028b`\n",
			want: []string{`row.go:3:11: raw U+2028 in STRING token; spell it \u2028`},
		},
		{
			name: "raw U+1680 in a rune literal",
			src:  "package p\n\nvar r = '\u1680'\n",
			want: []string{`row.go:3:10: raw U+1680 in CHAR token; spell it \u1680`},
		},
		{
			name: "raw U+0085 in a string",
			src:  "package p\n\nvar s = \"a\u0085\"\n",
			want: []string{`row.go:3:11: raw U+0085 in STRING token; spell it \u0085`},
		},
		{
			name: "raw U+E0001 (Cf, astral) in a string",
			src:  "package p\n\nvar s = \"\U000e0001\"\n",
			want: []string{`row.go:3:10: raw U+E0001 in STRING token; spell it \U000e0001`},
		},
		{
			name: "raw U+00A0 in a comment",
			src:  "package p\n\n// a\u00a0b\nvar s = 1\n",
			want: []string{`row.go:3:5: raw U+00A0 in COMMENT token; spell it U+00A0`},
		},
		{
			name: "comment naming U+00A0",
			src:  "package p\n\n// a U+00A0 b\nvar s = 1\n",
		},
		{
			name: "U+0020 and tab in a string",
			src:  "package p\n\nvar s = \" \\t \t\"\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sites, err := checkInvisibleRunes("row.go", []byte(tt.src))
			if err != nil {
				t.Fatalf("scanning: %v", err)
			}
			got := make([]string, 0, len(sites))
			for _, s := range sites {
				got = append(got, s.String())
			}
			if strings.Join(got, "\n") != strings.Join(tt.want, "\n") {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

// markdownFiles returns, slash-separated, relative to root and in lexical
// order, every .md file STYLE P5 scopes in: all of root outside testdata
// trees, docs/specs/md (generated from the pristine spec HTML, whose U+00A0
// are the W3C's) and .claude/worktrees (other checkouts, each its own tree).
// Unlike goSourceFiles it enters every other dot directory, so .claude/agents
// and .claude/commands are scanned.
func markdownFiles(t *testing.T, root string) []string {
	t.Helper()
	var out []string
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			if path != root && (d.Name() == "testdata" || rel == "docs/specs/md" || rel == ".claude/worktrees") {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(rel, ".md") {
			out = append(out, rel)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walking %s: %v", root, err)
	}
	return out
}

// markdownInvisibleRunes returns one report per character of src that
// isInvisibleRune admits, in source order, each opening `name:line:column:`.
// Every byte is scanned: Markdown has no token a raw character is admitted in,
// so no tokenizer runs. Lines are counted at '\n' alone, and the column is the
// 1-based byte offset within the line, the convention token.Position gives
// TestNoInvisibleRunesInGoSources's reports.
func markdownInvisibleRunes(name string, src []byte) []string {
	var out []string
	line, lineStart := 1, 0
	for i, r := range string(src) {
		if r == '\n' {
			line, lineStart = line+1, i+1
			continue
		}
		if !isInvisibleRune(r) {
			continue
		}
		pos := token.Position{Filename: name, Line: line, Column: i - lineStart + 1}
		out = append(out, fmt.Sprintf("%s: raw U+%04X; spell it U+%04X, or its Go escape inside a code span", pos, r, r))
	}
	return out
}

// scanMarkdownFiles reads each of files, relative to root, and returns every
// markdownInvisibleRunes report across them in the order given.
func scanMarkdownFiles(t *testing.T, root string, files []string) []string {
	t.Helper()
	var out []string
	for _, rel := range files {
		src, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatalf("reading %s: %v", rel, err)
		}
		out = append(out, markdownInvisibleRunes(rel, src)...)
	}
	return out
}

// TestNoInvisibleRunesInMarkdown scans every .md file markdownFiles yields from
// the module root and fails on each raw character STYLE P5 forbids.
func TestNoInvisibleRunesInMarkdown(t *testing.T) {
	root := moduleRootDir(t)
	files := markdownFiles(t, root)
	for _, want := range []string{"CLAUDE.md", "docs/STYLE.md", ".claude/agents/mason.md"} {
		if !slices.Contains(files, want) {
			t.Fatalf("the walk of %s did not reach %s — it is not reaching the module", root, want)
		}
	}
	for _, report := range scanMarkdownFiles(t, root, files) {
		t.Error(report)
	}
}

// TestMarkdownInvisibleRunes pins markdownFiles and markdownInvisibleRunes on
// fixture trees, one temporary root per row. Each want is the whole report
// across the tree, so a row fails on a wrong path, position or code point as
// well as on a missed or extra site.
func TestMarkdownInvisibleRunes(t *testing.T) {
	tests := []struct {
		name  string
		files map[string]string
		want  []string
	}{
		{
			name:  "docs/specs/md is not scanned",
			files: map[string]string{"docs/specs/md/x.md": "a\u00a0b\n"},
		},
		{
			name:  "a nested .claude/worktrees checkout is not walked",
			files: map[string]string{".claude/worktrees/w/docs/x.md": "a\u00a0b\n"},
		},
		{
			name:  ".claude/agents is walked",
			files: map[string]string{".claude/agents/x.md": "a\u00a0b\n"},
			want:  []string{`.claude/agents/x.md:1:2: raw U+00A0; spell it U+00A0, or its Go escape inside a code span`},
		},
		{
			name:  "testdata trees are not scanned",
			files: map[string]string{"testdata/x.md": "a\u00a0b\n", "p/testdata/y.md": "a\u00a0b\n"},
		},
		{
			name:  "a file not ending .md is not scanned",
			files: map[string]string{"x.txt": "a\u00a0b\n"},
		},
		{
			name:  "U+0020, tab and newline pass",
			files: map[string]string{"x.md": "a b\tc\n\n d\n"},
		},
		{
			name:  "escapes and U+XXXX names pass",
			files: map[string]string{"x.md": "`a/\\u00a0b` names U+00A0\n"},
		},
		{
			name:  "columns count bytes and lines count newlines alone",
			files: map[string]string{"x.md": "\u00e9\u00a0\n\u2028x\u0085\nab\U000e0001\n"},
			want: []string{
				`x.md:1:3: raw U+00A0; spell it U+00A0, or its Go escape inside a code span`,
				`x.md:2:1: raw U+2028; spell it U+2028, or its Go escape inside a code span`,
				`x.md:2:5: raw U+0085; spell it U+0085, or its Go escape inside a code span`,
				`x.md:3:3: raw U+E0001; spell it U+E0001, or its Go escape inside a code span`,
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := t.TempDir()
			for rel, body := range tt.files {
				path := filepath.Join(root, filepath.FromSlash(rel))
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					t.Fatalf("creating %s: %v", rel, err)
				}
				if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
					t.Fatalf("writing %s: %v", rel, err)
				}
			}
			got := scanMarkdownFiles(t, root, markdownFiles(t, root))
			if strings.Join(got, "\n") != strings.Join(tt.want, "\n") {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}
