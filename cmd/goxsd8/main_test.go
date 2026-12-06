package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"go/ast"
	"go/doc/comment"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// helpCases reach the help path: nothing on stderr, exit 0, and on stdout the
// help usage's "Implemented today" paragraph gives the row's shape: sub's part
// of usage (subcommandHelp) when the first argument names sub, and the whole
// of usage, sub empty, otherwise. The three lone spellings are the guard that
// -help stays byte-identical to usage. Everything after them pins a decision
// usage or doc.go's argument vocabulary states rather than an accident — a
// help flag before its subcommand, a help flag alongside an unrecognized one,
// -- given no end-of-options meaning by the help scan, even where it ends a
// subcommand's options, a help flag after a name outside the vocabulary
// altogether, a flag or a second name between the first argument and the help
// flag, and `parse -h`, `validate -h`, `gen -h` and `parse --help`: those
// subcommands own the flag.FlagSets in the binary, so they are the rows where
// a subcommand's own flag parsing could take a help spelling away from the
// help path. The bare invocation is not here: it is a usage error
// (dispatchCases).
var helpCases = []struct {
	args []string
	sub  string
}{
	{[]string{"-h"}, ""},
	{[]string{"-help"}, ""},
	{[]string{"--help"}, ""},
	{[]string{"validate", "-help"}, "validate"},
	{[]string{"-help", "validate"}, ""},
	{[]string{"-q", "validate", "-help"}, ""},
	{[]string{"validate", "gen", "-help"}, "validate"},
	{[]string{"-xyz", "-help"}, ""},
	{[]string{"--", "-help"}, ""},
	{[]string{"validate", "-schema", "s.xsd", "--", "-help"}, "validate"},
	{[]string{"frobnicate", "-h"}, ""},
	{[]string{"parse", "-h"}, "parse"},
	{[]string{"parse", "--help"}, "parse"},
	{[]string{"validate", "-h"}, "validate"},
	{[]string{"validate", "-schema", "testdata/order.xsd", "-h"}, "validate"},
	{[]string{"gen", "-h"}, "gen"},
	{[]string{"gen", "-schema", "testdata/order.xsd", "-out", "d", "-h"}, "gen"},
}

// helpWant is the stdout a helpCases row with sub expects.
func helpWant(sub string) string {
	if sub == "" {
		return usage
	}
	return strings.Join(subcommandHelp(sub), "")
}

// dispatchCases is the diagnosis every non-help invocation that reaches no
// subcommand earns: no argument at all, a name outside the vocabulary, a help
// request carrying a value, a flag before the subcommand that defines it, or a
// flag no subcommand follows. Each is followed on stderr by helpPointer. One
// encoding of the matrix, driven twice — through run below and through the
// built binary in TestBuiltBinaryMatrix.
//
// parse, validate and gen have no row here: all three are built, and
// parse_test.go, validate_test.go and gen_test.go are their matrices.
var dispatchCases = []struct {
	args []string
	want string
}{
	// No arguments at all, as usage's "Implemented today" paragraph states
	// (#4080).
	{nil, noArguments},
	{[]string{"frobnicate"}, `goxsd8: unknown subcommand "frobnicate"`},
	{[]string{"parsee", "a.xsd"}, `goxsd8: unknown subcommand "parsee"`},
	// Case-sensitive matching: a contract name in the wrong case is unknown,
	// not that subcommand.
	{[]string{"VALIDATE"}, `goxsd8: unknown subcommand "VALIDATE"`},
	// help is not a contract name (doc.go); version is not one either.
	{[]string{"help"}, `goxsd8: unknown subcommand "help"`},
	{[]string{"version"}, `goxsd8: unknown subcommand "version"`},
	// A flag as args[0] with no subcommand anywhere after it is no subcommand
	// at all — not an unknown one. -q is documented and -version is not, and
	// neither is a subcommand name; each is answered by its own token (#1626).
	{[]string{"-q"}, "goxsd8: no subcommand given: -q stands where one belongs, and none follows it"},
	{[]string{"-xyz"}, "goxsd8: no subcommand given: -xyz stands where one belongs, and none follows it"},
	{[]string{"-version"}, "goxsd8: no subcommand given: -version stands where one belongs, and none follows it"},
	{[]string{"--version"}, "goxsd8: no subcommand given: --version stands where one belongs, and none follows it"},
	{[]string{"-q", "frobnicate"}, "goxsd8: no subcommand given: -q stands where one belongs, and none follows it"},
	// A valued help spelling is an answer of its own (#1189): it is a usage error
	// in every position, and before a subcommand it names the three spellings
	// rather than a rewrite that fails there too. The first row expected
	// the no-subcommand answer until this landed.
	{[]string{"-help=true"}, helpNotAFlagValue},
	{[]string{"-h=1"}, helpNotAFlagValue},
	{[]string{"-help=true", "parse", "a.xsd"}, helpNotAFlagValue},
	{[]string{"-h=1", "parse", "a.xsd"}, helpNotAFlagValue},
	// A flag BEFORE a real subcommand is the one #472 settled: the common
	// flags follow the name they qualify, and the diagnosis says so instead of
	// claiming a subcommand that is right there was never given.
	{[]string{"-q", "parse", "a.xsd"}, `goxsd8: -q must follow the subcommand: goxsd8 parse -q ...`},
	{[]string{"-v", "gen", "-schema", "a.xsd"}, `goxsd8: -v must follow the subcommand: goxsd8 gen -v ...`},
	// leadingFlag's first arm (#4020); the rewrite repeats the token as typed.
	{[]string{"--q", "parse", "a.xsd"}, `goxsd8: --q must follow the subcommand: goxsd8 parse --q ...`},
	{[]string{"-q=true", "parse", "a.xsd"}, `goxsd8: -q=true must follow the subcommand: goxsd8 parse -q=true ...`},
	{[]string{"-q=maybe", "parse", "a.xsd"}, `goxsd8: -q=maybe must follow the subcommand: goxsd8 parse -q=maybe ...`},
	{[]string{"-schema", "validate", "a.xml"}, `goxsd8: -schema must follow the subcommand: goxsd8 validate -schema ...`},
	// leadingFlag's third arm (#4020).
	{[]string{"--", "parse", "a.xsd"}, `goxsd8: unknown subcommand "--"`},
	{[]string{"-", "parse", "a.xsd"}, `goxsd8: unknown subcommand "-"`},
}

// TestRunHelp pins issue #251: a help request never reaches a usage error.
// The help helpCases names goes to stdout, stderr stays empty, exit code 0.
func TestRunHelp(t *testing.T) {
	for _, c := range helpCases {
		var stdout, stderr bytes.Buffer
		code := run(c.args, &stdout, &stderr)
		if code != 0 {
			t.Errorf("run(%q) = %d, want 0", c.args, code)
		}
		if stdout.String() != helpWant(c.sub) {
			t.Errorf("run(%q) stdout = %q, want the help of %q (empty: the whole usage)", c.args, stdout.String(), c.sub)
		}
		if stderr.Len() != 0 {
			t.Errorf("run(%q) stderr = %q, want empty", c.args, stderr.String())
		}
	}
}

// TestSubcommandHelp pins #4350: <sub> -help opens with the Usage: heading and
// sub's synopsis line, each followed by a blank line; prints sub's paragraph
// and the common flags' paragraph, each after a blank line, the exit-code
// table's rows, and the flag-index rows of exactly the flags sub's synopsis
// spells; ends with one newline; and prints no other subcommand's synopsis
// line or paragraph heading. The synopsis lines are the literals
// parseUsageLine, validateUsageLine and genUsageLine, so a cut that loses one
// fails here rather than following it.
func TestSubcommandHelp(t *testing.T) {
	synopses := map[string]string{"parse": parseUsageLine, "validate": validateUsageLine, "gen": genUsageLine}
	for _, sub := range subcommands {
		args := []string{sub, "-help"}
		var stdout, stderr bytes.Buffer
		if code := run(args, &stdout, &stderr); code != exitOK || stderr.Len() != 0 {
			t.Errorf("run(%q) = %d with stderr %q, want %d and none", args, code, stderr.String(), exitOK)
		}
		got := stdout.String()
		for _, other := range subcommands {
			line := synopsisIndent + strings.TrimPrefix(synopses[other], "usage: ") + "\n"
			heading := "\n" + synopsisIndent + other + ":\n"
			if want := other == sub; strings.Contains(got, line) != want || strings.Contains(got, heading) != want {
				t.Errorf("run(%q) prints %s's synopsis line %t and its heading %t, want both %t:\n%s", args, other, strings.Contains(got, line), strings.Contains(got, heading), want, got)
			}
		}
		opening := "Usage:\n\n" + synopsisIndent + strings.TrimPrefix(synopses[sub], "usage: ") + "\n\n"
		if !strings.HasPrefix(got, opening) {
			t.Errorf("run(%q) does not open with %q:\n%s", args, opening, got)
		}
		for _, para := range []string{"\n\n" + synopsisIndent + sub + ":\n", "\n\n" + commonFlagsOpener} {
			if !strings.Contains(got, para) {
				t.Errorf("run(%q) does not print %q after a blank line", args, strings.TrimLeft(para, "\n"))
			}
		}
		if strings.Contains(got, "\n\n\n") || !strings.HasSuffix(got, "\n") || strings.HasSuffix(got, "\n\n") {
			t.Errorf("run(%q) prints a run of blank lines or does not end with one newline:\n%s", args, got)
		}
		if n := len(usageRankRow.FindAllString(got, -1)); n != len(exitSeverity) {
			t.Errorf("run(%q) prints %d rows of the exit-code table, want %d", args, n, len(exitSeverity))
		}
		var spelled, indexed []string
		for _, m := range usageSynopsisFlag.FindAllStringSubmatch(synopses[sub], -1) {
			if !slices.Contains(spelled, m[1]) {
				spelled = append(spelled, m[1])
			}
		}
		for line := range strings.Lines(got) {
			if m := flagIndexRow.FindStringSubmatch(strings.TrimSuffix(line, "\n")); m != nil {
				indexed = append(indexed, m[1])
			}
		}
		slices.Sort(spelled)
		slices.Sort(indexed)
		if !slices.Equal(indexed, spelled) {
			t.Errorf("run(%q) prints the flag-index rows of %q, and its synopsis spells %q", args, indexed, spelled)
		}
		if head := flagIndexHead(t); !strings.Contains(got, "\n\n"+head) {
			t.Errorf("run(%q) does not print the flag index's heading %q after a blank line", args, head)
		}
	}
}

