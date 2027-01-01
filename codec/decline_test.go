package codec

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/kud360/goxsd8/builtin/strict"
	"github.com/kud360/goxsd8/validate"
	"github.com/kud360/goxsd8/validate/xmlsrc"
	"github.com/kud360/goxsd8/xsd"
	"github.com/kud360/goxsd8/xsderr"
)

// root declares s:r of an anonymous complex type whose content is body.
func root(body string) string {
	return `<xs:element name="r"><xs:complexType>` + body + `</xs:complexType></xs:element>`
}

// sequenceOf is a root whose content is a sequence of particles.
func sequenceOf(particles string) string {
	return root(`<xs:sequence>` + particles + `</xs:sequence>`)
}

// vStruct is a local element declaration named name, its attributes attrs,
// of an anonymous complex type whose content is a sequence of v, an
// xs:string, so codegen gives it a struct of one field V string.
func vStruct(name, attrs string) string {
	return `<xs:element name="` + name + `"` + attrs + `><xs:complexType><xs:sequence><xs:element name="v" type="xs:string"/></xs:sequence></xs:complexType></xs:element>`
}

// spliced is a sequence alternative of particle alone, which codegen splices
// into a branch struct holding particle's one field. Its word is sequence,
// so beside an element alternative whose field shares that field's shape it
// is in no word group of the choice (wordGroups), so in no tie, and the pair
// declines as one shape.
func spliced(particle string) string {
	return `<xs:sequence>` + particle + `</xs:sequence>`
}

// nillableTables declares s:r, a nillable declaration of two governing types,
// ttTypes' base and num, whose fields codegen's sum wraps branch by branch, a
// shape Decode still declines as nillable; s:r with no kind attribute and the
// content <s:a>x</s:a> is base's, and valid.
const nillableTables = ttTypes + `<xs:element name="r" type="s:base" nillable="true"><xs:alternative test="@kind = 'num'" type="s:num"/></xs:element>`

