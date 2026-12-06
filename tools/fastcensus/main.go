// Command fastcensus measures M10's generated fast path over the W3C suite:
// of the instance cases `go tool encodecensus` counts decoded, how many
// reach a generated Decode<N> that returns a value equal to codec.Decode's,
// how many punt with errors.ErrUnsupported, how many find no Decode<N> for
// their type, and how many disagree with codec.Decode each other way, every
// one of them a defect; and the punts and the cases without an entry,
// counted by their declaration's shape and largest first. It is M10's
// measure of the fast path, as encodecensus is of encode.
//
// Package codeccensus owns the population, the assembly and the drivers the
// census runs, its Generate given the strict backend so that each package
// holds its fast file; this command owns the report. assess.DriveFast's doc
// states which cases the census reads and how, assess.FastSummary's the row
// each lands in, the report printing one count per row, and assess.Shape's
// the key the table counts a punt or a case without an entry under.
//
// Usage:
//
//	go tool fastcensus [-paths] [dir]
//
// dir defaults to the suite at [suiteroot.Default]. -paths adds, after the
// caveats, the IDs of the cases under each row of the table, in the table's
// order, then under each of the two defect counts. A case is named by its
// conformance.CatalogEntry ID, and each list is in byte order of those IDs,
// whichever driver read each case. An absent suite is a supported mode, not
// a failure: the tool says so, names the command that initializes it, and
// exits 0. It exits 0 for a completed census whatever it finds, and 2 for an
// operational error.
package main

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"slices"

	"github.com/kud360/goxsd8/tools/internal/codeccensus"
	"github.com/kud360/goxsd8/tools/internal/codeccensus/assess"
	"github.com/kud360/goxsd8/tools/internal/suiteroot"
)

// usage is printed for any argument the tool cannot act on.
const usage = "usage: fastcensus [-paths] [dir]; -paths lists the cases under each shape and each defect count"

func main() {
	if err := run(os.Stdout, os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "fastcensus: %v\n", err)
		os.Exit(2)
	}
}

