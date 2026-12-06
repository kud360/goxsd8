package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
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

// TestReadmeCommands holds each goxsd8 command line in README.md's sh fences
// to the exit code its comment states (#4443). A command line is a fence line
// opening "goxsd8 ", with no "$ " prompt, joined with the next line while it
// ends in " \", and then with the line after it when that line's first
// non-blank character is "#". Its words before the first word opening "#" are
// the command, and the rest is its comment, which carries one "exit N",
// wherever it sits and whatever text follows N; the test fails when run's exit
// code differs from N, and when no command line is run. Each command runs from
// its own copy of testdata/readme in a directory moduleTempDir makes, so every
// gen -out lies in a Go module and gen writes outside the checkout.
func TestReadmeCommands(t *testing.T) {
	src, err := os.ReadFile(filepath.Join("..", "..", "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	fixtures, err := filepath.Abs(filepath.Join("..", "..", "testdata", "readme"))
	if err != nil {
		t.Fatal(err)
	}
	ran := 0
	for _, f := range readmeShFences(string(src)) {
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
			args, comment := words[1:k], strings.Join(words[k:], " ")
			codes := readmeExitCode.FindAllStringSubmatch(comment, -1)
			if len(codes) != 1 {
				t.Errorf("%s: command line %q carries %d \"exit N\" in its comment, want 1", at, joined, len(codes))
				continue
			}
			wantCode, err := strconv.Atoi(codes[0][1])
			if err != nil {
				t.Errorf("%s: command line %q: exit code: %v", at, joined, err)
				continue
			}
			dir := filepath.Join(moduleTempDir(t), "readme")
			if err := os.CopyFS(dir, os.DirFS(fixtures)); err != nil {
				t.Fatal(err)
			}
			t.Chdir(dir)
			var stdout, stderr bytes.Buffer
			code := run(args, &stdout, &stderr)
			ran++
			t.Logf("%s: goxsd8 %s exits %d", at, strings.Join(args, " "), code)
			if code != wantCode {
				t.Errorf("%s: goxsd8 %s exits %d, and README shows %d; stdout:\n%s\nstderr:\n%s", at, strings.Join(args, " "), code, wantCode, stdout.String(), stderr.String())
			}
		}
	}
	if ran == 0 {
		t.Errorf("README.md shows no %q command line in an sh fence to run", strings.TrimSpace(readmeCommandPrefix))
	}
}
