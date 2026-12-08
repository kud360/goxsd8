package toggles

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"reflect"
	"slices"
	"testing"

	"github.com/kud360/goxsd8/builtin/strict"
	"github.com/kud360/goxsd8/codec"
	"github.com/kud360/goxsd8/loader"
	"github.com/kud360/goxsd8/parser"
	"github.com/kud360/goxsd8/parser/xmltree"
	"github.com/kud360/goxsd8/xsd"
	"github.com/kud360/goxsd8/xsderr"
)

// parseSchema parses this package's toggles.xsd on strict's backend.
func parseSchema(t testing.TB) *xsd.Schema {
	t.Helper()
	schema, err := parser.Parse("toggles.xsd", parser.WithResolver(loader.Dir(".")), parser.WithBackend(strict.New()))
	if err != nil {
		t.Fatal(err)
	}
	return schema
}

// The start tags the rows open: o binds the default namespace to urn:toggles,
// and xsi the prefixes xsi and xs as well.
const (
	o   = `<toggles xmlns="urn:toggles"`
	xsi = `<toggles xmlns="urn:toggles" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance" xmlns:xs="http://www.w3.org/2001/XMLSchema"`
)

// documentRow is one document TestDecodeToggles compares DecodeToggles and
// codec.Decode on, and codec.Decode[Toggles]'s outcome on it, as
// codecOutcome names it.
type documentRow struct {
	doc, codec string
}

// documentRows are the valid documents (codec ""), then one invalid document
// per leaf rule and position, then one per structural outcome
// codec.Decode[Toggles] gives toggles, each row holding codec's first
// violation rule, "xml-wf" for the ill-formed one and "decline" for the
// declined one. The valid ones hold the whiteSpace a collapse removes, in
// on's content and in level's value, and each of level's bounds; the leaf
// rows charge on's cvc-datatype-valid and level's cvc-pattern-valid,
// cvc-maxInclusive-valid and cvc-minInclusive-valid, which codec reports
// under cvc-type and cvc-attribute.
var documentRows = []documentRow{
	{o + ` level="12"><on>true</on><on>0</on></toggles>`, ""},
	{o + ` level=" 12 "><on> 1 </on></toggles>`, ""},
	{o + ` level="+1"><on>` + "\nfalse\t" + `</on></toggles>`, ""},
	{o + ` level="&#9;-128&#10;"><on>t<!-- c -->rue</on><on>&#x31;</on></toggles>`, ""},
	{o + ` level="127">` + "\n  <on>false</on>\n  <on><![CDATA[1]]></on>\n</toggles>", ""},
	{xsi + ` xsi:schemaLocation="urn:toggles toggles.xsd"><on xsi:noNamespaceSchemaLocation="x">true</on></toggles>`, ""},
	{o + `><on>yes</on></toggles>`, "cvc-type"},
	{o + `><on> </on></toggles>`, "cvc-type"},
	{o + ` level="1.0"><on>true</on></toggles>`, "cvc-attribute"},
	{o + ` level="128"><on>true</on></toggles>`, "cvc-attribute"},
	{o + ` level="-129"><on>true</on></toggles>`, "cvc-attribute"},
	{o + `></toggles>`, "cvc-complex-content"},
	{o + ` foo="1"><on>true</on></toggles>`, "cvc-complex-type"},
	{o + `>t<on>true</on></toggles>`, "cvc-complex-type"},
	{`<other xmlns="urn:toggles"><on>true</on></other>`, "cvc-assess-elt"},
	{o + `><other/></toggles>`, "cvc-complex-content"},
	{xsi + ` xsi:nil="true"/>`, "cvc-elt"},
	{xsi + `><on xsi:nil="true"/></toggles>`, "cvc-elt"},
	{o + `><on><b/></on></toggles>`, "cvc-type"},
	{o + `><on foo="1">true</on></toggles>`, "cvc-type"},
	{o + `><on>true</on>`, "xml-wf"},
	{xsi + `><on xsi:type="xs:boolean">1</on></toggles>`, "decline"},
}

// validRows and invalidRows are documentRows' valid and invalid documents,
// the figures TestDecodeToggles quotes.
const validRows, invalidRows = 6, 16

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