// TestDecodeDeclines pins declines by constructs of item 5 of Decode's doc: each
// schema and instance is valid, so validation accepts, and Decode returns
// the construct's *DeclineError at the declining element's instance Loc,
// wrapping errors.ErrUnsupported, and no value. Each row decodes into a
// struct with no field, so a decline is never reported as the T check's
// ErrTypeMismatch: the declines precede it.
func TestDecodeDeclines(t *testing.T) {
	const a = `<s:a>x</s:a>`
	rows := []struct {
		name      string
		decls     string
		attrs     string
		content   string
		construct construct
		line, col int
	}{
		{"a nilled document element selecting xs:error beside xs:anyType", `<xs:element name="r" nillable="true"><xs:alternative test="@xsi:nil" type="xs:error"/></xs:element>`, ` xsi:nil="true"`, "", constructNillable, 1, 1},
		{"a nillable declaration of two governing types", nillableTables, "", a, constructNillable, 1, 1},
		{"governing types whose branch structs share a shape, t and T", `<xs:complexType name="b0"><xs:sequence><xs:element name="a" type="xs:string"/></xs:sequence><xs:attribute name="k" type="xs:string"/></xs:complexType>
			<xs:complexType name="t"><xs:complexContent><xs:extension base="s:b0"/></xs:complexContent></xs:complexType><xs:complexType name="T"><xs:complexContent><xs:extension base="s:b0"/></xs:complexContent></xs:complexType>
			<xs:element name="r" type="s:b0"><xs:alternative test="@k = 't'" type="s:t"/><xs:alternative type="s:T"/></xs:element>`, "", a, constructSharedBranch, 1, 1},
		{"an element and a spliced sequence alternative sharing a branch shape, refs to a and A", `<xs:element name="a" type="xs:string"/><xs:element name="A" type="xs:string"/>` + root(`<xs:choice><xs:element ref="s:a"/>`+spliced(`<xs:element ref="s:A"/>`)+`</xs:choice>`),
			"", a, constructSharedBranch, 1, 1},
		{"an element and a spliced sequence alternative sharing a branch shape, qualified and not", root(`<xs:choice><xs:element name="x" type="xs:string"/>` + spliced(`<xs:element name="x" form="unqualified" type="xs:string"/>`) + `</xs:choice>`),
			"", `<s:x>v</s:x>`, constructSharedBranch, 1, 1},
		{"a mixed element and spliced sequence alternative sharing a branch shape, qualified and not", `<xs:element name="r"><xs:complexType mixed="true"><xs:choice><xs:element name="x" type="xs:string"/>` + spliced(`<xs:element name="x" form="unqualified" type="xs:string"/>`) + `</xs:choice></xs:complexType></xs:element>`,
			"", `<s:x>v</s:x>`, constructSharedBranch, 1, 1},
		{"an element and a spliced sequence alternative sharing a branch shape, a nillable xs:string and a union, qualified and not", root(`<xs:choice><xs:element name="x" type="xs:string" nillable="true"/>` + spliced(`<xs:element name="x" form="unqualified"><xs:simpleType><xs:union memberTypes="xs:int xs:boolean"/></xs:simpleType></xs:element>`) + `</xs:choice>`),
			"", `<s:x>v</s:x>`, constructSharedBranch, 1, 1},
		{"an element and a spliced sequence alternative sharing a branch shape, a repeated xs:int and a list of xs:int", root(`<xs:choice><xs:element name="x" type="xs:int" maxOccurs="unbounded"/>` + spliced(`<xs:element name="X"><xs:simpleType><xs:list itemType="xs:int"/></xs:simpleType></xs:element>`) + `</xs:choice>`),
			"", `<s:x>1</s:x>`, constructSharedBranch, 1, 1},
		{"an element and a spliced sequence alternative sharing a branch shape, a repeated xs:hexBinary and a list of xs:hexBinary", root(`<xs:choice><xs:element name="x" type="xs:hexBinary" maxOccurs="unbounded"/>` + spliced(`<xs:element name="X"><xs:simpleType><xs:list itemType="xs:hexBinary"/></xs:simpleType></xs:element>`) + `</xs:choice>`),
			"", `<s:x>0A</s:x>`, constructSharedBranch, 1, 1},
		{"an element and a spliced sequence alternative sharing a branch shape, an xs:hexBinary and an xs:base64Binary", root(`<xs:choice><xs:element name="x" type="xs:hexBinary"/>` + spliced(`<xs:element name="X" type="xs:base64Binary"/>`) + `</xs:choice>`),
			"", `<s:x>0A</s:x>`, constructSharedBranch, 1, 1},
		{"an element and a spliced sequence alternative sharing a branch shape, a repeated xs:unsignedByte and an xs:hexBinary", root(`<xs:choice><xs:element name="x" type="xs:unsignedByte" maxOccurs="unbounded"/>` + spliced(`<xs:element name="X" type="xs:hexBinary"/>`) + `</xs:choice>`),
			"", `<s:x>1</s:x>`, constructSharedBranch, 1, 1},
		{"an element and a spliced sequence alternative sharing a branch shape, two lists of xs:int", root(`<xs:choice><xs:element name="x"><xs:simpleType><xs:list itemType="xs:int"/></xs:simpleType></xs:element>` + spliced(`<xs:element name="X"><xs:simpleType><xs:list itemType="xs:int"/></xs:simpleType></xs:element>`) + `</xs:choice>`),
			"", `<s:x>1</s:x>`, constructSharedBranch, 1, 1},
		{"an element and a spliced sequence alternative sharing a branch shape, a repeated xs:int and a ref to a list of xs:int", `<xs:element name="X"><xs:simpleType><xs:list itemType="xs:int"/></xs:simpleType></xs:element>` + root(`<xs:choice><xs:element name="x" type="xs:int" maxOccurs="unbounded"/>`+spliced(`<xs:element ref="s:X"/>`)+`</xs:choice>`),
			"", `<s:X>1 2</s:X>`, constructSharedBranch, 1, 1},
		{"an element and a spliced sequence alternative sharing a branch shape, a ref to a list of xs:int and a repeated xs:int", `<xs:element name="X"><xs:simpleType><xs:list itemType="xs:int"/></xs:simpleType></xs:element>` + root(`<xs:choice><xs:element ref="s:X"/>`+spliced(`<xs:element name="x" type="xs:int" maxOccurs="unbounded"/>`)+`</xs:choice>`),
			"", `<s:X>1 2</s:X>`, constructSharedBranch, 1, 1},
		{"an element and a spliced sequence alternative sharing a branch shape, a ref to an xs:date element and a local xs:date", `<xs:element name="d" type="xs:date"/>` + root(`<xs:choice><xs:element ref="s:d"/>`+spliced(`<xs:element name="d" form="unqualified" type="xs:date"/>`)+`</xs:choice>`),
			"", `<s:d>2000-01-01</s:d>`, constructSharedBranch, 1, 1},
		{"an element and a spliced sequence alternative sharing a branch shape, a and A", root(`<xs:choice><xs:element name="a" type="xs:string"/>` + spliced(`<xs:element name="A" type="xs:token"/>`) + `</xs:choice>`),
			"", a, constructSharedBranch, 1, 1},
		{"nested choice occurring twice in an occurrence field's item", root(`<xs:sequence maxOccurs="2"><xs:element name="a" type="xs:string"/><xs:choice maxOccurs="2"><xs:element name="b" type="xs:string"/></xs:choice></xs:sequence>`),
			"", a + `<s:b>y</s:b>`, constructNestedGroup, 1, 1},
		{"element ref to a head whose group holds a nillable member", `<xs:element name="a" type="xs:string"/><xs:element name="m" type="xs:string" nillable="true" substitutionGroup="s:a"/>` + sequenceOf(`<xs:element ref="s:a"/>`),
			"", a, constructNillable, 1, 1},
		{"element ref to a group of two declining members, the nillable one first", `<xs:complexType name="ct" mixed="true"><xs:sequence/></xs:complexType><xs:element name="h" type="s:ct" abstract="true"/>
			<xs:element name="m" type="s:ct" nillable="true" substitutionGroup="s:h"/><xs:element name="n" type="s:ct" substitutionGroup="s:h"/>` + sequenceOf(`<xs:element ref="s:h"/>`),
			"", `<s:n/>`, constructNillable, 1, 1},
		{"element ref to a group whose member of mixed content decodes, its later nillable member declining", `<xs:complexType name="ct" mixed="true"><xs:sequence/></xs:complexType><xs:element name="h" type="s:ct" abstract="true"/>
			<xs:element name="n" type="s:ct" substitutionGroup="s:h"/><xs:element name="m" type="s:ct" nillable="true" substitutionGroup="s:h"/>` + sequenceOf(`<xs:element ref="s:h"/>`),
			"", `<s:n/>`, constructNillable, 1, 1},
		{"an element and a spliced sequence alternative sharing a branch shape, two structs of one shape", root(`<xs:choice>` + vStruct("x", "") + spliced(vStruct("X", "")) + `</xs:choice>`),
			"", `<s:x><s:v>v</s:v></s:x>`, constructSharedBranch, 1, 1},
		{"an element and a spliced sequence alternative sharing a name, two structs of differing fields", root(`<xs:choice>` + vStruct("x", "") +
			spliced(`<xs:element name="X"><xs:complexType><xs:sequence><xs:element name="y" type="xs:int"/></xs:sequence></xs:complexType></xs:element>`) + `</xs:choice>`),
			"", `<s:x><s:v>v</s:v></s:x>`, constructSharedBranch, 1, 1},
		{"an element and a spliced sequence alternative sharing a name, of Cj and of Ck holding an optional Cj", `<xs:complexType name="Cj"><xs:sequence><xs:element name="v" type="xs:string"/></xs:sequence></xs:complexType>
			<xs:complexType name="Ck"><xs:sequence><xs:element name="y" type="s:Cj" minOccurs="0"/></xs:sequence></xs:complexType>` +
			root(`<xs:choice><xs:element name="x" type="s:Cj"/>`+spliced(`<xs:element name="X" type="s:Ck"/>`)+`</xs:choice>`),
			"", `<s:x><s:v>v</s:v></s:x>`, constructSharedBranch, 1, 1},
		{"an element and a spliced sequence alternative sharing a name, a choice's interface and a substitution group's", `<xs:complexType name="Cx"><xs:choice><xs:element name="a" type="xs:string"/><xs:element name="b" type="xs:int"/></xs:choice></xs:complexType>
			<xs:element name="X" type="xs:string"/><xs:element name="m" type="xs:string" substitutionGroup="s:X"/>` +
			root(`<xs:choice><xs:element name="x" type="s:Cx"/>`+spliced(`<xs:element ref="s:X"/>`)+`</xs:choice>`),
			"", `<s:x><s:a>a</s:a></s:x>`, constructSharedBranch, 1, 1},
		{"an element and a spliced sequence alternative sharing a name, a struct and an xs:date", root(`<xs:choice>` + vStruct("x", "") + spliced(`<xs:element name="X" type="xs:date"/>`) + `</xs:choice>`),
			"", `<s:x><s:v>v</s:v></s:x>`, constructSharedBranch, 1, 1},
		{"an element and a spliced sequence alternative sharing a name, a struct and an xs:precisionDecimal", root(`<xs:choice>` + vStruct("x", "") + spliced(`<xs:element name="X" type="xs:precisionDecimal"/>`) + `</xs:choice>`),
			"", `<s:x><s:v>v</s:v></s:x>`, constructSharedBranch, 1, 1},
		{"an element and a spliced sequence alternative sharing a name, a struct and an xs:decimal", root(`<xs:choice>` + vStruct("x", "") + spliced(`<xs:element name="X" type="xs:decimal"/>`) + `</xs:choice>`),
			"", `<s:x><s:v>v</s:v></s:x>`, constructSharedBranch, 1, 1},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			schema := schemaOf(t, row.decls)
			data := instanceOf(row.attrs, row.content)
			mustAccept(t, schema, data)
			got, err := Decode[struct{}](schema, strict.New(), data)
			if got != nil {
				t.Fatalf("Decode = %v, want no value", got)
			}
			assertDecline(t, err, row.construct, row.line, row.col)
			assertProbeDecline(t, CheckDecode[struct{}](schema, rootName), err)
		})
	}
	// C's alternatives e and the spliced sequence of E each hold C's own
	// interface, unbound when the second is read, and no finite instance
	// validates, so CheckDecode alone probes it: it returns, declining.
	selfPair := schemaOf(t, `<xs:complexType name="C"><xs:choice><xs:element name="e" type="s:C"/>`+spliced(`<xs:element name="E" type="s:C"/>`)+`</xs:choice></xs:complexType>
		<xs:element name="r" type="s:C"/>`)
	var de *DeclineError
	if err := CheckDecode[struct{}](selfPair, rootName); !errors.As(err, &de) || de.Construct() != (Construct{constructSharedBranch}) {
		t.Errorf("CheckDecode(choice(e:C, sequence(E:C))) = %v, want the %s decline", err, constructSharedBranch.name())
	}
}

