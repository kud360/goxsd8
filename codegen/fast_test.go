package codegen

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/kud360/goxsd8/builtin/strict"
	"github.com/kud360/goxsd8/loader"
	xsdparser "github.com/kud360/goxsd8/parser"
	"github.com/kud360/goxsd8/value"
	"github.com/kud360/goxsd8/xsd"
)

// fastGolden is the committed golden package of the fast emission, whose
// differential_test.go holds its functions to codec.Decode.
var fastGolden = filepath.Join("internal", "fastpath", "boolean")

// TestFastGolden byte-compares what Generate and emitFast write for the golden
// package's boolean.xsd, on strict's backend, with the xsd_gen.go and
// xsd_fast_gen.go committed there (the codec.TestDecodeReadmeOrder pattern),
// and with -update rewrites them first.
func TestFastGolden(t *testing.T) {
	schema, err := xsdparser.Parse("boolean.xsd", xsdparser.WithResolver(loader.Dir(fastGolden)))
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(moduleTempDir(t), "boolean")
	fast, err := emitFast(schema, strict.New(), "boolean", dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range []struct {
		name string
		got  []byte
	}{
		{fileName, generateOne(t, Target{Schema: schema, Dir: dir, Package: "boolean"})},
		{fastFileName, fast},
	} {
		golden := filepath.Join(fastGolden, file.name)
		if *update {
			if err := os.WriteFile(golden, file.got, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		want, err := os.ReadFile(golden)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(file.got, want) {
			t.Errorf("codegen writes for boolean.xsd, which %s must hold byte for byte:\n%s", golden, file.got)
		}
	}
}

// emitterMapping is a value.Backend mapping xs:boolean alone, with strict's
// Parse and Canonical and the Emitter emitter.
type emitterMapping struct{ emitter value.Emitter }

func (b emitterMapping) Mapping(typ xsd.QName) (value.Mapping, bool) {
	if typ != (xsd.QName{Space: xsd.XMLSchemaNS, Local: "boolean"}) {
		return value.Mapping{}, false
	}
	m, _ := strict.New().Mapping(typ)
	m.Emitter = b.emitter
	return m, true
}

// importingEmitter emits strict's boolean function, declaring the imports
// paths.
type importingEmitter []string

func (paths importingEmitter) Emit(target reflect.Type) (string, []string, bool) {
	m, _ := strict.New().Mapping(xsd.QName{Space: xsd.XMLSchemaNS, Local: "boolean"})
	fn, _, ok := m.Emitter.Emit(target)
	return fn, paths, ok
}

// TestEmitFastNone pins the declarations fastFunction emits no function for:
// emitFast returns nil source for a schema holding only such declarations.
func TestEmitFastNone(t *testing.T) {
	const b = `<xs:element name="b" type="xs:boolean"/>`
	for _, tc := range []struct {
		name, body string
		backend    value.Backend
	}{
		{"string", `<xs:element name="s" type="xs:string"/>`, strict.New()},
		{"pattern", `<xs:element name="p"><xs:simpleType><xs:restriction base="xs:boolean"><xs:pattern value="true"/></xs:restriction></xs:simpleType></xs:element>`, strict.New()},
		{"assertion", `<xs:element name="a"><xs:simpleType><xs:restriction base="xs:boolean"><xs:assertion test="$value"/></xs:restriction></xs:simpleType></xs:element>`, strict.New()},
		{"list", `<xs:element name="l"><xs:simpleType><xs:list itemType="xs:boolean"/></xs:simpleType></xs:element>`, strict.New()},
		{"union", `<xs:element name="u"><xs:simpleType><xs:union memberTypes="xs:boolean"/></xs:simpleType></xs:element>`, strict.New()},
		{"complex", `<xs:element name="c"><xs:complexType><xs:simpleContent><xs:extension base="xs:boolean"><xs:attribute name="x"/></xs:extension></xs:simpleContent></xs:complexType></xs:element>`, strict.New()},
		{"abstract", `<xs:element name="b" type="xs:boolean" abstract="true"/>`, strict.New()},
		{"nil Emitter", b, emitterMapping{}},
		{"foreign import", b, value.Override(strict.New(), emitterMapping{importingEmitter{"example.com/x"}})},
	} {
		t.Run(tc.name, func(t *testing.T) {
			schema := parseString(t, `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema">`+tc.body+`</xs:schema>`)
			src, err := emitFast(schema, tc.backend, "p", t.TempDir())
			if err != nil || src != nil {
				t.Errorf("emitFast = (%q, %v), want (nil, nil)", src, err)
			}
		})
	}
}

// TestEmitFastImports pins the import gate's other side: a function importing
// the standard library and xsderr is emitted, each path once and sorted.
func TestEmitFastImports(t *testing.T) {
	schema := parseString(t, `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema"><xs:element name="b" type="xs:boolean"/><xs:element name="c" type="xs:boolean"/></xs:schema>`)
	emitter := importingEmitter{"unicode/utf8", "github.com/kud360/goxsd8/xsderr"}
	src, err := emitFast(schema, value.Override(strict.New(), emitterMapping{emitter}), "p", t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if want := []byte("import (\n\t\"github.com/kud360/goxsd8/xsderr\"\n\t\"unicode/utf8\"\n)\n"); !bytes.Contains(src, want) {
		t.Errorf("emitFast source holds no import block\n%s\nin:\n%s", want, src)
	}
}