// flagIndexHead returns the lines of usage's flag-index paragraph before its
// first flagIndexRow row, read from usage.
func flagIndexHead(t *testing.T) string {
	t.Helper()
	lines := strings.SplitAfter(usage, "\n")
	first := slices.IndexFunc(lines, func(l string) bool { return flagIndexRow.MatchString(strings.TrimSuffix(l, "\n")) })
	if first < 0 {
		t.Fatalf("usage has no flag-index row")
	}
	start := first
	for start > 0 && lines[start-1] != "\n" {
		start--
	}
	if start == first {
		t.Fatalf("usage's flag index has no heading before its first row")
	}
	return strings.Join(lines[start:first], "")
}

// TestSubcommandHelpIsCutFromUsage is #4350's guard: every section
// subcommandHelp returns, which run prints whole and in order, is a substring
// of usage, so a section kept beside usage fails here once it differs from it
// by a byte. That no such section exists is ruled by reading (STYLE D3/T4).
func TestSubcommandHelpIsCutFromUsage(t *testing.T) {
	for _, sub := range subcommands {
		sections := subcommandHelp(sub)
		for i, s := range sections {
			if !strings.Contains(usage, s) {
				t.Errorf("subcommandHelp(%q) section %d of %d is not a substring of usage:\n%s", sub, i+1, len(sections), s)
			}
		}
		args := []string{sub, "-help"}
		var stdout, stderr bytes.Buffer
		run(args, &stdout, &stderr)
		if got, want := stdout.String(), strings.Join(sections, ""); got != want {
			t.Errorf("run(%q) prints %q, and subcommandHelp's sections join to %q", args, got, want)
		}
	}
}

// TestSubcommandHelpCitationsResolve pins #4374: a <sub> -help cut that cites
// a usage paragraph it drops says where that paragraph is printed. Two kinds
// of citation are read, each from the cut with its whitespace collapsed:
//
//   - a dropped paragraph's heading, mid-sentence: the paragraph's first line
//     up to its first colon, comma or full stop, read from usage, for every
//     paragraph whose first line the cut does not print and whose heading is
//     no subcommand's name; a heading opening a sentence is the cut's own
//     text, not a citation of it;
//   - a sibling subcommand's paragraph: "<sib>'s paragraph", "as <sib> " and
//     "as <sib>'s ".
//
// Each must be followed, before the next full stop, by goxsd8 -help, or for
// a sibling by goxsd8 <sib> -help as well. A flag-index row the cut prints
// whose last column names a sibling is the third kind: the index's heading
// must say a subcommand's paragraph is in goxsd8 <subcommand> -help. Other
// spellings of a by-name reference ("where parse's names the argument") are
// not read here and are ruled by reading the cuts.
func TestSubcommandHelpCitationsResolve(t *testing.T) {
	const whole = "goxsd8 -help"
	space := regexp.MustCompile(`\s+`)
	checked := 0
	for _, sub := range subcommands {
		cut := help([]string{sub, "-help"})
		printed := strings.Split(cut, "\n")
		flat := space.ReplaceAllString(cut, " ")
		pointed := func(at int, pointers ...string) bool {
			rest := flat[at:]
			if i := strings.Index(rest, "."); i >= 0 {
				rest = rest[:i]
			}
			return slices.ContainsFunc(pointers, func(p string) bool { return strings.Contains(rest, p) })
		}
		for para := range strings.SplitSeq(usage, "\n\n") {
			first, _, _ := strings.Cut(para, "\n")
			if slices.Contains(printed, first) {
				continue
			}
			heading := strings.TrimLeft(first, " ")
			if i := strings.IndexAny(heading, ":,."); i >= 0 {
				heading = heading[:i]
			}
			if heading == "" || slices.Contains(subcommands, heading) {
				continue
			}
			for at := 0; ; {
				i := strings.Index(flat[at:], heading)
				if i < 0 {
					break
				}
				at += i + len(heading)
				lead := strings.TrimRight(flat[:at-len(heading)], " ")
				if lead == "" || strings.HasSuffix(lead, ".") || strings.HasSuffix(lead, ":") {
					continue
				}
				checked++
				t.Logf("%s -help cites %q: %q", sub, heading, flat[max(0, at-len(heading)-40):min(len(flat), at+40)])
				if !pointed(at, whole) {
					t.Errorf("%s -help cites %q, a paragraph it does not print, with no %s before the next full stop: %q", sub, heading, whole, flat[max(0, at-len(heading)-40):min(len(flat), at+40)])
				}
			}
		}
		for _, sib := range subcommands {
			if sib == sub {
				continue
			}
			form := regexp.MustCompile(`\b(?:` + sib + `'s paragraph|as ` + sib + `(?:'s)? )`)
			for _, loc := range form.FindAllStringIndex(flat, -1) {
				checked++
				t.Logf("%s -help cites %s: %q", sub, sib, flat[max(0, loc[0]-40):min(len(flat), loc[1]+40)])
				if !pointed(loc[1], whole, "goxsd8 "+sib+" -help") {
					t.Errorf("%s -help cites %s's paragraph, which it does not print, with neither %s nor goxsd8 %s -help before the next full stop: %q", sub, sib, whole, sib, flat[max(0, loc[0]-40):min(len(flat), loc[1]+40)])
				}
			}
		}
		head := space.ReplaceAllString(flagIndexHead(t), " ")
		for _, line := range printed {
			m := flagIndexRow.FindStringSubmatch(line)
			if m == nil || !slices.ContainsFunc(strings.Fields(m[4]), func(f string) bool { return f != sub && slices.Contains(subcommands, f) }) {
				continue
			}
			checked++
			t.Logf("%s -help's flag index cites a sibling: %q", sub, line)
			if !strings.Contains(head, "goxsd8 <subcommand> -help") {
				t.Errorf("%s -help's flag-index row %q names another subcommand's paragraph, and the index's heading %q does not say it is in goxsd8 <subcommand> -help", sub, line, head)
			}
		}
	}
	if checked == 0 {
		t.Errorf("no cut cites a paragraph it drops: the census reads nothing")
	}
}

// TestRunDispatch pins #472, #1189 and #4080: the five diagnoses are
// distinct, and each is the true one for its input. It supersedes
// TestDiagnosesAreDistinct (removed, #999): that test asserted the same
// distinctness by comparing diagnose's rendered strings, which cannot fail on
// a collapse between two branches whose diagnosis interpolates the input
// argument — unknownSubcommandFmt, leadingFlagFmt and noSubcommandFmt all do
// (#1626), so two inputs those branches misclassify as the same kind still
// render different strings. Each dispatchCases row names its whole expected
// line instead, so a collapse of either branch into the other fails the rows
// of the branch that lost — the pre-#472 diagnose, which answers -q parse
// a.xsd as no subcommand, among them.
func TestRunDispatch(t *testing.T) {
	for _, c := range dispatchCases {
		var stdout, stderr bytes.Buffer
		code := run(c.args, &stdout, &stderr)
		if code != 2 {
			t.Errorf("run(%q) = %d, want 2", c.args, code)
		}
		if stdout.Len() != 0 {
			t.Errorf("run(%q) stdout = %q, want empty", c.args, stdout.String())
		}
		want := c.want + "\n" + helpPointer + "\n"
		if stderr.String() != want {
			t.Errorf("run(%q) stderr = %q, want %q", c.args, stderr.String(), want)
		}
	}
}

// TestSubcommandFlagsCoversSubcommands holds subcommandFlags's switch to
// subcommands, the vocabulary run's dispatch reads: a name added to the one and
// not the other fails here rather than panicking at a user who types a flag
// before it.
func TestSubcommandFlagsCoversSubcommands(t *testing.T) {
	for _, name := range subcommands {
		func() {
			defer func() {
				if r := recover(); r != nil {
					t.Errorf("subcommandFlags(%q) panicked: %v", name, r)
				}
			}()
			if got := subcommandFlags(name).Name(); got != name {
				t.Errorf("subcommandFlags(%q) is %q's flag set", name, got)
			}
		}()
	}
}

// The usage: lines a subcommand's diagnosis of the command line's shape prints
// (#3333), held as literals so that a test comparing stderr against them fails
// when usage loses or changes the synopsis line: an expectation read through
// synopsis would follow usage wherever it went (#3110).
const (
	parseUsageLine    = "usage: goxsd8 parse [-q] [-v] [-strict] <schema.xsd>..."
	validateUsageLine = "usage: goxsd8 validate [-q] [-v] [-strict] [-format xml|json|ber (not yet implemented)] [-no-hints] -schema <schema.xsd> [-schema <s2>]... <instance>..."
	genUsageLine      = "usage: goxsd8 gen [-q] [-v] [-strict] -schema <schema.xsd> -out <dir> [-schema <s2> -out <d2>]..."

	// genShapeTail is what follows a gen diagnosis of the command line's
	// shape on stderr, short of the final newline.
	genShapeTail = "\n" + genUsageLine + "\n" + helpPointer
)

