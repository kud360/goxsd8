package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// readmeTranscriptPrompt opens a README.md transcript line: the command after
// it is run, and the lines after it are what the run prints.
const readmeTranscriptPrompt = "$ goxsd8 "

// readmeCommandPrefix opens a README.md command line, one shown with no prompt
// and no output.
const readmeCommandPrefix = "goxsd8 "

// readmeExitCode matches the "exit N" a README.md command line's comment
// carries.
var readmeExitCode = regexp.MustCompile(`\bexit (\d+)`)

// readmeFence is the body of one sh fence of README.md: lines[k] is
// README.md's line start+k.
type readmeFence struct {
	start int
	lines []string
}

// readmeShFences returns README.md's sh fences, src being its text, in
// document order: each holds the lines after a line "```sh" up to the next
// line "```", or to the end of src when none follows.
func readmeShFences(src string) []readmeFence {
	var fences []readmeFence
	lines := strings.Split(src, "\n")
	for i := 0; i < len(lines); i++ {
		if lines[i] != "```sh" {
			continue
		}
		j := i + 1
		for j < len(lines) && lines[j] != "```" {
			j++
		}
		fences = append(fences, readmeFence{start: i + 2, lines: lines[i+1 : j]})
		i = j
	}
	return fences
}

// TestReadmeTranscripts holds every `$ goxsd8 …` transcript in README.md's sh
// fences to what run prints for it (#3784). A transcript is a fence line
// opening "$ goxsd8 " and ending in a "# exit N" comment, and the lines after
// it up to the next line opening "$ " or the fence's end; it holds the
// command's exit code to N and its stdout's lines followed by its stderr's to
// those lines. Each command runs from testdata/readme, which holds a committed
// copy of every file a transcript names, the files README's heredocs write
// into a fresh directory included; README's other goxsd8 lines open with no
// "$ " and show no output, and TestReadmeCommands runs them.
func TestReadmeTranscripts(t *testing.T) {
	src, err := os.ReadFile(filepath.Join("..", "..", "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(filepath.Join("..", "..", "testdata", "readme"))
	ran := 0
	for _, f := range readmeShFences(string(src)) {
		for i := 0; i < len(f.lines); i++ {
			rest, ok := strings.CutPrefix(f.lines[i], readmeTranscriptPrompt)
			if !ok {
				continue
			}
			command, comment, ok := strings.Cut(rest, "# exit ")
			if !ok {
				t.Errorf("README.md:%d: transcript %q carries no \"# exit N\" comment", f.start+i, f.lines[i])
				continue
			}
			wantCode, err := strconv.Atoi(strings.TrimSpace(comment))
			if err != nil {
				t.Errorf("README.md:%d: transcript %q: exit code: %v", f.start+i, f.lines[i], err)
				continue
			}
			var want strings.Builder
			j := i + 1
			for j < len(f.lines) && !strings.HasPrefix(f.lines[j], "$ ") {
				want.WriteString(f.lines[j] + "\n")
				j++
			}
			args := strings.Fields(command)
			var stdout, stderr bytes.Buffer
			code := run(args, &stdout, &stderr)
			ran++
			if code != wantCode {
				t.Errorf("README.md:%d: goxsd8 %s exits %d, and README shows %d", f.start+i, strings.Join(args, " "), code, wantCode)
			}
			if got := stdout.String() + stderr.String(); got != want.String() {
				t.Errorf("README.md:%d-%d: goxsd8 %s prints, stdout then stderr:\n%s\nand README shows:\n%s", f.start+i, f.start+j-1, strings.Join(args, " "), got, want.String())
			}
			i = j - 1
		}
	}
	if ran == 0 {
		t.Errorf("README.md shows no %q transcript in an sh fence to run", strings.TrimSpace(readmeTranscriptPrompt))
	}
}

// readmeCommand is one README.md command line: at locates it as
// "README.md:first-last", and run's exit code for args is to be exit.
type readmeCommand struct {
	at   string
	args []string
	exit int
}

// readmeCommands returns the command lines of fences, in order, and an error
// for each one whose comment does not carry exactly one "exit N". A command
// line is a fence line opening "goxsd8 ", with no "$ " prompt, joined with the
// next line while it ends in " \", and then with the line after it when that
// line's first non-blank character is "#". Its words after "goxsd8" and before
// the first word opening "#" are its args, and the rest is its comment, which
// carries its "exit N" wherever it sits and whatever text follows N.
func readmeCommands(fences []readmeFence) ([]readmeCommand, []error) {
	var cmds []readmeCommand
	var errs []error
	for _, f := range fences {
		for i := 0; i < len(f.lines); i++ {
			if !strings.HasPrefix(f.lines[i], readmeCommandPrefix) {
				continue
			}
			first := i
			joined := f.lines[i]
			for strings.HasSuffix(joined, " \\") && i+1 < len(f.lines) {
				i++
				joined = strings.TrimSuffix(joined, "\\") + f.lines[i]
			}
			if i+1 < len(f.lines) && strings.HasPrefix(strings.TrimSpace(f.lines[i+1]), "#") {
				i++
				joined += " " + f.lines[i]
			}
			at := fmt.Sprintf("README.md:%d-%d", f.start+first, f.start+i)
			words := strings.Fields(joined)
			k := slices.IndexFunc(words, func(w string) bool { return strings.HasPrefix(w, "#") })
			if k < 0 {
				k = len(words)
			}
			codes := readmeExitCode.FindAllStringSubmatch(strings.Join(words[k:], " "), -1)
			if len(codes) != 1 {
				errs = append(errs, fmt.Errorf("%s: command line %q carries %d \"exit N\" in its comment, want 1", at, joined, len(codes)))
				continue
			}
			exit, err := strconv.Atoi(codes[0][1])
			if err != nil {
				errs = append(errs, fmt.Errorf("%s: command line %q: exit code: %w", at, joined, err))
				continue
			}
			cmds = append(cmds, readmeCommand{at: at, args: words[1:k], exit: exit})
		}
	}
	return cmds, errs
}

// TestReadmeCommands holds each goxsd8 command line in README.md's sh fences,
// as readmeCommands reads them, to the exit code its comment states (#4443):
// it fails when run's exit code differs, when a command line's comment carries
// other than one "exit N", and when no command line is run. Each command runs
// from its own copy of testdata/readme under a temporary directory holding a
// copy of the checkout's go.mod, as TestReadmeSharedDocument's does, so every
// gen -out lies in the module it does in the checkout and gen writes outside
// the checkout.
func TestReadmeCommands(t *testing.T) {
	src, err := os.ReadFile(filepath.Join("..", "..", "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	gomod, err := os.ReadFile(filepath.Join("..", "..", "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	fixtures, err := filepath.Abs(filepath.Join("..", "..", "testdata", "readme"))
	if err != nil {
		t.Fatal(err)
	}
	cmds, errs := readmeCommands(readmeShFences(string(src)))
	for _, err := range errs {
		t.Error(err)
	}
	for _, c := range cmds {
		root := t.TempDir()
		if err := os.WriteFile(filepath.Join(root, "go.mod"), gomod, 0o644); err != nil {
			t.Fatal(err)
		}
		dir := filepath.Join(root, "testdata", "readme")
		if err := os.CopyFS(dir, os.DirFS(fixtures)); err != nil {
			t.Fatal(err)
		}
		t.Chdir(dir)
		var stdout, stderr bytes.Buffer
		code := run(c.args, &stdout, &stderr)
		t.Logf("%s: goxsd8 %s exits %d", c.at, strings.Join(c.args, " "), code)
		if code != c.exit {
			t.Errorf("%s: goxsd8 %s exits %d, and README shows %d; stdout:\n%s\nstderr:\n%s", c.at, strings.Join(c.args, " "), code, c.exit, stdout.String(), stderr.String())
		}
	}
	if len(cmds) == 0 {
		t.Errorf("README.md shows no %q command line in an sh fence to run", strings.TrimSpace(readmeCommandPrefix))
	}
}

// readmeGenerateDirective opens the //go:generate line of README.md's go
// generate recipe.
const readmeGenerateDirective = "//go:generate goxsd8 "

// TestReadmeRecipe runs README.md's go generate recipe in a module other than
// goxsd8's (#4394): the one line opening readmeGenerateDirective, its words
// after "goxsd8" run from the root of a module example.com/consumer, at the
// go version of the checkout's go.mod, that holds testdata/readme/order.xsd
// at the recipe's schemas/order.xsd. It fails unless gen exits 0 and writes
// xsd_fast_gen.go in the -out, unless go build of the -out then fails naming a
// goxsd8 package no required module provides, and unless it builds once
// go.mod requires goxsd8, resolved to this checkout by a replace directive in
// place of README's go get line. The go command runs with GOPROXY=off,
// GOFLAGS empty and GOWORK=off, so it reaches no network and reads no
// workspace.
func TestReadmeRecipe(t *testing.T) {
	src, err := os.ReadFile(filepath.Join("..", "..", "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	var directives [][]string
	for line := range strings.Lines(string(src)) {
		if rest, ok := strings.CutPrefix(line, readmeGenerateDirective); ok {
			directives = append(directives, strings.Fields(rest))
		}
	}
	if len(directives) != 1 {
		t.Fatalf("README.md holds %d lines opening %q, want 1", len(directives), readmeGenerateDirective)
	}
	args := directives[0]
	k := slices.Index(args, "-out")
	if k < 0 || k+1 == len(args) {
		t.Fatalf("README.md's directive %q names no -out", args)
	}
	out := args[k+1]
	checkout, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	gomod, err := os.ReadFile(filepath.Join(checkout, "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	var version string
	for line := range strings.Lines(string(gomod)) {
		if v, ok := strings.CutPrefix(line, "go "); ok {
			version = strings.TrimSpace(v)
		}
	}
	schema, err := os.ReadFile(filepath.Join(checkout, "testdata", "readme", "order.xsd"))
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "schemas"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "schemas", "order.xsd"), schema, 0o644); err != nil {
		t.Fatal(err)
	}
	module := "module example.com/consumer\n\ngo " + version + "\n"
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte(module), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(root)
	var stdout, stderr bytes.Buffer
	if code := run(args, &stdout, &stderr); code != exitOK {
		t.Fatalf("goxsd8 %s exits %d, want %d; stderr:\n%s", strings.Join(args, " "), code, exitOK, stderr.String())
	}
	if _, err := os.Stat(filepath.Join(out, "xsd_fast_gen.go")); err != nil {
		t.Fatalf("goxsd8 %s writes no xsd_fast_gen.go: %v", strings.Join(args, " "), err)
	}
	build := func() ([]byte, error) {
		cmd := exec.Command("go", "build", "./"+filepath.ToSlash(filepath.Clean(out)))
		cmd.Env = append(os.Environ(), "GOPROXY=off", "GOFLAGS=", "GOWORK=off")
		return cmd.CombinedOutput()
	}
	missing := "no required module provides package github.com/kud360/goxsd8/"
	if got, err := build(); err == nil || !strings.Contains(string(got), missing) {
		t.Errorf("go build of %s with no require = %v, want it to fail with %q:\n%s", out, err, missing, got)
	}
	module += "\nrequire github.com/kud360/goxsd8 v0.0.0\n\nreplace github.com/kud360/goxsd8 => " + checkout + "\n"
	if err := os.WriteFile("go.mod", []byte(module), 0o644); err != nil {
		t.Fatal(err)
	}
	if got, err := build(); err != nil {
		t.Errorf("go build of %s requiring goxsd8: %v:\n%s", out, err, got)
	}
}

// TestReadmeShFences pins readmeShFences' fences and line numbers: an empty
// fence, a fence the text's end closes, and a fence of another language left
// out.
func TestReadmeShFences(t *testing.T) {
	src := "x\n```sh\na\n```\n```go\nb\n```\n```sh\n```\n```sh\nc\nd"
	want := []readmeFence{{3, []string{"a"}}, {9, []string{}}, {11, []string{"c", "d"}}}
	if got := readmeShFences(src); !reflect.DeepEqual(got, want) {
		t.Errorf("readmeShFences = %+v, want %+v", got, want)
	}
}

// TestReadmeCommandsRead pins how readmeCommands reads a fence: the " \" and
// comment-line joins, each at a fence's end too, an "exit N" anywhere in the
// comment and followed by any text, a transcript line left alone, and an
// error for a comment carrying no "exit N" or two.
func TestReadmeCommandsRead(t *testing.T) {
	fence := readmeFence{start: 10, lines: []string{
		"goxsd8 a x # one; exit 0 (codes)",
		"goxsd8 b \\",
		"    y # exit 3",
		"goxsd8 c z",
		"   # see above, exit 1",
		"$ goxsd8 d # exit 9",
		"goxsd8 e # reexit 5; exit 2",
		"goxsd8 f",
		"goxsd8 g # exit 1, not exit 2",
		"goxsd8 h \\",
	}}
	last := readmeFence{start: 30, lines: []string{"goxsd8 i \\", "  j", "# exit 4"}}
	cmds, errs := readmeCommands([]readmeFence{fence, last})
	want := []readmeCommand{
		{"README.md:10-10", []string{"a", "x"}, 0},
		{"README.md:11-12", []string{"b", "y"}, 3},
		{"README.md:13-14", []string{"c", "z"}, 1},
		{"README.md:16-16", []string{"e"}, 2},
		{"README.md:30-32", []string{"i", "j"}, 4},
	}
	if !reflect.DeepEqual(cmds, want) {
		t.Errorf("readmeCommands = %+v, want %+v", cmds, want)
	}
	wantErrs := []string{
		`README.md:17-17: command line "goxsd8 f" carries 0 "exit N" in its comment, want 1`,
		`README.md:18-18: command line "goxsd8 g # exit 1, not exit 2" carries 2 "exit N" in its comment, want 1`,
		`README.md:19-19: command line "goxsd8 h \\" carries 0 "exit N" in its comment, want 1`,
	}
	var got []string
	for _, err := range errs {
		got = append(got, err.Error())
	}
	if !slices.Equal(got, wantErrs) {
		t.Errorf("readmeCommands errors = %q, want %q", got, wantErrs)
	}
}