// run drives the census end to end, codeccensus.Walk's work and then the
// report. It takes its destination and arguments so a test can drive the
// whole command without a subprocess of its own.
func run(stdout io.Writer, args []string) error {
	flags := flag.NewFlagSet("fastcensus", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	withPaths := flags.Bool("paths", false, "list the cases under each shape and each defect count")
	if err := flags.Parse(args); err != nil {
		return fmt.Errorf("%w\n%s", err, usage)
	}
	if flags.NArg() > 1 {
		return errors.New(usage)
	}
	root := suiteroot.Default
	if flags.NArg() == 1 {
		root = flags.Arg(0)
	}
	var rep report
	pop, present, err := codeccensus.Walk(stdout, "fastcensus", root, rep.merge)
	if !present || err != nil {
		return err
	}
	rep.Population = pop
	return printReport(stdout, rep, *withPaths)
}

// report is what the census found: Walk's population and the drivers'
// merged summary. Neither the decoded count nor a table count is stored:
// the one is the sum of every row, the others of the tallies' case lists'
// lengths (STYLE D3).
type report struct {
	codeccensus.Population
	sum assess.FastSummary
}

// merge adds one driver's summary to r: its two tables by
// codeccensus.MergeTallies, and its defect counts' case lists concatenated.
func (r *report) merge(s assess.FastSummary) {
	r.sum.Equal += s.Equal
	r.sum.NoEntry = codeccensus.MergeTallies(r.sum.NoEntry, s.NoEntry)
	r.sum.Punted = codeccensus.MergeTallies(r.sum.Punted, s.Punted)
	r.sum.Unequal = append(r.sum.Unequal, s.Unequal...)
	r.sum.Failed = append(r.sum.Failed, s.Failed...)
}

// count is the number of cases tallies hold.
func count(tallies []assess.Tally) int {
	n := 0
	for _, t := range tallies {
		n += len(t.Cases)
	}
	return n
}

// defects are the two defect counts, each with its label, in the order the
// report prints them and -paths lists their cases.
func (r report) defects() []defect {
	return []defect{
		{unequalLabel, r.sum.Unequal},
		{failedLabel, r.sum.Failed},
	}
}

// defect is one defect count: its label and its cases.
type defect struct {
	label string
	cases []string
}

// decoded is the population's size: every row's count summed.
func (r report) decoded() int {
	n := r.sum.Equal + count(r.sum.NoEntry) + count(r.sum.Punted)
	for _, d := range r.defects() {
		n += len(d.cases)
	}
	return n
}

// The labels of the defect counts, each printed on its count's line and over
// its -paths list.
const (
	unequalLabel = "fast-decoded unequal"
	failedLabel  = "fast error, codec decodes"
)

// puntedPrefix opens a table row of punted cases, setting it apart from a
// row of cases without an entry, which the shape alone names.
const puntedPrefix = "Decode<N> punts, "

// table returns the rows of the first-punt table: the cases without an entry
// under their shape, and the punted ones under puntedPrefix and theirs,
// ranked by codeccensus.Ranked.
func (r report) table() []assess.Tally {
	rows := slices.Clone(r.sum.NoEntry)
	for _, t := range r.sum.Punted {
		rows = append(rows, assess.Tally{Construct: puntedPrefix + t.Construct, Cases: t.Cases})
	}
	return codeccensus.Ranked(rows)
}

// caveats are the limits on reading any figure the census prints,
// codeccensus.Caveats among them; the report adds the placeholder's, which
// carries its count.
var caveats = slices.Concat([]string{
	"Defects: \"" + unequalLabel + "\" and \"" + failedLabel + "\" are defects in the generated fast path, each count exact, and any count other than 0 is one to file. A Decode<N> that panics, returns an error that is no errors.ErrUnsupported, or returns one beside a value other than the zero N, counts under \"" + failedLabel + "\".",
	"Population: \"decoded\" is encodecensus' \"decoded\": the cases decodecensus counts decoded into codegen's own type, never the placeholder, less those it counts under \"decoded where validate rejects\"; every other case is outside this census.",
	"Equality: reflect.DeepEqual of Decode<N>'s value and codec.Decode's, as each fast golden's differential compares them, so a nil and an empty slice differ and so does a NaN from itself; codec.Decode is called as decodecensus calls it, under the census's bound branch options and codec.WithURI, where the differential and the entry's contract call it with no option. That a punt's error wraps errors.ErrUnsupported and nothing else is not checked.",
	"No Decode<N>: a case is without an entry where its type's package declares no Decode<N> for the document element's declaration, a nillable declaration's Nillable root among them.",
	"Shapes: a row's key is the declaration's shape, read from its properties (assess.Shape), never the condition codegen's fast admission failed on: one row can hold cases that failed on different conditions, and two cases that failed on one condition can sit in two rows. A punted row's key is its declaration's shape too: the document, not the declaration, punted.",
}, codeccensus.Caveats, []string{
	"No count is a yield: widening admission to a shape exposes each of its cases' next punt, so a row's count bounds from above the cases widening it alone makes fast-decode.",
})

// printReport renders the census: the counts, the table's rows largest
// first, the caveats, and with withPaths the cases under each. A
// bufio.Writer keeps its first write error and Flush returns it, so checking
// Flush checks every write.
func printReport(dst io.Writer, rep report, withPaths bool) error {
	w := bufio.NewWriter(dst)
	_, _ = fmt.Fprintf(w, "fastcensus: %d instance case(s) under %s\n", rep.Considered, rep.Root)
	_, _ = fmt.Fprintf(w, "  schema generates: %d\n", rep.Generates)
	_, _ = fmt.Fprintf(w, "  decoded: %d\n", rep.decoded())
	_, _ = fmt.Fprintf(w, "  fast-decoded equal: %d\n", rep.sum.Equal)
	_, _ = fmt.Fprintf(w, "  punted: %d\n", count(rep.sum.Punted))
	_, _ = fmt.Fprintf(w, "  no Decode<N>: %d\n", count(rep.sum.NoEntry))
	for _, d := range rep.defects() {
		_, _ = fmt.Fprintf(w, "  %s: %d\n", d.label, len(d.cases))
	}
	order := rep.table()
	_, _ = fmt.Fprintf(w, "\n=== First punt, by declaration shape: %d row(s) ===\n", len(order))
	for _, t := range order {
		_, _ = fmt.Fprintf(w, "  %6d  %s\n", len(t.Cases), t.Construct)
	}
	_, _ = fmt.Fprintln(w, "\n=== Caveats ===")
	for _, c := range caveats {
		_, _ = fmt.Fprintf(w, "  - %s\n", c)
	}
	_, _ = fmt.Fprintf(w, "  - %s\n", placeholderCaveat(rep))
	if withPaths {
		printPaths(w, rep, order)
	}
	if err := w.Flush(); err != nil {
		return fmt.Errorf("writing the report: %w", err)
	}
	return nil
}

// printPaths renders the -paths sections: each row's cases, in order's
// order, then each defect count's, each list as the package doc's -paths
// states.
func printPaths(w *bufio.Writer, rep report, order []assess.Tally) {
	_, _ = fmt.Fprintln(w, "\n=== Cases, by declaration shape ===")
	for _, t := range order {
		codeccensus.PrintCases(w, t.Construct, t.Cases)
	}
	_, _ = fmt.Fprintln(w, "\n=== Cases, by defect count ===")
	for _, d := range rep.defects() {
		codeccensus.PrintCases(w, d.label, d.cases)
	}
}

// placeholderCaveat is the caveat on the cases decoded into the placeholder.
func placeholderCaveat(rep report) string {
	return fmt.Sprintf("Placeholder: %d case(s) decode into a placeholder struct, not codegen's type, and are outside this census: "+
		"codegen declares no Decode<N> for them.", rep.Placeholder)
}
