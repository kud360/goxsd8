package samenames

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/kud360/goxsd8/builtin/strict"
	"github.com/kud360/goxsd8/codec"
	"github.com/kud360/goxsd8/loader"
	"github.com/kud360/goxsd8/parser"
	"github.com/kud360/goxsd8/xsd"
	"github.com/kud360/goxsd8/xsderr"
)

// parseSchema parses this package's samenames.xsd on strict's backend.
func parseSchema(t testing.TB) *xsd.Schema {
	t.Helper()
	schema, err := parser.Parse("samenames.xsd", parser.WithResolver(loader.Dir(".")), parser.WithBackend(strict.New()))
	if err != nil {
		t.Fatal(err)
	}
	return schema
}

// contentRow is one content TestDecode compares an entry and codec.Decode
// on, inside a document element of the entry's declaration, and
// codec.Decode's outcome on that document, as codecOutcome names it: "" for
// a valid one, and otherwise the rule of codec's first violation.
type contentRow struct {
	content, codec string
}

// document is the document whose element, local in urn:samenames, holds content,
// binding the prefix xsi.
func document(local, content string) []byte {
	return []byte(`<` + local + ` xmlns="urn:samenames" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance">` + content + `</` + local + `>`)
}

// The children the rows string together: z a local declaration's, h, hm and ha
// top-level ones', and x of no declaration.
const (
	z  = `<z>6</z>`
	x  = `<x/>`
	h  = `<h>10</h>`
	hm = `<hm>11</hm>`
	ha = `<ha>12</ha>`
)

// partial is codec's outcome on content outside a type's content model.
const partial = "cvc-complex-content"

// openMemberRows are openMember's contents, (ref h, z, ha) interleaved with any
// skip: the entry decides the first two where openAttributes reports the name of
// ha, which h's particle takes there, as another particle's.
var openMemberRows = []contentRow{
	{ha + hm + z + ha, "cvc-elt"},
	{z + ha + hm + z + ha, "cvc-elt"},
	{hm + z + ha, ""},
	{h + x + z + x + ha + x, ""},
	{hm + z, partial},
}

// codecOutcome names err, codec.Decode's error: "" for none, "decline" for a
// *codec.DeclineError, the Rule of its first violation for a charged
// instance, the Rule of an *xsderr.Error for a source fault, and the text of
// any other error.
func codecOutcome(err error) string {
	var decline *codec.DeclineError
	var source *xsderr.Error
	switch violations := codec.ViolationsOf(err); {
	case err == nil:
		return ""
	case errors.As(err, &decline):
		return "decline"
	case len(violations) > 0:
		return string(violations[0].Rule)
	case errors.As(err, &source):
		return string(source.Rule)
	}
	return err.Error()
}

// checkEntry fails unless decode, the entry DecodeT, keeps on doc both arms
// of the entry contract package codegen's doc states under "The Emitter
// seam", codec.Decode called with options, and reports whether decode decided
// doc.
func checkEntry[T any](t testing.TB, schema *xsd.Schema, decode func([]byte) (T, error), options []codec.Option, doc []byte) bool {
	t.Helper()
	got, err := decode(doc)
	if err != nil {
		var zero T
		if !errors.Is(err, errors.ErrUnsupported) || !reflect.DeepEqual(got, zero) {
			t.Errorf("%q: the entry of %T answers (%+v, %v), want the zero value and an error wrapping errors.ErrUnsupported", doc, got, got, err)
		}
		return false
	}
	want, cerr := codec.Decode[T](schema, strict.New(), doc, options...)
	if cerr != nil || !reflect.DeepEqual(got, *want) {
		t.Errorf("%q: the entry of %T decides %+v, codec.Decode gives (%+v, %v)", doc, got, got, want, cerr)
	}
	return true
}