// checkEntry fails unless DecodeToggles keeps on doc both arms of the entry
// contract package codegen's doc states under "The Emitter seam", and
// reports whether DecodeToggles decided doc.
func checkEntry(t testing.TB, schema *xsd.Schema, doc []byte) bool {
	t.Helper()
	got, err := DecodeToggles(doc)
	if err != nil {
		if !errors.Is(err, errors.ErrUnsupported) || !reflect.DeepEqual(got, Toggles{}) {
			t.Errorf("%q: DecodeToggles = (%+v, %v), want the zero Toggles and an error wrapping errors.ErrUnsupported", doc, got, err)
		}
		return false
	}
	want, cerr := codec.Decode[Toggles](schema, strict.New(), doc)
	if cerr != nil || !reflect.DeepEqual(got, *want) {
		t.Errorf("%q: DecodeToggles decides %+v, codec.Decode[Toggles] gives (%+v, %v)", doc, got, want, cerr)
	}
	return true
}

// TestDecodeToggles holds DecodeToggles to codec.Decode[Toggles] on strict's
// backend over documentRows, distinct documents: each of its validRows valid
// documents is decided and each of its invalidRows invalid ones undecided,
// codec.Decode[Toggles]'s outcome on each being the row's.
func TestDecodeToggles(t *testing.T) {
	schema := parseSchema(t)
	docs := make([]string, len(documentRows))
	for i, row := range documentRows {
		docs[i] = row.doc
	}
	if distinct := len(slices.Compact(slices.Sorted(slices.Values(docs)))); distinct != len(documentRows) {
		t.Fatalf("%d distinct documents among %d rows", distinct, len(documentRows))
	}
	var decided, undecided int
	for _, row := range documentRows {
		_, err := codec.Decode[Toggles](schema, strict.New(), []byte(row.doc))
		if got := codecOutcome(err); got != row.codec {
			t.Errorf("%q: codec.Decode[Toggles]'s outcome is %q, the row says %q", row.doc, got, row.codec)
		}
		isDecided := checkEntry(t, schema, []byte(row.doc))
		switch {
		case row.codec == "" && isDecided:
			decided++
		case row.codec == "":
			t.Errorf("%q: DecodeToggles does not decide a document codec.Decode[Toggles] decodes", row.doc)
		case !isDecided:
			undecided++
		}
	}
	if decided != validRows || undecided != invalidRows || len(documentRows) != validRows+invalidRows {
		t.Errorf("%d rows, %d valid decided and %d invalid undecided, want %d and %d", len(documentRows), decided, undecided, validRows, invalidRows)
	}
	t.Logf("%d valid rows decided of %d; %d invalid rows undecided of %d", decided, validRows, undecided, invalidRows)
}

// FuzzDecodeToggles runs checkEntry on fuzzed documents from documentRows'.
func FuzzDecodeToggles(f *testing.F) {
	for _, row := range documentRows {
		f.Add([]byte(row.doc))
	}
	schema := parseSchema(f)
	f.Fuzz(func(t *testing.T, doc []byte) {
		checkEntry(t, schema, doc)
	})
}

// outcome is one path's answer for a lexical: accepted with its value, or
// rejected under rule, which is empty for an error that is no rejection.
type outcome struct {
	accepted bool
	value    string
	rule     xsderr.Rule
}

// outcomeOf is the outcome of a value v and error err: its rejection's rule
// is the *xsderr.Error's Rule.
func outcomeOf[T any](v T, err error) outcome {
	if err == nil {
		return outcome{accepted: true, value: fmt.Sprint(v)}
	}
	var xe *xsderr.Error
	if !errors.As(err, &xe) {
		return outcome{}
	}
	return outcome{rule: xe.Rule}
}