// TestSubcommandDiagnosisPrintsSynopsis pins #3110: a diagnosis of the command
// line's shape charged inside a subcommand prints three lines on stderr, the
// diagnosis, usage: and that subcommand's synopsis line, then helpPointer.
// dispatchCases pins the diagnoses charged before a subcommand is known, which
// print no synopsis; TestArgumentFaultPrintsOneLine pins the faults the shape
// did not cause, which print neither (#3333).
//
// The rows from -version on are leadingFlag's second arm (#4020). --version is
// named -version, and -out is gen's and not parse's.
func TestSubcommandDiagnosisPrintsSynopsis(t *testing.T) {
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"validate", "x.xml"}, "goxsd8: validate: no schema given; pass one with -schema <schema.xsd>, the schema an instance's hint names where it carries one; instance hints are read only beside a -schema\n" + validateUsageLine + "\n" + helpPointer + "\n"},
		{[]string{"validate", "testdata/order-valid.xml", "-schema", "testdata/order.xsd"},
			fmt.Sprintf(flagAfterPositionalFmt, "validate", "-schema") + "\n" + validateUsageLine + "\n" + helpPointer + "\n"},
		{[]string{"gen", "-schema"}, "goxsd8: gen: flag needs an argument: -schema\n" + genUsageLine + "\n" + helpPointer + "\n"},
		{[]string{"-version", "parse", "a.xsd"}, "goxsd8: parse: flag provided but not defined: -version\n" + parseUsageLine + "\n" + helpPointer + "\n"},
		{[]string{"-xyz", "parse", "a.xsd"}, "goxsd8: parse: flag provided but not defined: -xyz\n" + parseUsageLine + "\n" + helpPointer + "\n"},
		{[]string{"-out", "parse", "a.xsd"}, "goxsd8: parse: flag provided but not defined: -out\n" + parseUsageLine + "\n" + helpPointer + "\n"},
		{[]string{"--version", "parse", "a.xsd"}, "goxsd8: parse: flag provided but not defined: -version\n" + parseUsageLine + "\n" + helpPointer + "\n"},
		{[]string{"--h", "parse", "a.xsd"}, "goxsd8: parse: a help request is spelled -h, -help or --help, with no value\n" + parseUsageLine + "\n" + helpPointer + "\n"},
		{[]string{"--h=1", "parse", "a.xsd"}, "goxsd8: parse: a help request is spelled -h, -help or --help, with no value\n" + parseUsageLine + "\n" + helpPointer + "\n"},
		{[]string{"-out", "validate", "a.xml"}, "goxsd8: validate: flag provided but not defined: -out\n" + validateUsageLine + "\n" + helpPointer + "\n"},
		{[]string{"-format", "gen", "-schema", "a.xsd", "-out", "d"}, "goxsd8: gen: flag provided but not defined: -format" + genShapeTail + "\n"},
	} {
		var stdout, stderr bytes.Buffer
		if code := run(c.args, &stdout, &stderr); code != exitUsage {
			t.Errorf("run(%q) = %d, want %d", c.args, code, exitUsage)
		}
		if stdout.Len() != 0 {
			t.Errorf("run(%q) stdout = %q, want empty", c.args, stdout.String())
		}
		if stderr.String() != c.want {
			t.Errorf("run(%q) stderr = %q, want %q", c.args, stderr.String(), c.want)
		}
	}
}

// TestStdoutFaultPrintsOneLine pins the stdout arm of #3333: a failed write of
// parse's summary or of validate's report is charged exit 2 inside the
// subcommand, and its line stands alone, with no synopsis or helpPointer under
// it; validate's counts line follows it, counting the instance faulted.
func TestStdoutFaultPrintsOneLine(t *testing.T) {
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"parse", "testdata/order.xsd"}, "goxsd8: parse: writing the summary for testdata/order.xsd: closed pipe\n"},
		{[]string{"validate", "-schema", "testdata/order.xsd", "testdata/order-invalid.xml"}, "goxsd8: validate: writing the report of testdata/order-invalid.xml: closed pipe\n" +
			"goxsd8: validate: instances=1 clean=0 undecided=0 invalid=0 faulted=1\n"},
	} {
		var stderr bytes.Buffer
		if code := run(c.args, errWriter{}, &stderr); code != exitUsage {
			t.Errorf("run(%q) = %d, want %d", c.args, code, exitUsage)
		}
		if stderr.String() != c.want {
			t.Errorf("run(%q) stderr = %q, want %q", c.args, stderr.String(), c.want)
		}
	}
}

// TestArgumentFaultPrintsOneLine pins #3333: an instance that cannot be opened
// is charged exit 2 with its one diagnosis line and no synopsis or
// helpPointer, so with a second instance after it, the second's report
// follows the line directly. The run with one writer as both stdout and
// stderr is what makes "directly" observable; order-invalid.xml's report is
// read from a run of its own under -q rather than restated. The counts line
// closes each run, the faulted instance counted in it.
func TestArgumentFaultPrintsOneLine(t *testing.T) {
	const fault = "goxsd8: validate: open testdata/nosuch.xml: no such file or directory\n"
	var stdout, stderr bytes.Buffer
	args := []string{"validate", "-schema", "testdata/order.xsd", "testdata/nosuch.xml"}
	if code := run(args, &stdout, &stderr); code != exitUsage {
		t.Errorf("run(%q) = %d, want %d", args, code, exitUsage)
	}
	if stdout.Len() != 0 {
		t.Errorf("run(%q) stdout = %q, want empty", args, stdout.String())
	}
	if want := fault + "goxsd8: validate: instances=1 clean=0 undecided=0 invalid=0 faulted=1\n"; stderr.String() != want {
		t.Errorf("run(%q) stderr = %q, want %q", args, stderr.String(), want)
	}

	var report, reportErr bytes.Buffer
	if code := run([]string{"validate", "-q", "-schema", "testdata/order.xsd", "testdata/order-invalid.xml"}, &report, &reportErr); code != exitInvalid || report.Len() == 0 || reportErr.Len() != 0 {
		t.Fatalf("order-invalid.xml alone = %d with report %q and stderr %q, want %d, a report and no stderr", code, report.String(), reportErr.String(), exitInvalid)
	}
	var both bytes.Buffer
	args = []string{"validate", "-schema", "testdata/order.xsd", "testdata/nosuch.xml", "testdata/order-invalid.xml"}
	if code := run(args, &both, &both); code != exitUsage {
		t.Errorf("run(%q) = %d, want %d", args, code, exitUsage)
	}
	if want := fault + report.String() + "goxsd8: validate: instances=2 clean=0 undecided=0 invalid=1 faulted=1\n"; both.String() != want {
		t.Errorf("run(%q) output = %q, want %q", args, both.String(), want)
	}
	if strings.Contains(both.String(), "usage: ") || strings.Contains(both.String(), helpPointer) {
		t.Errorf("run(%q) output = %q, want no usage: line and no helpPointer", args, both.String())
	}
}

// TestFormatlessInstanceRefusesTheInvocation pins #3358: an instance whose name
// gives no source format refuses the whole validate invocation before any
// instance is assessed, so with one writer as both stdout and stderr the
// output is that instance's formatOf line, one synopsis and one helpPointer,
// and no report of order-invalid.xml before it. Several such instances get a
// line each in argument order above one synopsis. -format names every
// instance's format, and ber is a per-instance capability refusal, so neither
// pin row hoists anything: order-invalid.xml's report precedes the one
// subcommandFault line, and the counts line closes the run. A refusal prints
// no counts line, as usage's validate paragraph states.
func TestFormatlessInstanceRefusesTheInvocation(t *testing.T) {
	const (
		pass    = "; pass -format with one of xml, json or ber\n"
		txtLine = `goxsd8: validate: testdata/order.txt: the extension ".txt" names no source format` + pass
		stdLine = "goxsd8: validate: -: standard input has no extension to name a source format" + pass
		counts  = "goxsd8: validate: instances=2 clean=0 undecided=0 invalid=1 faulted=1\n"
	)
	refusal := validateUsageLine + "\n" + helpPointer + "\n"
	var report, reportErr bytes.Buffer
	if code := run([]string{"validate", "-q", "-schema", orderSchema, invalidInstance}, &report, &reportErr); code != exitInvalid || report.Len() == 0 || reportErr.Len() != 0 {
		t.Fatalf("order-invalid.xml alone = %d with report %q and stderr %q, want %d, a report and no stderr", code, report.String(), reportErr.String(), exitInvalid)
	}
	cases := []struct {
		args []string
		code int
		want string
	}{
		{[]string{"-schema", orderSchema, invalidInstance, "testdata/order.txt"}, exitUsage, txtLine + refusal},
		{[]string{"-schema", orderSchema, invalidInstance, stdinArg}, exitUsage, stdLine + refusal},
		{[]string{"-schema", orderSchema, invalidInstance, "testdata/a.txt", "testdata/b", stdinArg}, exitUsage,
			`goxsd8: validate: testdata/a.txt: the extension ".txt" names no source format` + pass +
				`goxsd8: validate: testdata/b: the extension "" names no source format` + pass +
				stdLine + refusal},
		{[]string{"-format", "xml", "-schema", orderSchema, invalidInstance, "testdata/order.txt"}, exitUsage,
			report.String() + "goxsd8: validate: open testdata/order.txt: no such file or directory\n" + counts},
		{[]string{"-schema", orderSchema, invalidInstance, "testdata/x.ber"}, exitUsage,
			report.String() + "goxsd8: validate: testdata/x.ber: the extension \".ber\" names ber, which is reserved by the contract and not yet implemented; only xml and json instances are assessed today\n" + counts},
	}
	for _, c := range cases {
		args := append([]string{"validate"}, c.args...)
		var both bytes.Buffer
		if code := run(args, &both, &both); code != c.code {
			t.Errorf("run(%q) = %d, want %d", args, code, c.code)
		}
		if both.String() != c.want {
			t.Errorf("run(%q) output = %q, want %q", args, both.String(), c.want)
		}
	}
}

// TestHelpPointerResolvesOutsideTheModule pins #870's second half: the remedy
// a usage error names must work where an installed binary runs. A `go doc`
// invocation does not — it needs the module tree — so no message may name one.
func TestHelpPointerResolvesOutsideTheModule(t *testing.T) {
	if strings.Contains(helpPointer, "go doc") {
		t.Errorf("helpPointer = %q names go doc, which fails outside the module tree", helpPointer)
	}
	if !strings.Contains(helpPointer, "goxsd8 -help") {
		t.Errorf("helpPointer = %q does not name the binary's own help path", helpPointer)
	}
}

type errWriter struct{}

func (errWriter) Write([]byte) (int, error) { return 0, errors.New("closed pipe") }

// TestRunHelpWriteFailure covers the usage/IO exit code: help the user never
// received is not a success, the whole usage or a subcommand's part of it.
func TestRunHelpWriteFailure(t *testing.T) {
	for _, args := range [][]string{{"-help"}, {"parse", "-help"}, {"validate", "-help"}, {"gen", "-help"}} {
		var stderr bytes.Buffer
		if code := run(args, errWriter{}, &stderr); code != 2 {
			t.Errorf("run(%q) with a failing stdout = %d, want 2", args, code)
		}
	}
}