// entry is one declaration's entry under test: the local name of its document
// element; its rows; around, the content TestDecodeWords puts each word of
// letters in, in place of its "%"; open, whether its type has an {open content},
// under which the entry leaves some document codec.Decode decodes undecided; and
// check, which runs checkEntry on doc and names codec.Decode's outcome on it.
type entry struct {
	local   string
	rows    []contentRow
	around  string
	letters []string
	open    bool
	check   func(t testing.TB, schema *xsd.Schema, doc []byte) (decided bool, outcome string)
}

// entryOf is the entry of decode, the Decode function of T, codec.Decode called
// with options.
func entryOf[T any](local string, decode func([]byte) (T, error), rows []contentRow, around string, letters []string, options ...codec.Option) entry {
	return entry{local, rows, around, letters, strings.HasPrefix(local, "open"), func(t testing.TB, schema *xsd.Schema, doc []byte) (bool, string) {
		_, err := codec.Decode[T](schema, strict.New(), doc, options...)
		return checkEntry(t, schema, decode, options, doc), codecOutcome(err)
	}}
}

// entries are the entries of the declarations of samenames.xsd that give a name
// to two particles, in its order.
var entries = []entry{
	entryOf("openMember", DecodeOpenMember, openMemberRows, "%", []string{h, hm, ha, z, x}, codec.WithBranches[HSubstitutionGroup](HSubstitutionGroupH{}, HSubstitutionGroupHm{})),
}

// TestDecode holds each entry to codec.Decode on strict's backend over its own
// rows: each row's codec outcome is codec.Decode's, each valid document is
// decided to codec.Decode's value and each invalid one undecided.
func TestDecode(t *testing.T) {
	schema := parseSchema(t)
	for _, e := range entries {
		for _, row := range e.rows {
			doc := document(e.local, row.content)
			decided, outcome := e.check(t, schema, doc)
			if outcome != row.codec {
				t.Errorf("%q: codec.Decode's outcome is %q, the row says %q", doc, outcome, row.codec)
			}
			if decided != (row.codec == "") {
				t.Errorf("%q: %s's entry decides it: %t; the row's outcome is %q", doc, e.local, decided, row.codec)
			}
		}
	}
}

// words returns every string of at most n of letters, "" first.
func words(letters []string, n int) []string {
	all, last := []string{""}, []string{""}
	for range n {
		var next []string
		for _, w := range last {
			for _, l := range letters {
				next = append(next, w+l)
			}
		}
		all, last = append(all, next...), next
	}
	return all
}

// TestDecodeWords holds each entry to codec.Decode over every word of at most
// four of its letters in its around: none decides a document codec.Decode
// charges, or to another value, and none but one whose type has an {open
// content} leaves undecided one codec.Decode decodes.
func TestDecodeWords(t *testing.T) {
	schema := parseSchema(t)
	for _, e := range entries {
		var decodes, undecided int
		for _, word := range words(e.letters, 4) {
			doc := document(e.local, strings.ReplaceAll(e.around, "%", word))
			decided, outcome := e.check(t, schema, doc)
			if outcome != "" {
				continue
			}
			decodes++
			if decided {
				continue
			}
			undecided++
			if !e.open {
				t.Errorf("%q: %s's entry does not decide a document codec.Decode decodes", doc, e.local)
			}
		}
		if decodes == undecided {
			t.Errorf("%s: its entry decides none of the %d words codec.Decode decodes", e.local, decodes)
		}
		t.Logf("%s: codec.Decode decodes %d words, of which the entry leaves %d undecided", e.local, decodes, undecided)
	}
}

// FuzzDecode runs every entry's check on fuzzed documents from every entry's
// rows; an entry leaves a document of another root undecided, which checkEntry
// accepts.
func FuzzDecode(f *testing.F) {
	for _, e := range entries {
		for _, row := range e.rows {
			f.Add(document(e.local, row.content))
		}
	}
	schema := parseSchema(f)
	f.Fuzz(func(t *testing.T, doc []byte) {
		for _, e := range entries {
			e.check(t, schema, doc)
		}
	})
}