// TestCheckDecodeSimpleTypeDeclineSites pins that each site a simple type
// reaches is examined by item 5: a union of xs:int and the minted primitive
// money (mintedSchema), or a list of one, at each site declines as
// constructOtherPrimitive, which CheckDecode alone reaches.
func TestCheckDecodeSimpleTypeDeclineSites(t *testing.T) {
	const union = `<xs:simpleType><xs:union memberTypes="xs:int s:money"/></xs:simpleType>`
	const list = `<xs:simpleType><xs:list>` + union + `</xs:list></xs:simpleType>`
	const named = `<xs:simpleType name="st"><xs:union memberTypes="xs:int s:money"/></xs:simpleType>`
	rows := []struct{ name, decls string }{
		{"simple root of a union", `<xs:element name="r">` + union + `</xs:element>`},
		{"simple root of a list of a union", `<xs:element name="r">` + list + `</xs:element>`},
		{"simple content of a union", root(`<xs:simpleContent><xs:extension base="s:st"/></xs:simpleContent>`) + named},
		{"choice alternative of a union", root(`<xs:choice><xs:element name="a" type="xs:string"/><xs:element name="b">` + union + `</xs:element></xs:choice>`)},
		{"element ref to a head of a union", `<xs:element name="h">` + union + `</xs:element>` + sequenceOf(`<xs:element ref="s:h"/>`)},
		{"local element of simple content of a union, ahead of its attribute uses", `<xs:import namespace="http://www.w3.org/2001/XMLSchema-instance"/>` + named +
			sequenceOf(`<xs:element name="a"><xs:complexType><xs:simpleContent><xs:extension base="s:st"><xs:attribute ref="xsi:type"/><xs:anyAttribute processContents="lax"/></xs:extension></xs:simpleContent></xs:complexType></xs:element>`)},
		{"local element of simple content, its attribute use of a union", sequenceOf(`<xs:element name="a"><xs:complexType><xs:simpleContent><xs:extension base="xs:string"><xs:attribute name="k">` + union + `</xs:attribute></xs:extension></xs:simpleContent></xs:complexType></xs:element>`)},
		{"a nested type's particle of a union", sequenceOf(`<xs:element name="a"><xs:complexType><xs:sequence><xs:element name="b">` + union + `</xs:element></xs:sequence></xs:complexType></xs:element>`)},
		{"list of a union", sequenceOf(`<xs:element name="a">` + list + `</xs:element>`)},
		{"attribute of a list of a union", root(`<xs:sequence><xs:element name="a" type="xs:string"/></xs:sequence><xs:attribute name="b">` + list + `</xs:attribute>`)},
		{"union", sequenceOf(`<xs:element name="a">` + union + `</xs:element>`)},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			err := CheckDecode[struct{}](mintedSchema(t, row.decls), rootName)
			var de *DeclineError
			if !errors.As(err, &de) || de.Construct() != (Construct{constructOtherPrimitive}) {
				t.Errorf("CheckDecode = %v, want the %s decline", err, constructOtherPrimitive.name())
			}
		})
	}
}