// TestExitSeverityRanksEveryCode holds exitSeverity to the const block it
// orders. A code missing from it ranks below every code that is in it, so an
// invocation would answer with the outcome that code should have beaten —
// silently, since nothing about a wrong exit code reaches a stream.
func TestExitSeverityRanksEveryCode(t *testing.T) {
	codes := []int{exitOK, exitInvalid, exitUsage, exitSchema, exitUndecided}
	for _, c := range codes {
		if !slices.Contains(exitSeverity, c) {
			t.Errorf("exit code %d is ranked by nothing in exitSeverity", c)
		}
	}
	if len(exitSeverity) != len(codes) {
		t.Errorf("exitSeverity ranks %d codes, and the const block defines %d", len(exitSeverity), len(codes))
	}

	// The ordering the numbers do not carry, in both argument orders: a batch
	// answers with the instance it decided against, not the one it declined
	// to decide.
	if worse(exitInvalid, exitUndecided) != exitInvalid || worse(exitUndecided, exitInvalid) != exitInvalid {
		t.Errorf("worse over %d and %d = %d and %d, want %d both ways", exitInvalid, exitUndecided, worse(exitInvalid, exitUndecided), worse(exitUndecided, exitInvalid), exitInvalid)
	}
	if worse(exitOK, exitUndecided) != exitUndecided {
		t.Errorf("worse(%d, %d) = %d, want %d: undecided is not a clean run", exitOK, exitUndecided, worse(exitOK, exitUndecided), exitUndecided)
	}
	if worse(exitSchema, exitUsage) != exitSchema {
		t.Errorf("worse(%d, %d) = %d, want %d: exitSeverity ranks exitSchema last only so that every code has a rank", exitSchema, exitUsage, worse(exitSchema, exitUsage), exitSchema)
	}
}

// usageRankRow is a row of usage's exit-code table: its code and its rank,
// a number or none.
var usageRankRow = regexp.MustCompile(`(?m)^  (\d)     (\d|none)  `)

// usagePrecedence is the one-line reading of the rank column under the table:
// the ranked codes, highest first, then the unranked one.
var usagePrecedence = regexp.MustCompile(`Precedence, by that rank: (\d) over (\d) over (\d) over (\d), with validate's (\d) answering alone`)

// TestUsagePrecedenceReadsTheRanks holds usage's precedence line to both the
// rank column it reads and exitSeverity, which worse orders by (#2967): each
// code the line puts over the next one must win over it through worse, in both
// argument orders, and must hold the next rank up in the table. The unranked
// code is exitSchema, which the line ranks against nothing.
func TestUsagePrecedenceReadsTheRanks(t *testing.T) {
	ranks := map[int]string{}
	for _, m := range usageRankRow.FindAllStringSubmatch(usage, -1) {
		code, err := strconv.Atoi(m[1])
		if err != nil {
			t.Fatalf("rank row %q: %v", m[0], err)
		}
		ranks[code] = m[2]
	}
	if len(ranks) != len(exitSeverity) {
		t.Fatalf("usage's exit-code table has %d rows, and exitSeverity ranks %d codes", len(ranks), len(exitSeverity))
	}
	for i, code := range exitSeverity {
		want := strconv.Itoa(i + 1)
		if code == exitSchema {
			want = "none"
		}
		if ranks[code] != want {
			t.Errorf("usage's exit-code table ranks %d as %s, and exitSeverity as %s", code, ranks[code], want)
		}
	}

	m := usagePrecedence.FindStringSubmatch(strings.Join(strings.Fields(usage), " "))
	if m == nil {
		t.Fatalf("usage has no line matching %q", usagePrecedence)
	}
	var line []int
	for _, s := range m[1:] {
		code, err := strconv.Atoi(s)
		if err != nil {
			t.Fatalf("precedence code %q: %v", s, err)
		}
		line = append(line, code)
	}
	ranked, alone := line[:len(line)-1], line[len(line)-1]
	if alone != exitSchema {
		t.Errorf("usage's precedence line leaves %d unranked, and the table leaves %d", alone, exitSchema)
	}
	for i := 0; i+1 < len(ranked); i++ {
		hi, lo := ranked[i], ranked[i+1]
		if worse(hi, lo) != hi || worse(lo, hi) != hi {
			t.Errorf("usage's precedence line puts %d over %d, and worse answers %d and %d", hi, lo, worse(hi, lo), worse(lo, hi))
		}
		hiRank, errHi := strconv.Atoi(ranks[hi])
		loRank, errLo := strconv.Atoi(ranks[lo])
		if errHi != nil || errLo != nil || hiRank != loRank+1 {
			t.Errorf("usage's precedence line puts %d over %d, and the table ranks them %s and %s", hi, lo, ranks[hi], ranks[lo])
		}
	}
	if len(ranked) != len(exitSeverity)-1 {
		t.Errorf("usage's precedence line ranks %d codes, and exitSeverity ranks %d besides exitSchema", len(ranked), len(exitSeverity)-1)
	}
}

// usagePipelineLead opens usage's paragraph for a pipeline author, which runs
// to the first blank line after it.
const usagePipelineLead = "\n  In a pipeline, pass -strict:"

// The lines of that paragraph's case snippet and worked example the test reads:
// an arm's codes, an invocation, the line asking for its exit code, and the
// placeholder standing for the example's working directory.
var usageCaseArm = regexp.MustCompile(`^        ([0-9|]+|\*)\) +(.*?) *;;`)

// usageArmFails matches an arm's action that fails the job.
var usageArmFails = regexp.MustCompile(`^exit [1-9][0-9]*$`)

// usageOneLiner matches the paragraph's one-line form of the gate, a shell test
// of $? that the snippet runs as written.
var usageOneLiner = regexp.MustCompile(`^      (\[ \$\? .*)$`)

// usagePipelineQuiet is the pipeline paragraph's clause naming the skip note's
// survival under -q, and usageParseQuiet the parse paragraph's sentence it
// points at, which owns that fact (#3932). Both compare with runs of
// whitespace read as one space, so a reflow does not move them.
const (
	usagePipelineQuiet = "is a stderr note, one -q does not silence (parse below),"
	usageParseQuiet    = "-q does not silence the skip's stderr note."
)

// usageOneLinerCodes are the codes TestUsagePipelineExample feeds the one-line
// form: the exit-code table's, and 127 for a goxsd8 that never ran.
var usageOneLinerCodes = []int{0, 1, 2, 3, 4, 127}

const (
	usageExampleCommand = "      $ goxsd8 "
	usageExampleStatus  = "      $ echo $?"
	usageExampleDir     = "<readme>"
)

// TestUsagePipelineExample runs the invocations usage's pipeline paragraph
// shows, from testdata/readme as it says, and holds each to the stderr lines
// and the exit code shown under it, <readme> read as that directory's absolute
// path and stdout as empty, as -q leaves it. A shown -strict line must also end
// as strictMarker closes it. The case snippet's numbered arms must name exactly
// the codes of the exit-code table, each once, and a catch-all arm must follow
// them. Each arm's action is held to the table's reading: 0 passes (an empty
// arm), and every other code, the catch-all's included, fails (exit with a
// nonzero code). The paragraph's one-line form must be present, and run by sh
// after each of usageOneLinerCodes it must pass 0 alone (#3899). The paragraph
// must hold usagePipelineQuiet, and the parse paragraph usageParseQuiet, the
// sentence that clause points at (#3932). An edit to a shown code, line, arm or
// arm's action that the binary or the table no longer bears fails it (#3853).
func TestUsagePipelineExample(t *testing.T) {
	_, para, ok := strings.Cut(usage, usagePipelineLead)
	if !ok {
		t.Fatalf("usage has no %q line", strings.TrimPrefix(usagePipelineLead, "\n"))
	}
	para, _, _ = strings.Cut(para, "\n\n")
	lines := strings.Split(para, "\n")

	if !strings.Contains(strings.Join(strings.Fields(para), " "), usagePipelineQuiet) {
		t.Errorf("usage's pipeline paragraph does not say %q, so a reader of it takes -q to silence the skip note", usagePipelineQuiet)
	}
	_, parse, _ := strings.Cut(usage, "\n  parse:\n")
	parse, _, _ = strings.Cut(parse, "\n  validate:\n")
	if !strings.Contains(strings.Join(strings.Fields(parse), " "), usageParseQuiet) {
		t.Errorf("usage's parse paragraph does not say %q, which the pipeline paragraph's (parse below) points at", usageParseQuiet)
	}

	oneLiners := 0
	for _, line := range lines {
		m := usageOneLiner.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		oneLiners++
		for _, code := range usageOneLinerCodes {
			err := exec.Command("sh", "-c", fmt.Sprintf("(exit %d); %s", code, m[1])).Run()
			var exitErr *exec.ExitError
			if err != nil && !errors.As(err, &exitErr) {
				t.Fatalf("running the pipeline paragraph's %q in sh: %v", m[1], err)
			}
			if passed := err == nil; passed != (code == 0) {
				t.Errorf("the pipeline paragraph's %q, run after exit %d, passes %t, and only 0 passes the job", m[1], code, passed)
			}
		}
	}
	if oneLiners != 1 {
		t.Errorf("the pipeline paragraph shows %d one-line gates matching %q, and it shows one", oneLiners, usageOneLiner)
	}

	var armCodes []string
	catchAll := false
	for _, line := range lines {
		m := usageCaseArm.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		if catchAll {
			t.Errorf("the pipeline paragraph's case arm %q follows its catch-all arm, which already matched it", m[1])
		}
		fails := usageArmFails.MatchString(m[2])
		if !fails && m[2] != "" {
			t.Errorf("the pipeline paragraph's case arm %q acts %q, which neither passes (empty) nor fails (exit nonzero)", m[1], m[2])
		}
		if m[1] == "*" {
			catchAll = true
			if !fails {
				t.Errorf("the pipeline paragraph's catch-all case arm acts %q, and a code the table does not define fails the job", m[2])
			}
			continue
		}
		for _, code := range strings.Split(m[1], "|") {
			armCodes = append(armCodes, code)
			if pass := code == "0"; pass == fails {
				t.Errorf("the pipeline paragraph's case arm %q acts %q on %s, and the exit-code table passes 0 alone", m[1], m[2], code)
			}
		}
	}
	if !catchAll {
		t.Errorf("the pipeline paragraph's case snippet has no catch-all arm, so a code the table does not define passes the job")
	}
	var tableCodes []string
	for _, m := range usageRankRow.FindAllStringSubmatch(usage, -1) {
		tableCodes = append(tableCodes, m[1])
	}
	slices.Sort(armCodes)
	slices.Sort(tableCodes)
	if !slices.Equal(armCodes, tableCodes) {
		t.Errorf("the pipeline paragraph's case arms name codes %q, and the exit-code table defines %q", armCodes, tableCodes)
	}

	t.Chdir(filepath.Join("..", "..", "testdata", "readme"))
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	ran := 0
	for i := 0; i < len(lines); i++ {
		rest, ok := strings.CutPrefix(lines[i], usageExampleCommand)
		if !ok {
			continue
		}
		args := strings.Fields(rest)
		var shown []string
		j := i + 1
		for j < len(lines) && lines[j] != usageExampleStatus {
			shown = append(shown, strings.TrimPrefix(lines[j], "      "))
			j++
		}
		if j+1 >= len(lines) {
			t.Fatalf("usage's example %q shows no %q line and code after it", args, strings.TrimSpace(usageExampleStatus))
		}
		wantCode, err := strconv.Atoi(strings.TrimSpace(lines[j+1]))
		if err != nil {
			t.Fatalf("usage's example %q shows exit code %q: %v", args, lines[j+1], err)
		}
		i = j + 1
		ran++

		var wantStderr strings.Builder
		for _, line := range shown {
			if strings.Contains(line, "-strict charges") && !strings.HasSuffix(line, strictMarker(true)) {
				t.Errorf("usage's example %q shows %q, which does not end %q", args, line, strictMarker(true))
			}
			wantStderr.WriteString(strings.ReplaceAll(line, usageExampleDir, dir) + "\n")
		}
		var stdout, stderr bytes.Buffer
		code := run(args, &stdout, &stderr)
		if code != wantCode {
			t.Errorf("usage's example %q exits %d, and usage shows %d", args, code, wantCode)
		}
		if stdout.Len() != 0 {
			t.Errorf("usage's example %q prints %q on stdout, and usage shows nothing", args, stdout.String())
		}
		if stderr.String() != wantStderr.String() {
			t.Errorf("usage's example %q prints on stderr\n%q\nand usage shows\n%q", args, stderr.String(), wantStderr.String())
		}
	}
	if ran == 0 {
		t.Errorf("usage's pipeline paragraph shows no %q line to run", strings.TrimSpace(usageExampleCommand))
	}
}