// escaped is lexical with each character escaped, so that it is the
// character content, or the attribute value, of the element holding it.
func escaped(t testing.TB, lexical string) string {
	t.Helper()
	var b bytes.Buffer
	if err := xml.EscapeText(&b, []byte(lexical)); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

// runtimeOutcome is codec.Decode[Toggles]'s outcome on doc: its rejection's
// rule is the inner rule of its one violation's chain, whose own rule is
// wrapper, read from the value field holds.
func runtimeOutcome(t testing.TB, schema *xsd.Schema, doc string, wrapper xsderr.Rule, field func(Toggles) any) outcome {
	t.Helper()
	v, err := codec.Decode[Toggles](schema, strict.New(), []byte(doc))
	if err == nil {
		return outcome{accepted: true, value: fmt.Sprint(field(*v))}
	}
	violations := codec.ViolationsOf(err)
	var inner *xsderr.Error
	if len(violations) != 1 || violations[0].Rule != wrapper || !errors.As(violations[0].Err, &inner) {
		return outcome{}
	}
	return outcome{rule: inner.Rule}
}

// leaf is one staged function of the fast file and the position codec reads
// its lexicals in.
type leaf struct {
	name string
	// fast is the staged function's outcome for lexical.
	fast func(lexical string) outcome
	// runtime is codec.Decode[Toggles]'s outcome on the document holding
	// lexical in the leaf's position.
	runtime func(t testing.TB, schema *xsd.Schema, lexical string) outcome
	// seeds are the lexicals TestLeafParity compares the two on.
	seeds []string
}

// booleanSeeds are xs:boolean's lexicals, whiteSpace and case variants, and
// U+00A0, which whiteSpace does not normalise.
var booleanSeeds = []string{
	"true", "false", "1", "0", " true ", "\ttrue\n", "\r\nfalse\t", " 1 ",
	"TRUE", "True", "yes", "", " ", "t rue", "1 0", "2", "+1", "01", "\u00a0true",
}

// byteSeeds are xs:byte's bounds and each bound ±1, signs, whiteSpace, and
// lexicals xs:integer's pattern rejects.
var byteSeeds = []string{
	"-129", "-128", "-127", "126", "127", "128", "0", "+5", "-0", "007", " 5 ", "\t-7\n",
	"", " ", "+", "-", "1.0", "1e2", "1 2", "x", "99999999999999999999", "\u00a05",
}

// leaves are the fast file's staged functions: decodeTogglesOn, which maps
// on's content, and decodeTogglesLevel, which maps level's value.
var leaves = []leaf{
	{
		name: "decodeTogglesOn",
		fast: func(lexical string) outcome { return outcomeOf(decodeTogglesOn([]byte(lexical))) },
		runtime: func(t testing.TB, schema *xsd.Schema, lexical string) outcome {
			return runtimeOutcome(t, schema, o+`><on>`+escaped(t, lexical)+`</on></toggles>`, "cvc-type", func(v Toggles) any { return v.On[0] })
		},
		seeds: booleanSeeds,
	},
	{
		name: "decodeTogglesLevel",
		fast: func(lexical string) outcome { return outcomeOf(decodeTogglesLevel([]byte(lexical))) },
		runtime: func(t testing.TB, schema *xsd.Schema, lexical string) outcome {
			return runtimeOutcome(t, schema, o+` level="`+escaped(t, lexical)+`"><on>true</on></toggles>`, "cvc-attribute", func(v Toggles) any { return *v.Level })
		},
		seeds: byteSeeds,
	},
}

// TestLeafParity holds each staged function to codec.Decode[Toggles] on
// strict's backend over its seeds: each lexical one accepts the other
// accepts, mapped to the same value, and each one rejects the other rejects
// under the same rule, the staged function's own and the inner rule of
// codec's one violation.
func TestLeafParity(t *testing.T) {
	schema := parseSchema(t)
	for _, l := range leaves {
		var accepted, rejected int
		for _, lexical := range l.seeds {
			f, r := l.fast(lexical), l.runtime(t, schema, lexical)
			if f != r || !f.accepted && f.rule == "" {
				t.Errorf("%s %q: the staged function answers %+v, codec.Decode %+v", l.name, lexical, f, r)
			}
			if f.accepted {
				accepted++
				continue
			}
			rejected++
		}
		t.Logf("%s: %d seeds, %d accepted and %d rejected, each alike", l.name, len(l.seeds), accepted, rejected)
	}
}

// allocsDocument is the document TestDecodeAllocs measures DecodeToggles and
// codec.Decode[Toggles] on: two on children and level's value.
const allocsDocument = o + ` level="12"><on>true</on><on>0</on></toggles>`

// The testing.AllocsPerRun figures TestDecodeAllocs pins on allocsDocument:
// entryAllocs is DecodeToggles'; readerAllocs is the Reader's alone, NewReader
// and Token to io.EOF; dataAllocs is the Data read of every CharData Token
// gave; contentAllocs is the content buffer DecodeToggles appends on's
// character data into and decodeTogglesOn maps; and conversionAllocs is
// decodeTogglesLevel given []byte(level's value) beyond it given that slice
// made outside the measurement.
const entryAllocs, readerAllocs, dataAllocs, contentAllocs, conversionAllocs = 61, 57, 0, 1, 1

// TestDecodeAllocs pins DecodeToggles' allocations on allocsDocument at
// entryAllocs, below codec.Decode[Toggles]'s on the same document, the
// schema and backend built and the data made outside the measurement, and the
// shares of that figure readerAllocs, dataAllocs, contentAllocs and
// conversionAllocs state.
func TestDecodeAllocs(t *testing.T) {
	schema := parseSchema(t)
	backend := strict.New()
	data := []byte(allocsDocument)
	fast := testing.AllocsPerRun(1000, func() { _, _ = DecodeToggles(data) })
	runtime := testing.AllocsPerRun(1000, func() { _, _ = codec.Decode[Toggles](schema, backend, data) })
	if fast != entryAllocs || fast >= runtime {
		t.Errorf("DecodeToggles: %v allocs/run, want %d, below codec.Decode[Toggles]'s %v", fast, entryAllocs, runtime)
	}
	var chars []*xmltree.CharData
	var level string
	reader := testing.AllocsPerRun(1000, func() {
		chars = chars[:0]
		r := xmltree.NewReader("", bytes.NewReader(data))
		for {
			n, err := r.Token()
			if err != nil {
				if !errors.Is(err, io.EOF) {
					t.Fatal(err)
				}
				return
			}
			switch n := n.(type) {
			case *xmltree.CharData:
				chars = append(chars, n)
			case *xmltree.StartElement:
				for _, a := range n.Attributes() {
					level = a.Value()
				}
			}
		}
	})
	reads := testing.AllocsPerRun(1000, func() {
		for _, c := range chars {
			_ = c.Data()
		}
	})
	content := testing.AllocsPerRun(1000, func() {
		var content []byte
		for _, c := range chars {
			content = append(content[:0], c.Data()...)
			_, _ = decodeTogglesOn(content)
		}
	})
	value := []byte(level)
	converted := testing.AllocsPerRun(1000, func() { _, _ = decodeTogglesLevel([]byte(level)) })
	unconverted := testing.AllocsPerRun(1000, func() { _, _ = decodeTogglesLevel(value) })
	for _, s := range []struct {
		name      string
		got, want float64
	}{
		{"reader", reader, readerAllocs},
		{"Data", reads, dataAllocs},
		{"content", content, contentAllocs},
		{"conversion", converted - unconverted, conversionAllocs},
	} {
		if s.got != s.want {
			t.Errorf("%s: %v allocs/run, want %v", s.name, s.got, s.want)
		}
	}
	t.Logf("%s: DecodeToggles %v allocs/run, codec.Decode[Toggles] %v; of DecodeToggles', the Reader %v, Data %v, content %v, []byte(level's value) %v", allocsDocument, fast, runtime, reader, reads, content, converted-unconverted)
}

// togglesName is the expanded name of toggles.xsd's element toggles, the name
// codec.Append writes a Toggles under.
var togglesName = xsd.QName{Space: "urn:toggles", Local: "toggles"}

// prefix is what each dst checkAppend passes holds, with spare capacity
// after it.
const prefix = "PRE"

// level returns a pointer to n, a Toggles' Level.
func level(n int8) *int8 { return &n }

// valueRow is one Toggles TestAppendToggles compares AppendToggles and
// codec.Append on, and whether codec.Append writes it.
type valueRow struct {
	v       Toggles
	written bool
}

// valueRows are true and false on, alone and together, with no level and
// with level's bounds, -1 and 0, then the values codec writes nothing for: a
// nil On and an empty one, the last with a level.
var valueRows = []valueRow{
	{Toggles{On: []bool{true}}, true},
	{Toggles{On: []bool{false}}, true},
	{Toggles{On: []bool{true, false, true}}, true},
	{Toggles{On: []bool{false}, Level: level(-128)}, true},
	{Toggles{On: []bool{true}, Level: level(127)}, true},
	{Toggles{On: []bool{true, false}, Level: level(0)}, true},
	{Toggles{On: []bool{false}, Level: level(-1)}, true},
	{Toggles{}, false},
	{Toggles{On: []bool{}}, false},
	{Toggles{Level: level(5)}, false},
}

// valueWritten and valueUnwritten are valueRows' written and unwritten
// values, the figures TestAppendToggles quotes.
const valueWritten, valueUnwritten = 7, 3

// checkAppend fails unless AppendToggles keeps on v both arms of the entry
// contract package codegen's doc states under "The Emitter seam", a dst
// holding prefix passed, and reports whether AppendToggles wrote v.
func checkAppend(t testing.TB, schema *xsd.Schema, v Toggles) bool {
	t.Helper()
	dst := append(make([]byte, 0, 64), prefix...)
	got, err := AppendToggles(dst, v)
	if err != nil {
		if !errors.Is(err, errors.ErrUnsupported) || string(got) != prefix {
			t.Errorf("%+v: AppendToggles = (%q, %v), want dst unextended and an error wrapping errors.ErrUnsupported", v, got, err)
		}
		return false
	}
	want, cerr := codec.Append(nil, schema, strict.New(), togglesName, v)
	if cerr != nil || string(got) != prefix+string(want) {
		t.Errorf("%+v: AppendToggles gives %q, a dst holding %q passed; codec.Append gives (%q, %v)", v, got, prefix, want, cerr)
	}
	return true
}

// TestAppendToggles holds AppendToggles to codec.Append on strict's backend
// over valueRows: each row's written is codec.Append's verdict, and its
// valueWritten written values are each written and its valueUnwritten others
// each unwritten.
func TestAppendToggles(t *testing.T) {
	schema := parseSchema(t)
	var written, unwritten int
	for _, row := range valueRows {
		if _, err := codec.Append(nil, schema, strict.New(), togglesName, row.v); (err == nil) != row.written {
			t.Errorf("%+v: codec.Append's error is %v, the row says written %v", row.v, err, row.written)
		}
		isWritten := checkAppend(t, schema, row.v)
		switch {
		case row.written && isWritten:
			written++
		case row.written:
			t.Errorf("%+v: AppendToggles does not write a value codec.Append writes", row.v)
		case !isWritten:
			unwritten++
		}
	}
	if written != valueWritten || unwritten != valueUnwritten || len(valueRows) != valueWritten+valueUnwritten {
		t.Errorf("%d rows, %d written values written and %d unwritten ones unwritten, want %d and %d", len(valueRows), written, unwritten, valueWritten, valueUnwritten)
	}
	t.Logf("%d written values written of %d; %d unwritten values unwritten of %d", written, valueWritten, unwritten, valueUnwritten)
}

// FuzzAppendToggles runs checkAppend on fuzzed Toggles: On holds the low n
// bits of bits, n modulo 4, each a bool, nil for 0, and Level is l where
// hasLevel holds and nil otherwise.
func FuzzAppendToggles(f *testing.F) {
	f.Add(uint8(1), uint8(1), false, int8(0))
	f.Add(uint8(3), uint8(5), true, int8(-128))
	f.Add(uint8(0), uint8(0), true, int8(127))
	schema := parseSchema(f)
	f.Fuzz(func(t *testing.T, n, bits uint8, hasLevel bool, l int8) {
		var v Toggles
		for i := range n % 4 {
			v.On = append(v.On, bits>>i&1 == 1)
		}
		if hasLevel {
			v.Level = &l
		}
		checkAppend(t, schema, v)
	})
}

// appendAllocs is the testing.AllocsPerRun figure of AppendToggles on the
// Toggles holding on true and false and level 12, into a dst of capacity
// 4096.
const appendAllocs = 0

// TestAppendAllocs pins AppendToggles' allocations on the Toggles holding on
// true and false and level 12, into a dst of capacity 4096, at appendAllocs,
// below codec.Append's on the same value and dst, the value and dst made and
// the schema and backend built outside the measurement.
func TestAppendAllocs(t *testing.T) {
	schema := parseSchema(t)
	backend := strict.New()
	v := Toggles{On: []bool{true, false}, Level: level(12)}
	dst := make([]byte, 0, 4096)
	fast := testing.AllocsPerRun(1000, func() { _, _ = AppendToggles(dst, v) })
	runtime := testing.AllocsPerRun(1000, func() { _, _ = codec.Append(dst, schema, backend, togglesName, v) })
	if fast != appendAllocs || fast >= runtime {
		t.Errorf("AppendToggles: %v allocs/run, want %d, below codec.Append's %v", fast, appendAllocs, runtime)
	}
	t.Logf("Toggles{true, false; 12}: AppendToggles %v allocs/run, codec.Append %v", fast, runtime)
}