// assertProbeDecline fails the test unless probe, CheckDecode's error for a
// row, is decoded, Decode's item-5 decline for it, charged to no instance
// Loc: a *DeclineError of the same Construct whose Loc reports none, and
// whose text is decoded's less its opening instance Loc and ": ".
func assertProbeDecline(t *testing.T, probe, decoded error) {
	t.Helper()
	var pd, dd *DeclineError
	if !errors.As(probe, &pd) || !errors.As(decoded, &dd) {
		t.Fatalf("CheckDecode = %v, Decode = %v, want a *DeclineError from each", probe, decoded)
	}
	if pd.Construct() != dd.Construct() {
		t.Errorf("CheckDecode's Construct() = %s, want Decode's %s", pd.Construct(), dd.Construct())
	}
	if loc, charged := pd.Loc(); charged || loc != (xsderr.Loc{}) {
		t.Errorf("CheckDecode's Loc() = %s, %t, want the zero Loc and false", loc, charged)
	}
	loc, _ := dd.Loc()
	if want := loc.String() + ": " + probe.Error(); decoded.Error() != want {
		t.Errorf("Decode's error = %q, want its Loc, then CheckDecode's %q", decoded, probe)
	}
}

// TestCheckDecodePlainErrors pins items 1 to 3 of CheckDecode's doc: a nil
// schema, a plain error; a name no top-level declaration has, the zero QName
// included, an error errors.Is reports as ErrUndeclaredElement, whose text
// ends in internal/declared's Clause over a schema declaring one, four and no
// top-level elements; and an abstract declaration, a nillable one too, one it
// reports as ErrAbstractElement (declarationRefusal). T is codegen's struct
// for each declaration, so only the condition the row names answers.
func TestCheckDecodePlainErrors(t *testing.T) {
	const body = `<xs:complexType><xs:sequence><xs:element name="a" type="xs:string"/></xs:sequence></xs:complexType>`
	inSlice := schemaOf(t, `<xs:element name="r">`+body+`</xs:element>`)
	rows := []struct {
		name   string
		schema *xsd.Schema
		qname  xsd.QName
		is     error // the sentinel errors.Is reports, or nil for a plain error
		want   string
	}{
		{"nil schema", nil, rootName, nil, "codec: CheckDecode: nil *xsd.Schema"},
		{"an undeclared name", inSlice, xsd.QName{Space: "urn:s", Local: "x"}, ErrUndeclaredElement,
			`codec: no top-level element declaration has the expanded name "{urn:s}x" (the schema declares {urn:s}r)`},
		{"the zero QName", inSlice, xsd.QName{}, ErrUndeclaredElement,
			`codec: no top-level element declaration has the expanded name "" (the schema declares {urn:s}r)`},
		// {urn:s}d, sharing the name's local name, is declared fourth and
		// named first.
		{"four declarations", schemaOf(t, `<xs:element name="a" type="xs:string"/><xs:element name="b" type="xs:string"/>`+
			`<xs:element name="c" type="xs:string"/><xs:element name="d" type="xs:string"/>`), xsd.QName{Space: "urn:t", Local: "d"}, ErrUndeclaredElement,
			`codec: no top-level element declaration has the expanded name "{urn:t}d" (the schema declares {urn:s}d, {urn:s}a, {urn:s}b and 1 more)`},
		{"no declaration", schemaOf(t, ""), xsd.QName{Space: "urn:s", Local: "x"}, ErrUndeclaredElement,
			`codec: no top-level element declaration has the expanded name "{urn:s}x" (and the schema declares none)`},
		{"an abstract declaration", schemaOf(t, `<xs:element name="r" abstract="true">`+body+`</xs:element>`), rootName, ErrAbstractElement,
			"codec: element {urn:s}r declared at s.xsd:1:181 has {abstract} true, so no document element validates against it (cvc-elt clause 2)"},
		{"an abstract nillable declaration", schemaOf(t, `<xs:element name="r" abstract="true" nillable="true">`+body+`</xs:element>`), rootName, ErrAbstractElement,
			"codec: element {urn:s}r declared at s.xsd:1:181 has {abstract} true, so no document element validates against it (cvc-elt clause 2)"},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			err := CheckDecode[struct{ A string }](row.schema, row.qname)
			if row.is != nil {
				declarationRefusal(t, err, row.is, row.want)
				return
			}
			if err == nil || err.Error() != row.want {
				t.Fatalf("CheckDecode = %v, want %q", err, row.want)
			}
			var de *DeclineError
			if _, isRule := xsderr.RuleOf(err); isRule || errors.As(err, &de) || errors.Is(err, ErrTypeMismatch) || errors.Is(err, errors.ErrUnsupported) ||
				errors.Is(err, ErrUndeclaredElement) || errors.Is(err, ErrAbstractElement) {
				t.Errorf("CheckDecode = %v, want a plain error", err)
			}
		})
	}
	if err := CheckDecode[struct{ A string }](inSlice, rootName); err != nil {
		t.Errorf("CheckDecode(the in-slice declaration) = %v, want nil", err)
	}
}