// usageExamplesLead is the whole header, both its lines, opening usage's
// paragraph of one command line per subcommand, which runs to the first blank
// line after it.
const usageExamplesLead = "\n  For example, run from testdata/readme in the module source (the CLI section\n  at https://github.com/kud360/goxsd8 opens with one needing no clone):\n"

// usageExampleLine matches a line of that paragraph: the command line, then
// the exit code it is shown to answer with.
var usageExampleLine = regexp.MustCompile(`^      goxsd8 (.*?) +# exit ([0-9]+)$`)

// TestUsageExamplesFirst holds usage's paragraph of example command lines to
// what the Goal of #4383 asks of it: it stands before the flag index, so
// before every subcommand's own paragraph, it shows exactly one line per
// subcommand in subcommands' order, and each line, run from testdata/readme as
// the paragraph says, exits with the code it shows. A line naming a file that
// directory lacks, or misspelling a flag, fails it. The gen line writes
// ./gen/order there, which the checkout ignores.
func TestUsageExamplesFirst(t *testing.T) {
	at, para := usageExamples(t)
	leadLine := strings.Count(usage[:at], "\n") + 1
	firstRow := slices.IndexFunc(strings.Split(usage, "\n"), flagIndexRow.MatchString)
	if firstRow < leadLine {
		t.Errorf("usage's example paragraph opens at line %d, after its flag index's first row at line %d", leadLine+1, firstRow+1)
	}

	t.Chdir(filepath.Join("..", "..", "testdata", "readme"))
	var names []string
	for _, line := range strings.Split(para, "\n") {
		m := usageExampleLine.FindStringSubmatch(line)
		if m == nil {
			t.Errorf("usage's example line %q is not spelled \"      goxsd8 <args>  # exit N\"", line)
			continue
		}
		args := strings.Fields(m[1])
		names = append(names, args[0])
		wantCode, err := strconv.Atoi(m[2])
		if err != nil {
			t.Fatalf("usage's example line %q: exit code: %v", line, err)
		}
		var stdout, stderr bytes.Buffer
		if code := run(args, &stdout, &stderr); code != wantCode {
			t.Errorf("usage's example goxsd8 %s exits %d, and usage shows %d (stderr %q)", m[1], code, wantCode, stderr.String())
		}
	}
	if !slices.Equal(names, subcommands) {
		t.Errorf("usage's example lines run %q, and usage shows one line for each of %q, in that order", names, subcommands)
	}
}

// usageExamples returns the offset in usage of usageExamplesLead and the
// paragraph of example command lines following it.
func usageExamples(t *testing.T) (at int, para string) {
	t.Helper()
	at = strings.Index(usage, usageExamplesLead)
	if at < 0 {
		t.Fatalf("usage has no %q header", strings.TrimSpace(usageExamplesLead))
	}
	para, _, _ = strings.Cut(usage[at+len(usageExamplesLead):], "\n\n")
	return at, para
}

// subcommandExampleLead opens a subcommand's own example command in its
// paragraph of usage, once the subcommand's name and a space follow it.
const subcommandExampleLead = "For example: goxsd8 "

// TestUsageExamplesAgree holds each line of usage's example paragraph to its
// subcommand's own example command, the one subcommandExampleLead opens in
// that subcommand's paragraph: the two spell one command, and <sub> -help
// prints only the second (#4408). The second runs to its first word that is
// neither a flag, opening with "-", nor a flag value or file argument, holding
// ".", so the prose after it on the line (parse's "prints two") is no
// part of it and its end is read without the first copy.
func TestUsageExamplesAgree(t *testing.T) {
	_, para := usageExamples(t)
	for _, line := range strings.Split(para, "\n") {
		m := usageExampleLine.FindStringSubmatch(line)
		if m == nil {
			continue // TestUsageExamplesFirst reports the line
		}
		early := strings.Fields(m[1])
		var own [][]string
		for l := range strings.Lines(usage) {
			_, rest, ok := strings.Cut(l, subcommandExampleLead+early[0]+" ")
			if !ok {
				continue
			}
			words := []string{early[0]}
			for _, w := range strings.Fields(rest) {
				if !strings.HasPrefix(w, "-") && !strings.Contains(w, ".") {
					break
				}
				words = append(words, w)
			}
			own = append(own, words)
		}
		if len(own) != 1 {
			t.Errorf("usage spells %d %q commands, want 1", len(own), subcommandExampleLead+early[0])
			continue
		}
		if !slices.Equal(own[0], early) {
			t.Errorf("usage's example paragraph shows goxsd8 %s, and the %s paragraph shows %s%s", strings.Join(early, " "), early[0], subcommandExampleLead, strings.Join(own[0], " "))
		}
	}
}

// usageHintsNeedSchema is the validate paragraph's clause saying hints never
// stand in for -schema: validate refuses an invocation with no -schema before
// it opens any instance, so before any hint is read (#4383).
const usageHintsNeedSchema = "-schema is required whatever hints an instance carries."

// TestUsageHintsNeedSchema holds usage's validate paragraph to
// usageHintsNeedSchema, compared with runs of whitespace read as one space.
func TestUsageHintsNeedSchema(t *testing.T) {
	_, validate, _ := strings.Cut(usage, "\n  validate:\n")
	validate, _, _ = strings.Cut(validate, "\n\n")
	if !strings.Contains(strings.Join(strings.Fields(validate), " "), usageHintsNeedSchema) {
		t.Errorf("usage's validate paragraph does not say %q, so a reader of its hints sentence takes hints to replace -schema", usageHintsNeedSchema)
	}
}

// usageKindsLead opens usage's list of the kinds of declined check, whose
// items follow it one per "- <kind>:" line.
const usageKindsLead = "A declined check is one of these kinds:\n"

// usageKindItem is one item of that list.
var usageKindItem = regexp.MustCompile(`^        - ([^:]+):`)

// TestUsageListsEveryDeclinedKind holds usage's list of the kinds of declined
// check to the bullet labels of validate.Unevaluated's doc, read from its
// source, which stays their owner (#2967): a kind missing from usage, one usage
// adds, or one out of the doc's order fails it. Labels compare with the doc's
// · marks dropped.
func TestUsageListsEveryDeclinedKind(t *testing.T) {
	want := unevaluatedKinds(t)

	_, rest, ok := strings.Cut(usage, usageKindsLead)
	if !ok {
		t.Fatalf("usage has no %q line", strings.TrimSpace(usageKindsLead))
	}
	var got []string
	for _, line := range strings.Split(rest, "\n") {
		if strings.HasPrefix(line, "          ") {
			continue // an item's continuation line
		}
		m := usageKindItem.FindStringSubmatch(line)
		if m == nil {
			break
		}
		got = append(got, m[1])
	}
	if !slices.Equal(got, want) {
		t.Errorf("usage lists the declined kinds %q, and validate.Unevaluated's doc names %q", got, want)
	}
}