// TestCheckDecodeMaxOccursZero pins item 5's plain error for a particle with
// {max occurs} 0, an element particle's and a wildcard particle's: CheckDecode
// returns the text Decode returns for a valid instance, and neither is a
// decline, ErrTypeMismatch, ErrUndeclaredElement, ErrAbstractElement,
// errors.ErrUnsupported or a rule. No schema document yields such a particle
// (§3.3.2 and §3.10.2: an <element> or <any> with minOccurs=maxOccurs=0 maps
// to no component), so the schema is built from a parsed one with type v's one
// inner particle rebuilt through xsd.NewParticle with the vacuous Occurs{0,0}.
func TestCheckDecodeMaxOccursZero(t *testing.T) {
	rows := []struct{ name, particle, want string }{
		{"element", `<xs:element name="a" type="xs:string"/>`,
			"codec: the particle of element {urn:s}a declared at s.xsd:1:219 has {max occurs} 0, for which codegen emits no type"},
		{"wildcard", `<xs:any processContents="lax"/>`,
			"codec: wildcard particle 1 of the {type definition} of element {urn:s}r declared at s.xsd:1:281, a type defined at s.xsd:1:181 has {max occurs} 0, for which codegen emits no type"},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) { checkMaxOccursZero(t, row.particle, row.want) })
	}
}