// unevaluatedKinds returns the labels of the first list in the doc comment of
// validate.Unevaluated, parsed from validate/validate.go: each item's text up
// to its first colon, · marks dropped.
func unevaluatedKinds(t *testing.T) []string {
	t.Helper()
	path := filepath.Join("..", "..", "validate", "validate.go")
	f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ParseComments)
	if err != nil {
		t.Fatalf("parsing %s: %v", path, err)
	}
	var doc *ast.CommentGroup
	for _, decl := range f.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.TYPE {
			continue
		}
		for _, spec := range gen.Specs {
			if spec.(*ast.TypeSpec).Name.Name == "Unevaluated" {
				doc = gen.Doc
			}
		}
	}
	if doc == nil {
		t.Fatalf("%s declares no documented type Unevaluated", path)
	}
	var p comment.Parser
	for _, block := range p.Parse(doc.Text()).Content {
		list, ok := block.(*comment.List)
		if !ok {
			continue
		}
		var kinds []string
		for _, item := range list.Items {
			var text strings.Builder
			for _, b := range item.Content {
				para, ok := b.(*comment.Paragraph)
				if !ok {
					continue
				}
				for _, s := range para.Text {
					if plain, ok := s.(comment.Plain); ok {
						text.WriteString(string(plain))
					}
				}
			}
			label, _, ok := strings.Cut(text.String(), ":")
			if !ok {
				t.Fatalf("validate.Unevaluated's list item %q has no colon ending its kind", text.String())
			}
			kinds = append(kinds, strings.ReplaceAll(label, "·", ""))
		}
		return kinds
	}
	t.Fatalf("validate.Unevaluated's doc has no list of kinds")
	return nil
}

// update makes TestDocRendersUsage rewrite doc.go's # Usage section instead of
// failing on it; main.go's go:generate directive is what passes it.
var update = flag.Bool("update", false, "rewrite doc.go's # Usage section from usage")

// The generated section of doc.go's package comment runs from the # Usage
// heading up to the hand-written heading that follows it.
const (
	docUsageStart = "// # Usage"
	docUsageEnd   = "// # Argument vocabulary"
)

// docUsageBlock renders usage as doc.go's # Usage section, which is the only
// place the mapping between the two lives. The title paragraph is dropped —
// doc.go's opening sentence states it — and the heading line becomes a doc
// comment heading. Every line indented two spaces is a subcommand block and
// renders preformatted, so go doc keeps its layout; every other line is prose
// and renders as it is wrapped in usage, which is why a ragged prose paragraph
// in usage surfaces as a go tool commentwrap finding on doc.go and is fixed by
// reflowing usage, never doc.go.
func docUsageBlock(u string) (string, error) {
	_, rest, ok := strings.Cut(u, "\n\n")
	if !ok {
		return "", errors.New("usage has no title paragraph to drop")
	}
	heading, body, ok := strings.Cut(rest, "\n\n")
	if !ok || strings.Contains(heading, "\n") || !strings.HasSuffix(heading, ":") {
		return "", fmt.Errorf("usage's second paragraph %q is not a one-line heading ending in a colon", heading)
	}
	var b strings.Builder
	b.WriteString("// # " + strings.TrimSuffix(heading, ":") + "\n//\n")
	for _, line := range strings.Split(strings.TrimSuffix(body, "\n"), "\n") {
		switch {
		case line == "":
			b.WriteString("//\n")
		case strings.HasPrefix(line, "  "):
			b.WriteString("//\t" + line[2:] + "\n")
		case strings.HasPrefix(line, " "), strings.HasPrefix(line, "\t"):
			return "", fmt.Errorf("usage line %q is neither prose nor indented two spaces as a subcommand block", line)
		default:
			b.WriteString("// " + line + "\n")
		}
	}
	b.WriteString("//\n")
	return b.String(), nil
}

// TestDocRendersUsage holds doc.go's # Usage section to the rendering of usage,
// so the contract is edited in one place (#1772). It compares the section as
// read from doc.go against docUsageBlock(usage), so an edit to either side
// alone fails it. With -update (go generate) it rewrites the section instead.
func TestDocRendersUsage(t *testing.T) {
	want, err := docUsageBlock(usage)
	if err != nil {
		t.Fatalf("rendering usage: %v", err)
	}
	src, err := os.ReadFile("doc.go")
	if err != nil {
		t.Fatalf("reading doc.go: %v", err)
	}
	doc := string(src)
	start := strings.Index(doc, "\n"+docUsageStart) + 1
	end := strings.Index(doc, "\n"+docUsageEnd) + 1
	if start == 0 || end <= start {
		t.Fatalf("doc.go has no %q line followed by a %q line to bound the generated section", docUsageStart, docUsageEnd)
	}
	got := doc[start:end]
	if got == want {
		return
	}
	if *update {
		if err := os.WriteFile("doc.go", []byte(doc[:start]+want+doc[end:]), 0o644); err != nil {
			t.Fatalf("writing doc.go: %v", err)
		}
		return
	}
	gotLines, wantLines := strings.Split(got, "\n"), strings.Split(want, "\n")
	i := 0
	for i < len(gotLines) && i < len(wantLines) && gotLines[i] == wantLines[i] {
		i++
	}
	t.Errorf("doc.go's # Usage section is not the rendering of usage: edit usage in main.go and run go generate ./cmd/goxsd8, never doc.go's copy\nfirst difference, section line %d:\n doc.go: %q\n  usage: %q",
		i+1, lineAt(gotLines, i), lineAt(wantLines, i))
}

// lineAt returns lines[i], or a marker when the section ran out first.
func lineAt(lines []string, i int) string {
	if i < len(lines) {
		return lines[i]
	}
	return "(section ended)"
}

// TestUsageCoversContract pins usage against the code it describes, which
// TestDocRendersUsage cannot: that test holds doc.go to usage, and nothing but
// these checks holds usage to dispatch.
func TestUsageCoversContract(t *testing.T) {
	// This pins the vocabulary dispatch reads against the text a user is
	// shown, so the two cannot become separate lists (STYLE D3/T4). Exactly
	// one synopsis line per name: synopsis panics on any other count, and a
	// prose line naming the subcommand does not count (#3110).
	for _, name := range subcommands {
		if got := synopsisLines(name); len(got) != 1 {
			t.Errorf("usage spells %d synopsis lines for %q (%q), want 1: dispatch reserves it, and subcommandUsageError prints its one line", len(got), name, got)
		}
	}
	// jsonsrcLine's routing of jsonsrc's error channel by class, each class's
	// line shape and exit code, which jsonsrcLine renders (#2721, #2893).
	// Matched over the text with its line breaks folded, as the sentences wrap.
	folded := strings.Join(strings.Fields(usage), " ")
	for _, want := range []string{
		"validate routes each by the class jsonsrc gives it",
		fmt.Sprintf("Malformed JSON and content after the top-level object print <loc>: [%s] <message> and exit 1, as malformed XML does", jsonsrcToken),
		"an I/O fault reading the instance prints the same line and exits 1, as an I/O fault reading an XML instance does",
		fmt.Sprintf("A decline prints <loc>: [%s] undecided: <message> and exits 4", jsonsrcToken),
	} {
		if !strings.Contains(folded, want) {
			t.Errorf("usage does not state how a jsonsrc error routes (%q)", want)
		}
	}
	// gen's sharing between pairs couples a later pair's package to an
	// earlier one's, and nothing carries between invocations (gen.go calls
	// codegen.Generate once per run), so the help names both (#3289).
	for _, want := range []string{
		"The later package imports the earlier by its import path, so deleting or moving the earlier pair's -out breaks the later one's build.",
		"Sharing is among the pairs of one invocation: running gen once per pair declares every type in its own package.",
	} {
		if !strings.Contains(folded, want) {
			t.Errorf("usage does not state gen's sharing coupling or its one-run-per-pair route (%q)", want)
		}
	}
	// validate's sentence on the permanence of its line shape (#3687).
	permanent := "The violation and undecided lines keep this full shape permanently, a delegated cause included: validate has no shorter rendering, a script keys on the first [<rule>], on a violation line the charged rule, and never on one inside <message>, and <message> is UTF-8 and may set a spec term between U+00B7 (·) marks."
	if !strings.Contains(folded, permanent) {
		t.Errorf("usage does not state that the violation line's full shape is permanent and which [<rule>] to key on (%q)", permanent)
	}
	// The exit table's 2 row names the lines a diagnosis charged 2 that is not
	// about the command line's shape does not get, rather than calling it
	// alone (#4002).
	notAlone := "is followed by no usage: line and no line pointing to goxsd8 -help."
	if !strings.Contains(folded, notAlone) {
		t.Errorf("usage does not state that an exit-2 line not about the command line's shape gets no usage: or pointer line (%q)", notAlone)
	}
	// The one statement that the undecided: literal marks both withholds,
	// which doc.go's hand-written Diagnostic lines section carries (#2893).
	src, err := os.ReadFile("doc.go")
	if err != nil {
		t.Fatalf("reading doc.go: %v", err)
	}
	both := "The literal undecided: marks both withholds on purpose, a declined check and a jsonsrc decline, and the token before it, a rule ID or jsonsrc, tells them apart."
	if !strings.Contains(strings.Join(strings.Fields(strings.ReplaceAll(string(src), "\n//", "\n")), " "), both) {
		t.Errorf("doc.go does not state that undecided: marks both withholds (%q)", both)
	}
}

// TestUsageRoutesOffBox checks that every go doc pointer usage prints carries a
// route an installed binary can follow: go doc needs the module source, so
// each pointer, before the next one, says so and names a page under the
// project URL instead (#1089). It also checks that one pointer names the CLI's
// own package doc, the fuller contract -help does not print whole.
func TestUsageRoutesOffBox(t *testing.T) {
	const (
		pointer = "go doc github.com/kud360/goxsd8"
		needs   = "which needs the module source"
		instead = "without it, read "
		project = "https://github.com/kud360/goxsd8"
		self    = pointer + "/cmd/goxsd8,"
	)
	folded := strings.Join(strings.Fields(usage), " ")
	if all, ours := strings.Count(folded, "go doc "), strings.Count(folded, pointer); all != ours {
		t.Errorf("usage names %d go doc invocations and %d of them under %s; want every one there", all, ours, project)
	}
	if !strings.Contains(folded, self) {
		t.Errorf("usage does not point at the CLI's own package doc (%q)", self)
	}
	segments := strings.Split(folded, pointer)[1:]
	for i, seg := range segments {
		n := strings.Index(seg, needs)
		if n < 0 {
			t.Errorf("go doc pointer %d of %d (%q) does not say %q", i+1, len(segments), pointer+seg[:min(len(seg), 40)], needs)
			continue
		}
		rest := seg[n:]
		r := strings.Index(rest, instead)
		if r < 0 || !strings.Contains(rest[r:], project) {
			t.Errorf("go doc pointer %d of %d (%q) names no %q route under %s", i+1, len(segments), pointer+seg[:min(len(seg), 40)], instead, project)
		}
	}
}

// usageFirstScreen is how many lines of usage, -help's stdout as TestRunHelp
// pins it, the synopses and the flag index stand within (#3866).
const usageFirstScreen = 30

// registeredFlags is every flag the parse, validate and gen flag sets register
// (parse.go, validate.go, gen.go). The help flags run answers before dispatch
// are in none of them.
var registeredFlags = []string{"-q", "-v", "-strict", "-format", "-no-hints", "-schema", "-out"}

// usageSynopsisFlag matches a flag a synopsis line spells, bracketed or bare.
var usageSynopsisFlag = regexp.MustCompile(`(?:^| |\[)(-[a-z][a-z-]*)`)

// TestUsageFirstScreen holds the opening of usage, which -help prints, to what
// a reader types (#3866): every synopsis line within its first
// usageFirstScreen lines, and exactly one flag-index line per registered flag,
// there too, naming exactly the subcommands whose synopsis spells the flag, in
// synopsis order. The subcommand column is read against the synopses, which
// parseUsageLine, validateUsageLine and genUsageLine pin as literals, never
// against the index itself.
func TestUsageFirstScreen(t *testing.T) {
	lines := strings.Split(usage, "\n")
	takes := map[string][]string{}
	for _, name := range subcommands {
		line := synopsis(name)
		if i := slices.Index(lines, synopsisIndent+line); i >= usageFirstScreen {
			t.Errorf("usage's synopsis line for %s is line %d, past the first %d", name, i+1, usageFirstScreen)
		}
		for _, m := range usageSynopsisFlag.FindAllStringSubmatch(line, -1) {
			if !slices.Contains(registeredFlags, m[1]) {
				t.Errorf("%s's synopsis spells %s, which no flag set registers", name, m[1])
			}
			if !slices.Contains(takes[m[1]], name) {
				takes[m[1]] = append(takes[m[1]], name)
			}
		}
	}
	indexed := map[string]int{}
	for i, line := range lines {
		m := flagIndexRow.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		if !slices.Contains(registeredFlags, m[1]) {
			t.Errorf("usage line %d indexes %s, which no flag set registers", i+1, m[1])
			continue
		}
		indexed[m[1]]++
		if i >= usageFirstScreen {
			t.Errorf("usage's flag-index line for %s is line %d, past the first %d", m[1], i+1, usageFirstScreen)
		}
		if got := strings.Fields(m[2]); !slices.Equal(got, takes[m[1]]) {
			t.Errorf("usage's flag-index line for %s names %q, and the synopses spelling it are %q", m[1], got, takes[m[1]])
		}
	}
	for _, f := range registeredFlags {
		if len(takes[f]) == 0 {
			t.Errorf("no synopsis spells %s, which a flag set registers", f)
		}
		if indexed[f] != 1 {
			t.Errorf("usage has %d flag-index lines for %s, want 1", indexed[f], f)
		}
	}
}

// stderrBlockHeading opens usage's Stderr lines block. Its template lines are
// the ones indented four spaces below it, up to the blank line closing it; the
// lines indented further say what tells a template apart and are not read.
const stderrBlockHeading = "  Stderr lines:"

// stderrPlaceholders is what each <placeholder> of a template stands for, as a
// regular expression, but the two placeholderPattern reads from their own
// encodings. Every other character of a template is literal. <loc> is ?, or an
// absolute path, the Paths paragraph's location of a schema document, with or
// without :<line>:<col>.
var stderrPlaceholders = map[string]string{
	"<loc>":     `(?:\?(?::[0-9]+){0,2}|/.*?)`,
	"<rule>":    `[^\]\s]+`,
	"<message>": `.*`,
	"<n>":       `[0-9]+`,
	"<time>":    `\S+`,
	"<level>":   `[A-Z]+(?:[+-][0-9]+)?`,
}

// The shapes of usage's Stderr lines block, by the position of their template
// there. TestStderrLineShapes fails when the block holds any other number.
const (
	shapeRejection = iota
	shapeCounts
	shapeSubcommand
	shapePreSubcommand
	shapeUsageLine
	shapeHelpPointer
	shapeRecord
	shapeComponent
	shapeCount
)

// stderrTemplates reads the template lines of usage's Stderr lines block and
// compiles each into a regular expression matching a whole line.
func stderrTemplates(t *testing.T) ([]string, []*regexp.Regexp) {
	t.Helper()
	_, block, ok := strings.Cut(usage, "\n"+stderrBlockHeading)
	if !ok {
		t.Fatalf("usage has no %q line", stderrBlockHeading)
	}
	block, _, _ = strings.Cut(block, "\n\n")
	placeholder := regexp.MustCompile(`<[a-z]+>`)
	var texts []string
	var res []*regexp.Regexp
	for _, line := range strings.Split(block, "\n") {
		text, ok := strings.CutPrefix(line, "    ")
		if !ok || strings.HasPrefix(text, " ") {
			continue
		}
		var re strings.Builder
		re.WriteString("^")
		last := 0
		for _, at := range placeholder.FindAllStringIndex(text, -1) {
			name := text[at[0]:at[1]]
			pattern, ok := placeholderPattern(name)
			if !ok {
				t.Fatalf("usage's Stderr lines template %q has placeholder %s, which stderrPlaceholders does not read", text, name)
			}
			re.WriteString(regexp.QuoteMeta(text[last:at[0]]) + pattern)
			last = at[1]
		}
		re.WriteString(regexp.QuoteMeta(text[last:]) + "$")
		texts = append(texts, text)
		res = append(res, regexp.MustCompile(re.String()))
	}
	return texts, res
}

// placeholderPattern returns the regular expression a template's placeholder
// stands for: <subcommand> any name of subcommands, <synopsis> any of their
// synopsis lines, and every other one stderrPlaceholders' entry.
func placeholderPattern(name string) (string, bool) {
	switch name {
	case "<subcommand>":
		return alternation(subcommands), true
	case "<synopsis>":
		var lines []string
		for _, s := range subcommands {
			lines = append(lines, synopsis(s))
		}
		return alternation(lines), true
	}
	pattern, ok := stderrPlaceholders[name]
	return pattern, ok
}

// alternation matches exactly one of words.
func alternation(words []string) string {
	quoted := make([]string, len(words))
	for i, w := range words {
		quoted[i] = regexp.QuoteMeta(w)
	}
	return "(?:" + strings.Join(quoted, "|") + ")"
}