// checkMaxOccursZero is TestCheckDecodeMaxOccursZero's row: type v's one
// inner particle, as written spells it, rebuilt vacuous, and want the plain
// error Decode and CheckDecode each return.
func checkMaxOccursZero(t *testing.T, written, want string) {
	t.Helper()
	parsed := schemaOf(t, `<xs:complexType name="v"><xs:sequence>`+written+`</xs:sequence></xs:complexType><xs:element name="r" type="s:v"/>`)
	v := xsd.QName{Space: "urn:s", Local: "v"}
	declared, ok := parsed.Type(v)
	if !ok {
		t.Fatalf("the parsed schema declares no type %s", v)
	}
	content := declared.(xsd.ComplexType).ContentType().(xsd.ElementContent)
	inner := content.Particle.Term().(xsd.ResolvedTerm).Term.(xsd.ModelGroup).Particles()[0]
	none, err := xsd.NewOccurs(xsderr.Loc{}, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	vacuous, err := xsd.NewParticle(xsderr.Loc{}, none, inner.Term())
	if err != nil {
		t.Fatal(err)
	}
	group, err := xsd.NewModelGroup(xsderr.Loc{}, xsd.CompositorSequence, []xsd.Particle{vacuous})
	if err != nil {
		t.Fatal(err)
	}
	particle, err := xsd.NewParticle(xsderr.Loc{}, content.Particle.Occurs(), xsd.ResolvedTerm{Term: group})
	if err != nil {
		t.Fatal(err)
	}
	ct, err := xsd.NewComplexType(declared.Loc(), v, xsd.QName{Space: xsd.XMLSchemaNS, Local: "anyType"}, nil, xsd.DerivationRestriction, false,
		nil, nil, nil, xsd.ElementContent{Particle: particle}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	schema := replacedSchema(t, parsed, ct)
	data := instanceOf("", "")
	mustAccept(t, schema, data)
	_, decoded := Decode[struct{}](schema, strict.New(), data)
	probe := CheckDecode[struct{}](schema, rootName)
	for _, got := range []struct {
		name string
		err  error
	}{{"Decode", decoded}, {"CheckDecode", probe}} {
		if got.err == nil || got.err.Error() != want {
			t.Fatalf("%s = %v, want %q", got.name, got.err, want)
		}
		var de *DeclineError
		if _, isRule := xsderr.RuleOf(got.err); isRule || errors.As(got.err, &de) || errors.Is(got.err, ErrTypeMismatch) || errors.Is(got.err, errors.ErrUnsupported) ||
			errors.Is(got.err, ErrUndeclaredElement) || errors.Is(got.err, ErrAbstractElement) {
			t.Errorf("%s = %v, want a plain error", got.name, got.err)
		}
	}
}

// replacedSchema returns the schema of parsed's types and its element and
// attribute declarations, with replacement in place of the type of its name.
func replacedSchema(t *testing.T, parsed *xsd.Schema, replacement xsd.TypeDefinition) *xsd.Schema {
	t.Helper()
	b := xsd.NewSchemaBuilder()
	for _, td := range parsed.Types() {
		if td.Name() == replacement.Name() {
			b.AddType(replacement)
			continue
		}
		b.AddType(td)
	}
	for _, d := range parsed.Elements() {
		b.AddElement(d)
	}
	for _, d := range parsed.Attributes() {
		b.AddAttribute(d)
	}
	schema, err := b.Finalize()
	if err != nil {
		t.Fatalf("Finalize: %v", err)
	}
	return schema
}

// money is the name of the ·implementation-defined· primitive mintedSchema
// mints.
var money = xsd.QName{Space: "urn:s", Local: "money"}

// mintedSchema returns schemaOf's schema of decls and a simple type s:money,
// which decls may reference, with money replaced by an
// ·implementation-defined· primitive of that name (Datatypes dt-primitive)
// minted through xsd.NewPrimitiveType: a primitive Decode decodes none of, so
// a type of it declines as constructOtherPrimitive. No mapping of
// builtin/strict governs it, so Decode stops at item 4 and CheckDecode alone
// reaches the decline.
func mintedSchema(t *testing.T, decls string) *xsd.Schema {
	t.Helper()
	parsed := schemaOf(t, decls+`<xs:simpleType name="money"><xs:restriction base="xs:string"/></xs:simpleType>`)
	primitive, err := xsd.NewPrimitiveType(xsderr.Loc{}, money, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	return replacedSchema(t, parsed, primitive)
}

// TestCheckDecodeDeclineBeforeMismatch pins item 4 of CheckDecode's doc
// before item 5: a declaration outside the slice, of a minted primitive,
// probed with a T that mismatches what codegen emits returns the decline.
func TestCheckDecodeDeclineBeforeMismatch(t *testing.T) {
	schema := mintedSchema(t, `<xs:element name="r" type="s:money"/>`)
	var de *DeclineError
	if err := CheckDecode[struct{ A int }](schema, rootName); !errors.As(err, &de) || de.Construct() != (Construct{constructOtherPrimitive}) {
		t.Errorf("CheckDecode = %v, want the decline of %s", err, constructOtherPrimitive.name())
	}
}

// TestDecodeXsiTypeDeclines pins the xsi:type decline (#3202's ruling,
// refused permanently where the selected type is concrete): an element
// carrying xsi:type, the document element or a child, declines at its own
// instance Loc after the T check, even where the xsi:type names the declared
// type itself. The child row is the one whose decoding into the base's field
// would lose the derived type's value: xs:token collapses what xs:string
// preserves.
func TestDecodeXsiTypeDeclines(t *testing.T) {
	schema := schemaOf(t, `<xs:complexType name="rt"><xs:sequence><xs:element name="a" type="xs:string"/></xs:sequence></xs:complexType>
		<xs:element name="r" type="s:rt"/>`)
	rows := []struct {
		name      string
		attrs     string
		content   string
		line, col int
	}{
		{"the document element, naming its declared type", ` xsi:type="s:rt"`, `<s:a>x</s:a>`, 1, 1},
		{"a child, naming a type derived from its concrete one", "", `<s:a xsi:type="xs:token"> x  y </s:a>`, 1, 120},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			data := instanceOf(row.attrs, row.content)
			mustAccept(t, schema, data)
			got, err := Decode[struct{ A string }](schema, strict.New(), data)
			if got != nil {
				t.Fatalf("Decode = %v, want no value", got)
			}
			assertDecline(t, err, constructXsiType, row.line, row.col)
		})
	}
}

// TestDecodeSimpleRootXsiType pins the xsi:type decline on a document element
// of simple type: under xsi:type="xs:token" an xs:string root's value
// collapses, so it declines at its own Loc after the T check, which string
// passes, and holds no value.
func TestDecodeSimpleRootXsiType(t *testing.T) {
	schema := schemaOf(t, `<xs:element name="r" type="xs:string"/>`)
	data := instanceOf(` xsi:type="xs:token"`, ` x  y `)
	mustAccept(t, schema, data)
	got, err := Decode[string](schema, strict.New(), data)
	if got != nil {
		t.Fatalf("Decode = %q, want no value", *got)
	}
	assertDecline(t, err, constructXsiType, 1, 1)
}

// TestDecodeUndeclaredRootXsiType pins that a document element no top-level
// declaration declares, which validate accepts through its xsi:type alone
// (§3.3.4.6 cvc-assess-elt), declines as xsi:type at its own Loc.
func TestDecodeUndeclaredRootXsiType(t *testing.T) {
	schema := schemaOf(t, `<xs:complexType name="rt"><xs:sequence><xs:element name="a" type="xs:string"/></xs:sequence></xs:complexType>`)
	data := instanceOf(` xsi:type="s:rt"`, `<s:a>x</s:a>`)
	mustAccept(t, schema, data)
	got, err := Decode[struct{ A string }](schema, strict.New(), data)
	if got != nil {
		t.Fatalf("Decode = %v, want no value", got)
	}
	assertDecline(t, err, constructXsiType, 1, 1)
}

// TestDeclineConstruct pins DeclineError.Construct's contract: two declines
// of one construct, from two schemas and declining sites, have equal
// Constructs, and declines of two different constructs have different ones.
// One row per construct group: the instance's nesting, the declaration, a
// particle, a simple type and xsi:type. A minted group's decls are
// mintedSchema's, which no instance validates against, so CheckDecode alone
// probes them.
func TestDeclineConstruct(t *testing.T) {
	const a = `<s:a>x</s:a>`
	type decl struct{ decls, attrs, content string }
	rows := []struct {
		group  string
		pair   [2]decl
		minted bool
	}{
		{group: "nesting", pair: [2]decl{
			{`<xs:complexType name="t"><xs:sequence><xs:element name="r" type="s:t" minOccurs="0"/></xs:sequence></xs:complexType><xs:element name="r" type="s:t"/>`, "", nestedElements("r", 10_000)},
			{sequenceOf(`<xs:any processContents="skip"/>`), "", nestedElements("w", 10_000)},
		}},
		{group: "declaration", pair: [2]decl{
			{nillableTables, "", a},
			{sequenceOf(`<xs:element name="a" type="xs:string" nillable="true"><xs:alternative test="@k" type="xs:token"/></xs:element>`), "", a},
		}},
		{group: "particle", pair: [2]decl{
			{root(`<xs:sequence maxOccurs="2"><xs:element name="a" type="xs:string"/><xs:choice maxOccurs="2"><xs:element name="b" type="xs:string"/></xs:choice></xs:sequence>`), "", a + `<s:b>y</s:b>`},
			{root(`<xs:choice maxOccurs="unbounded"><xs:sequence><xs:element name="a" type="xs:string"/><xs:sequence maxOccurs="unbounded"><xs:element name="b" type="xs:string" minOccurs="0"/></xs:sequence></xs:sequence></xs:choice>`), "", a},
		}},
		{group: "simple type", minted: true, pair: [2]decl{
			{root(`<xs:sequence><xs:element name="a" type="xs:string"/></xs:sequence><xs:attribute name="k"><xs:simpleType><xs:union memberTypes="xs:int s:money"/></xs:simpleType></xs:attribute>`), "", ""},
			{sequenceOf(`<xs:element name="a" type="s:money"/>`), "", ""},
		}},
		{group: "xsi:type", pair: [2]decl{
			{`<xs:complexType name="rt"><xs:sequence><xs:element name="a" type="xs:string"/></xs:sequence></xs:complexType><xs:element name="r" type="s:rt"/>`, ` xsi:type="s:rt"`, a},
			{sequenceOf(`<xs:element name="a" type="xs:string"/>`), "", `<s:a xsi:type="xs:token">x</s:a>`},
		}},
	}
	declineOf := func(minted bool, d decl) error {
		if minted {
			return CheckDecode[struct{ A string }](mintedSchema(t, d.decls), rootName)
		}
		schema := schemaOf(t, d.decls)
		data := instanceOf(d.attrs, d.content)
		mustAccept(t, schema, data)
		_, err := Decode[struct{ A string }](schema, strict.New(), data)
		return err
	}
	constructs := make([]Construct, len(rows))
	for i, row := range rows {
		var got [2]Construct
		for j, d := range row.pair {
			err := declineOf(row.minted, d)
			var de *DeclineError
			if !errors.As(err, &de) {
				t.Fatalf("%s %d: Decode error = %v, want a *DeclineError", row.group, j, err)
			}
			got[j] = de.Construct()
		}
		if got[0] != got[1] {
			t.Errorf("%s: two declines of one construct have Constructs %s and %s, want equal", row.group, got[0], got[1])
		}
		constructs[i] = got[0]
	}
	for i := range rows {
		for j := i + 1; j < len(rows); j++ {
			if constructs[i] == constructs[j] {
				t.Errorf("the %s and %s declines have equal Constructs %s, want different", rows[i].group, rows[j].group, constructs[i])
			}
		}
	}
}

// nestedChoiceType declares rt, a named complex type whose content, a
// sequence occurring twice, holds a choice occurring twice in that occurrence
// field's item, which Decode declines by (constructNestedGroup).
const nestedChoiceType = `<xs:complexType name="rt"><xs:sequence maxOccurs="2"><xs:element name="a" type="xs:string"/><xs:choice maxOccurs="2"><xs:element name="b" type="xs:string"/></xs:choice></xs:sequence></xs:complexType>`

// TestDeclineErrorText pins a decline's whole message for a construct of the
// document element's type, a particle of it: the declaration's schema Loc,
// then the type's, labelled as the type's, then the refusal tail.
func TestDeclineErrorText(t *testing.T) {
	schema := schemaOf(t, nestedChoiceType+`<xs:element name="r" type="s:rt"/>`)
	data := instanceOf("", `<s:a>x</s:a><s:b>y</s:b>`)
	mustAccept(t, schema, data)
	_, err := Decode[struct{}](schema, strict.New(), data)
	const want = "?:1:1: codec does not decode a nested model group particle: a particle of the {type definition} of element {urn:s}r declared at s.xsd:1:380, a type defined at s.xsd:1:181; a decoder refusal, not a schema or instance fault"
	if err == nil || err.Error() != want {
		t.Errorf("error = %v, want %q", err, want)
	}
}

// TestDeclineErrorTextSimpleRoot pins the message of a decline of the
// document element's type when that type is simple and named, a union of
// xs:int and the minted primitive money (mintedSchema), and that it precedes
// the T check: T is int, which is not the Go type of any simple type codegen
// emits. CheckDecode alone reaches it, so the message carries no instance Loc.
func TestDeclineErrorTextSimpleRoot(t *testing.T) {
	schema := mintedSchema(t, `<xs:simpleType name="st"><xs:union memberTypes="xs:int s:money"/></xs:simpleType><xs:element name="r" type="s:st"/>`)
	err := CheckDecode[int](schema, rootName)
	const want = "codec does not decode an atomic simple type whose primitive is ·implementation-defined·, other than xs:precisionDecimal: the {type definition} of element {urn:s}r declared at s.xsd:1:262, a type defined at s.xsd:1:181, through the union's basic member {urn:s}money, a type defined at ?; a decoder refusal, not a schema or instance fault"
	if err == nil || err.Error() != want {
		t.Errorf("error = %v, want %q", err, want)
	}
}

// TestDeclineErrorTextUnlocated pins [DeclineError.Error]'s location rule
// through Append: a simple type named in the XML Schema namespace with the
// zero Loc, xs:ENTITY as the document element's type, a particle's and an
// attribute's, is named with no Loc, and a user restriction of xs:ENTITY keeps
// its schema Loc.
func TestDeclineErrorTextUnlocated(t *testing.T) {
	schema := schemaOf(t, `<xs:element name="r" type="xs:ENTITY"/>`+
		`<xs:element name="p"><xs:complexType><xs:sequence><xs:element name="a" type="xs:ENTITY"/></xs:sequence></xs:complexType></xs:element>`+
		`<xs:element name="at"><xs:complexType><xs:attribute name="a" type="xs:ENTITY"/></xs:complexType></xs:element>`+
		`<xs:simpleType name="st"><xs:restriction base="xs:ENTITY"/></xs:simpleType><xs:element name="u" type="s:st"/>`)
	const prefix = "codec does not encode a simple type derived from xs:ENTITY: "
	const tail = "; an encoder refusal, not a schema or value fault"
	for _, row := range []struct{ elem, want string }{
		{"r", "simple type xs:ENTITY"},
		{"p", "simple type xs:ENTITY"},
		{"at", "simple type xs:ENTITY"},
		{"u", "simple type {urn:s}st defined at s.xsd:1:462"},
	} {
		_, err := appendChecked(t, nil, schema, strict.New(), sname(row.elem), struct{}{})
		if want := prefix + row.want + tail; err == nil || err.Error() != want {
			t.Errorf("Append(%s) = %v, want %q", row.elem, err, want)
		}
	}
}

// TestSubjectsUnlocated pins located's rule at each subject that renders a
// type's Loc, which no exported entry point reaches with an unlocated type
// but simpleSubject: an unlocated {item type definition}, basic member and
// {simple type definition}, xs:integer, is named with no Loc, and an unlocated
// {type definition} or complex type, xs:anyType, by its QName; every type
// the parser seeds in the XML Schema namespace is unlocated, and the user
// type st located.
func TestSubjectsUnlocated(t *testing.T) {
	schema := schemaOf(t, `<xs:simpleType name="st"><xs:restriction base="xs:integer"/></xs:simpleType><xs:element name="r"/>`)
	integer, _ := schema.Type(xsd.QName{Space: xsd.XMLSchemaNS, Local: "integer"})
	anyType, _ := schema.Type(xsd.QName{Space: xsd.XMLSchemaNS, Local: "anyType"})
	decl, _ := schema.Element(rootName)
	st := integer.(*xsd.SimpleType)
	ct := anyType.(xsd.ComplexType)
	for _, row := range []struct{ got, want string }{
		{itemSubject("S", st), "S, through the list type's {item type definition} xs:integer"},
		{memberSubject("S", st), "S, through the union's basic member xs:integer"},
		{contentSubject("S", st), "S, through its {content type}'s {simple type definition} xs:integer"},
		{typeSubject(decl, anyType), "the {type definition} of element {urn:s}r declared at s.xsd:1:257, the type xs:anyType"},
		{complexSubject(ct), "the complex type xs:anyType"},
	} {
		if row.got != row.want {
			t.Errorf("subject %q, want %q", row.got, row.want)
		}
	}
	seeded := 0
	for _, td := range schema.Types() {
		if td.Name().Space != xsd.XMLSchemaNS {
			if !strings.HasPrefix(definedAt(" ", td), " defined at s.xsd:") {
				t.Errorf("%v is named with %q, want its schema Loc", td.Name(), definedAt(" ", td))
			}
			continue
		}
		seeded++
		if located(td) {
			t.Errorf("seeded %v at %v is located", td.Name(), td.Loc())
		}
	}
	if seeded == 0 {
		t.Error("the schema holds no type in the XML Schema namespace")
	}
}

// mustAccept fails the test unless validate accepts data against schema.
func mustAccept(t *testing.T, schema *xsd.Schema, data []byte) {
	t.Helper()
	v, err := validate.New(schema, strict.New())
	if err != nil {
		t.Fatal(err)
	}
	res, err := xmlsrc.Validate(v, bytes.NewReader(data))
	if err != nil || res.Err() != nil || res.Standing() != validate.NotProvenInvalid {
		t.Fatalf("the row's instance is not accepted: %v %v %v", err, res.Violations(), res.Unevaluated())
	}
}

// assertDecline fails the test unless err is the *DeclineError of
// construct c at instance line and col, wrapping errors.ErrUnsupported.
func assertDecline(t *testing.T, err error, c construct, line, col int) {
	t.Helper()
	var de *DeclineError
	if !errors.As(err, &de) {
		t.Fatalf("Decode error = %v, want a *DeclineError", err)
	}
	if got := de.Construct(); got != (Construct{c}) || got.String() != c.name() {
		t.Errorf("Construct() = %s, want %s", got, c.name())
	}
	loc, charged := de.Loc()
	if !charged || loc.Line != line || loc.Col != col {
		t.Errorf("Loc = %s, %t, want %d:%d, true", loc, charged, line, col)
	}
	if !errors.Is(err, errors.ErrUnsupported) {
		t.Errorf("error %v does not wrap errors.ErrUnsupported", err)
	}
	if want := loc.String() + ": codec does not decode " + c.name() + ": "; !strings.HasPrefix(err.Error(), want) {
		t.Errorf("error %q does not open with %q", err, want)
	}
}

// TestDeclineErrorTextOtherPrimitive pins CheckDecode's message for a decline
// of a local element whose type's primitive, the minted s:money, is
// ·implementation-defined·, so goshape.AtomicType gives it no atomic Go type.
func TestDeclineErrorTextOtherPrimitive(t *testing.T) {
	schema := mintedSchema(t, sequenceOf(`<xs:element name="a" type="s:money"/>`))
	err := CheckDecode[struct{}](schema, rootName)
	const want = "codec does not decode an atomic simple type whose primitive is ·implementation-defined·, other than xs:precisionDecimal: element {urn:s}a declared at s.xsd:1:231; a decoder refusal, not a schema or instance fault"
	if err == nil || err.Error() != want {
		t.Errorf("error = %v, want %q", err, want)
	}
}