// TestStderrLineShapes pins usage's Stderr lines block to what run prints on
// stderr (#3798). Each row drives run once and names the shape of every stderr
// line, the first template in the block's order that matches it whole, with a
// run of lines of one shape named once. A row fails when a printed line
// changes shape without the block changing with it, and when a line falls
// through to the component's message, the template matching every line, in a
// row naming another shape. Together the rows reach every template.
func TestStderrLineShapes(t *testing.T) {
	texts, templates := stderrTemplates(t)
	if len(templates) != shapeCount {
		t.Fatalf("usage's Stderr lines block holds %d templates (%q), want %d", len(templates), texts, shapeCount)
	}
	dir := t.TempDir()
	// A <complexType> extending one whose {final} holds extension is charged
	// cos-ct-extends at no known location, which prints <loc> as ?.
	unlocated := filepath.Join(dir, "final.xsd")
	if err := os.WriteFile(unlocated, []byte(`<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema"><xs:complexType name="A" final="extension"/><xs:complexType name="B"><xs:complexContent><xs:extension base="A"/></xs:complexContent></xs:complexType></xs:schema>`), 0o644); err != nil {
		t.Fatal(err)
	}
	// A ber instance argument is refused by name before it is opened, so its
	// line opens with the argument as typed: spelled as the counts line's
	// opening, it is the note the counts template must not take.
	const countsSpelled = "instances=1 clean=0 undecided=0 invalid=0 faulted=0.ber"
	// An instance hinting a document that declares another namespace than the
	// one its hint pairs: the note dropping its hints quotes the rejection, so
	// a <loc>: [<rule>] sits inside a goxsd8: validate: line.
	if err := os.WriteFile(filepath.Join(dir, "actual.xsd"), []byte(`<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema" targetNamespace="urn:actual"><xs:element name="note" type="xs:string"/></xs:schema>`), 0o644); err != nil {
		t.Fatal(err)
	}
	valid, err := os.ReadFile(validInstance)
	if err != nil {
		t.Fatal(err)
	}
	mispaired := filepath.Join(dir, "mispaired.xml")
	body := strings.Replace(string(valid), `createdBy="ada"`, `createdBy="ada" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance" xsi:schemaLocation="urn:wrong actual.xsd"`, 1)
	if err := os.WriteFile(mispaired, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	var reached [shapeCount]bool
	for _, c := range []struct {
		name string
		args []string
		code int
		want []int
	}{
		{"parse rejection", []string{"parse", brokenSchema}, exitInvalid, []int{shapeRejection}},
		{"validate rejection", []string{"validate", "-schema", brokenSchema, validInstance}, exitSchema, []int{shapeRejection}},
		{"rejection at ?", []string{"parse", unlocated}, exitInvalid, []int{shapeRejection}},
		{"component's message", []string{"parse", "testdata/notschema.xml"}, exitInvalid, []int{shapeComponent}},
		{"note, then component's message", []string{"parse", "testdata/notdir-include.xsd"}, exitInvalid, []int{shapeSubcommand, shapeComponent}},
		{"note", []string{"parse", shortSchema}, exitOK, []int{shapeSubcommand}},
		{"I/O fault, then counts", []string{"validate", "-schema", orderSchema, "testdata/nosuch.xml"}, exitUsage, []int{shapeSubcommand, shapeCounts}},
		{"instances= note, then counts", []string{"validate", "-schema", orderSchema, countsSpelled}, exitUsage, []int{shapeSubcommand, shapeCounts}},
		{"note quoting a rejection, then counts", []string{"validate", "-schema", orderSchema, mispaired}, exitOK, []int{shapeSubcommand, shapeCounts}},
		{"clean, counts alone", []string{"validate", "-schema", orderSchema, validInstance}, exitOK, []int{shapeCounts}},
		{"-q I/O fault, no counts", []string{"validate", "-q", "-schema", orderSchema, "testdata/nosuch.xml"}, exitUsage, []int{shapeSubcommand}},
		{"-q clean, silent", []string{"validate", "-q", "-schema", orderSchema, validInstance}, exitOK, nil},
		{"parse -v records", []string{"parse", "-v", "-q", orderSchema}, exitOK, []int{shapeRecord}},
		{"validate -v records, then counts", []string{"validate", "-v", "-schema", orderSchema, validInstance}, exitOK, []int{shapeRecord, shapeCounts}},
		{"gen refusal", []string{"gen", "-schema", orderSchema, "-out", filepath.Join(dir, "my-pkg")}, exitUsage, []int{shapeSubcommand}},
		{"subcommand usage diagnosis", []string{"parse"}, exitUsage, []int{shapeSubcommand, shapeUsageLine, shapeHelpPointer}},
		{"pre-subcommand diagnosis", []string{"frobnicate"}, exitUsage, []int{shapePreSubcommand, shapeHelpPointer}},
		{"no arguments", nil, exitUsage, []int{shapePreSubcommand, shapeHelpPointer}},
		{"misplaced flag", []string{"-q", "parse", orderSchema}, exitUsage, []int{shapePreSubcommand, shapeHelpPointer}},
	} {
		for _, shape := range c.want {
			reached[shape] = true
		}
		var stdout, stderr bytes.Buffer
		if code := run(c.args, &stdout, &stderr); code != c.code {
			t.Errorf("%s: run(%q) = %d, want %d", c.name, c.args, code, c.code)
		}
		var got []int
		for line := range strings.Lines(stderr.String()) {
			line = strings.TrimSuffix(line, "\n")
			shape := slices.IndexFunc(templates, func(re *regexp.Regexp) bool { return re.MatchString(line) })
			if len(got) == 0 || got[len(got)-1] != shape {
				got = append(got, shape)
			}
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: run(%q) stderr lines are shapes %v, want %v (templates %q)\nstderr:\n%s", c.name, c.args, got, c.want, texts, stderr.String())
		}
	}
	for shape, ok := range reached {
		if !ok {
			t.Errorf("no row prints a line of usage's Stderr lines template %q", texts[shape])
		}
	}
}

// TestBuiltBinaryMatrix drives the real executable, following #251: exit
// code, stdout and stderr of the shipped binary, not of a seam over run.
func TestBuiltBinaryMatrix(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "goxsd8")
	build := exec.Command("go", "build", "-o", bin, ".")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build -o %s .: %v: %s", bin, err, out)
	}

	for _, c := range helpCases {
		stdout, stderr, code := runBinary(t, bin, c.args)
		if code != 0 {
			t.Errorf("%s %q = %d, want 0 (stderr %q)", bin, c.args, code, stderr)
		}
		if stdout != helpWant(c.sub) {
			t.Errorf("%s %q stdout = %q, want the help of %q (empty: the whole usage)", bin, c.args, stdout, c.sub)
		}
		if stderr != "" {
			t.Errorf("%s %q stderr = %q, want empty", bin, c.args, stderr)
		}
	}

	for _, c := range dispatchCases {
		stdout, stderr, code := runBinary(t, bin, c.args)
		if code != 2 {
			t.Errorf("%s %q = %d, want 2", bin, c.args, code)
		}
		if stdout != "" {
			t.Errorf("%s %q stdout = %q, want empty", bin, c.args, stdout)
		}
		want := c.want + "\n" + helpPointer + "\n"
		if stderr != want {
			t.Errorf("%s %q stderr = %q, want %q", bin, c.args, stderr, want)
		}
	}

	// parse's and validate's own outcomes, through the shipped executable
	// rather than through run: the exit code, the stream each answer lands on,
	// and the summary's bytes are what a script sees (#251's shape, #472's
	// subject). The six stdin rows are the only place standard input is
	// reachable at all — run takes its writers as arguments and its reader from
	// the process — and the two -format xml ones pin the hint scan's replay as
	// well as the spelling: the scan consumes the document's prefix, so a
	// broken replay would leave the assessment nothing to read.
	for _, c := range []struct {
		args        []string
		stdin       string
		code        int
		stdout      string
		stdoutMatch string
		stderrMatch string
	}{
		{args: []string{"parse", "testdata/order.xsd"}, code: 0, stdout: orderSummary},
		{args: []string{"parse", "-q", "testdata/order.xsd"}, code: 0},
		{args: []string{"parse", "testdata/broken.xsd"}, code: 1, stderrMatch: "[src-resolve]"},
		{args: []string{"parse", "testdata/nosuch.xsd"}, code: 2, stderrMatch: "no such file or directory"},
		{args: []string{"parse"}, code: 2, stderrMatch: "goxsd8: parse: no schema given"},
		// The misplaced flag, through the shipped binary: the summary -q asked
		// to suppress must not reach stdout ahead of the diagnosis (#1290).
		{args: []string{"parse", "testdata/order.xsd", "-q"}, code: 2,
			stderrMatch: "-q stands after a positional argument"},
		{args: []string{"validate", "-schema", orderSchema, validInstance}, code: 0,
			stderrMatch: "goxsd8: validate: instances=1 clean=1 undecided=0 invalid=0 faulted=0\n"},
		{args: []string{"validate", "-q", "-schema", orderSchema, validInstance}, code: 0},
		{args: []string{"validate", "-schema", orderSchema, invalidInstance}, code: 1,
			stdoutMatch: invalidInstance + ":5:11: [cvc-attribute]",
			stderrMatch: "goxsd8: validate: instances=1 clean=0 undecided=0 invalid=1 faulted=0\n"},
		{args: []string{"validate", "-schema", "testdata/broken.xsd", validInstance}, code: 3,
			stderrMatch: "[src-resolve]"},
		{args: []string{"validate", "-schema", orderSchema, "testdata/nosuch.xml"}, code: 2,
			stderrMatch: "no such file or directory"},
		{args: []string{"validate"}, code: 2, stderrMatch: "goxsd8: validate: no schema given"},
		{args: []string{"validate", "-q", "-format", "xml", "-schema", orderSchema, "-"},
			stdin: readFixture(t, validInstance), code: 0},
		{args: []string{"validate", "-q", "-format", "xml", "-schema", orderSchema, "-"},
			stdin: readFixture(t, invalidInstance), code: 1, stdoutMatch: "-:5:11: [cvc-attribute]"},
		// - names no source format once xml and json are both assessed, so
		// without -format it exits 2 asking for one, whatever it holds (#2403).
		{args: []string{"validate", "-schema", orderSchema, "-"},
			stdin: readFixture(t, validInstance), code: 2, stderrMatch: "-: standard input has no extension to name a source format"},
		{args: []string{"validate", "-schema", orderSchema, "-"},
			stdin: readFixture(t, invalidJSON), code: 2, stderrMatch: "-: standard input has no extension to name a source format"},
		{args: []string{"validate", "-q", "-format", "json", "-schema", orderSchema, "-"},
			stdin: readFixture(t, validJSON), code: 0},
		{args: []string{"validate", "-q", "-format", "json", "-schema", orderSchema, "-"},
			stdin: readFixture(t, invalidJSON), code: 1, stdoutMatch: "-:1:19: [cvc-attribute]"},
		// gen's outcomes through the shipped binary; gen_test.go is the matrix.
		{args: []string{"gen", "-schema", flatFixture, "-out", filepath.Join(moduleTempDir(t), "flat")}, code: 0},
		{args: []string{"gen", "-schema", "testdata/broken.xsd", "-out", filepath.Join(moduleTempDir(t), "broken")}, code: 1,
			stderrMatch: "[src-resolve]"},
		{args: []string{"gen", "-schema", flatFixture}, code: 2,
			stderrMatch: "goxsd8: gen: -schema " + flatFixture + " stands without its -out"},
	} {
		stdout, stderr, code := runBinaryStdin(t, bin, c.args, c.stdin)
		if code != c.code {
			t.Errorf("%s %q = %d, want %d (stderr %q)", bin, c.args, code, c.code, stderr)
		}
		if c.stdoutMatch == "" && stdout != c.stdout {
			t.Errorf("%s %q stdout = %q, want %q", bin, c.args, stdout, c.stdout)
		}
		if c.stdoutMatch != "" && !strings.Contains(stdout, c.stdoutMatch) {
			t.Errorf("%s %q stdout = %q, want it to contain %q", bin, c.args, stdout, c.stdoutMatch)
		}
		if c.stderrMatch == "" && stderr != "" {
			t.Errorf("%s %q stderr = %q, want empty", bin, c.args, stderr)
		}
		if c.stderrMatch != "" && !strings.Contains(stderr, c.stderrMatch) {
			t.Errorf("%s %q stderr = %q, want it to contain %q", bin, c.args, stderr, c.stderrMatch)
		}
	}
}

// readFixture returns the bytes of a testdata file, for the rows that feed one
// to the binary's standard input instead of naming it.
func readFixture(t *testing.T, path string) string {
	t.Helper()
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

// runBinary runs bin with args and an empty standard input.
func runBinary(t *testing.T, bin string, args []string) (string, string, int) {
	t.Helper()
	return runBinaryStdin(t, bin, args, "")
}

// runBinaryStdin runs bin with args and stdin, and returns its stdout, stderr
// and exit code. A non-zero exit is an expected outcome here, not a test
// failure — only a failure to run the binary at all is.
func runBinaryStdin(t *testing.T, bin string, args []string, stdin string) (string, string, int) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	cmd := exec.Command(bin, args...)
	cmd.Stdin = strings.NewReader(stdin)
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	var ee *exec.ExitError
	if err != nil && !errors.As(err, &ee) {
		t.Fatalf("%s %q: %v", bin, args, err)
	}
	return stdout.String(), stderr.String(), cmd.ProcessState.ExitCode()
}
