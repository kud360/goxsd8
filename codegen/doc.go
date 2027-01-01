// Package codegen emits Go type declarations from a compiled schema set. It
// emits decoding and appending functions only as "# The Emitter seam" states:
// decoding into the declarations and appending them is package codec's,
// whose package doc states which of them it decodes and encodes today.
//
// # Entry point
//
//	type Target struct { Schema *xsd.Schema; Dir, Package, Name string; Backend value.Backend }
//	func Generate(targets []Target) []*TargetError
//	func CheckTargets(targets []Target) []*TargetError
//
// Each target carries one finalized [xsd.Schema] — what parser.Parse
// assembles from a root location and its composition closure; the
// §3.17.1 Schema component is already multi-namespace-capable, so there
// is no separate schema-set type. Each target emits one package into its
// own directory. [Generate] states the phases, the decline and destination
// rules, and the files it writes; [CheckTargets] states which targets it
// refuses whatever their Schemas hold.
//
// For a schema document with target namespace urn:example declaring
//
//	<xs:element name="order">
//	  <xs:complexType>
//	    <xs:sequence>
//	      <xs:element name="item" type="xs:string" maxOccurs="unbounded"/>
//	      <xs:element name="note" type="xs:string" minOccurs="0"/>
//	      <xs:element name="payment">
//	        <xs:complexType>
//	          <xs:choice>
//	            <xs:element name="card" type="xs:token"/>
//	          </xs:choice>
//	        </xs:complexType>
//	      </xs:element>
//	    </xs:sequence>
//	    <xs:attribute name="id" type="xs:string" use="required"/>
//	  </xs:complexType>
//	</xs:element>
//
// the calls
//
//	s, err := parser.Parse("testdata/example.xsd")
//	// ...
//	errs := codegen.Generate([]codegen.Target{{Schema: s, Dir: "gen/order", Package: "order"}})
//
// on it write gen/order/xsd_gen.go, whose declarations, after its header and
// package clause, read
//
//	// Order is generated from element {urn:example}order declared at testdata/example.xsd:4:3.
//	type Order struct {
//		Item    []string
//		Note    *string
//		Payment Payment
//		Id      string
//	}
//
//	// Payment is generated from element payment declared at testdata/example.xsd:9:9.
//	type Payment interface {
//		isPayment()
//	}
//
//	// PaymentCard is generated from element card declared at testdata/example.xsd:12:15.
//	type PaymentCard struct {
//		Card string
//	}
//
//	func (PaymentCard) isPayment() {}
//
// ExampleGenerate runs those calls, into a temporary directory, and prints the
// whole file Generate writes for that schema, which is inside the slice
// "Coverage" states. Plain go doc does not print Example functions: read it on
// pkg.go.dev beside this documentation.
//
// # What you get
//
// The emitted structs carry no struct tags and bind no XML name; do not decode
// them with encoding/xml: decoding is codec's, as the opening paragraph states.
// The types are declarations only: validate an instance against the Schema
// with package validate, never through the structs. codec.Decode fills the
// structs of the slice codec's package doc states, and you fill every other.
// Package validate is today what enforces the constraints the types do not:
// facets, {assertions}, identity constraints, value constraints and wildcard
// constraints, the last four as "Complex types", "Particles", "Open content",
// "Attributes" and "Element declarations" state.
//
// Each supported construct gets the Go shape below, a summary of the rules
// each row quotes, in the sections from "Simple types" to "Element
// declarations", by a rule's opening or by a sentence of one, which state its
// exceptions.
//
//   - complex type → a struct ("A sequence or an all group gives"), or its
//     content choice's sealed interface ("A choice gives")
//   - element → the type of its {type definition}, for a simple type a named Go
//     type over the value type ("An element whose {type definition}")
//   - choice occurring once → a sealed interface, one branch struct per
//     alternative ("A choice gives")
//   - {min occurs} 0 with {max occurs} 1 → a nil-able field, a pointer or a bare
//     interface; {max occurs} above 1 → a slice ("{max occurs} above 1")
//   - decimal → big.Rat, xs:integer and the unbounded integer types → big.Int,
//     the bounded ones → the Go integer of their range ("For an atomic type",
//     "Failing that", "A big.Int or big.Rat is held by value")
//   - union → a sealed interface, one variant per basic member ("A union type")
//   - facet, an enumeration included → no change of Go type: a user restriction
//     of an atomic or list type gets the Go type its base gets, a restriction
//     of string giving string, and a user restriction of a union gets its own
//     interface over its base's basic members ("Facets are not represented",
//     "Each union")
//   - precisionDecimal → the struct PrecisionDecimal over a sealed value sum
//     ("PrecisionDecimal holds one")
//   - <element ref> to a head that is abstract, or whose group holds another
//     non-abstract declaration → a sealed interface, one branch per
//     non-abstract member ("An <element ref> particle to a head")
//   - element with other than one governing type (an abstract complex type's
//     members, or the types its {type table} selects) → a sealed interface,
//     one branch per governing type ("An element declaration's governing types")
//   - repeated model group with a repeating edge, repeated emptiable sequence,
//     or choice with an alternative whose term is an emptiable model group → a
//     slice of a sealed interface, one branch per basic particle ("A model
//     group particle meeting")
//
// # Coverage
//
// Supported, each construct emitted from or accepted as the rules below state:
//
//   - element declarations, top-level, and local with {abstract} false,
//     nillable or not, with or without a {type table}
//   - <element ref> particles and substitution groups
//   - the special types xs:anySimpleType and xs:anyAtomicType
//   - atomic simple types, of every primitive Datatypes defines and of
//     precisionDecimal
//   - list simple types
//   - union simple types
//   - xs:anyType
//   - complex types, named or anonymous, derived by restriction or extension
//   - complex types with {abstract} true, as an element declaration's {type
//     definition} or a type its {type table} selects
//   - empty, simple, element-only and mixed content, the last two with or
//     without {open content}
//   - sequences, choices with or without {particles}, and all groups, inline or
//     through <group ref>
//   - optional and repeated particles
//   - a repeated model group with a repeating edge, a repeated emptiable
//     sequence, and a choice with an alternative whose term is an emptiable
//     model group, each as a flattened field
//   - wildcard particles
//   - attribute uses and attribute wildcards, beside any content above
//   - facets, {assertions}, value constraints and identity constraints
//
// No mode generates the part of a schema that avoids a declined construct;
// [Generate] states what a decline does, and "Declined today" below states
// each construct's reason.
//
// Declined today, each construct named as [Construct.String] prints it for a
// [DeclineError]'s [DeclineError.Construct] (see [Construct] for comparing
// them), each a permanent decline: uncovered primitive, local element
// declaration with {abstract} true and struct-value recursion, for the reasons
// the paragraph after the list and, for struct-value recursion, "Particles"
// state; and particle with {max occurs} 0, since an element, group reference,
// model group or wildcard with minOccurs=maxOccurs=0 maps to no component at
// all (Structures §3.3.2, §3.7.2, §3.8.2, §3.10.2).
//
//   - uncovered primitive
//   - particle with {max occurs} 0
//   - local element declaration with {abstract} true
//   - struct-value recursion
//
// A list or union declines with the Construct its item type or member declines
// with. An uncovered primitive is a primitive other than the nineteen Datatypes
// defines (Datatypes §3.3) and precisionDecimal: an ·implementation-defined·
// one (Datatypes dt-primitive), which xsd.NewPrimitiveType mints and no schema
// document yields. Nor does any schema document yield a local element
// declaration with {abstract} true, since xs:localElement prohibits abstract
// (Structures Appendix A, the schema for schemas), though
// xsd.NewElementDeclaration builds one; no element is valid against it
// (Structures §3.3.4.3 cvc-elt clause 2).
//
// Generate emits, in document order:
//
//   - one Go type per top-level element declaration with {abstract} false
//   - one per anonymous complex type nested in such a declaration's type
//     definition, in a named complex type a local element declaration, a
//     governing type or an extension's {base type definition} reaches, or in a
//     model group definition a <group ref> particle names
//   - one per named complex type a local element declaration reaches
//   - one per place a struct's or a branch struct's particles hold a choice or a
//     sequence that is not spliced; a sequence in a sequence or as a choice's
//     alternative, and an all group in an all group, spliced by the occurrence
//     rules below, give the places of their own particles instead
//   - one for a complex type's own content particle, a sequence, a choice or an
//     all group, only when it is a sequence or an all group that is not
//     spliced, or a choice that occurs other than exactly once, that has
//     {particles} one occurrence of which is emptiable, or whose type has mixed
//     content, an attribute use other than one of xsi:nil, an {attribute
//     wildcard} or {open content}
//   - one branch struct per alternative of each choice it emits as a sealed
//     interface
//   - one branch struct per basic particle a flattened model group particle
//     reaches, after the sealed interface the two items above give that
//     particle's place in place of its occurrence type
//   - one sealed interface per head an <element ref> particle names that has
//     {abstract} true or whose substitution group holds another declaration
//     with {abstract} false, with one branch struct per declaration of its
//     group with {abstract} false
//   - one sealed interface per element declaration with other than one
//     governing type, in place of that declaration's type, with one branch
//     struct per governing type, each followed by the types its field reaches,
//     the struct of a member of an abstract complex type among them
//
// By the item for each place a struct's or a branch struct's particles hold a
// choice or a sequence, and the item for a complex type's own content particle,
// a particle that a model group definition or an extension's base holds gets
// one in each struct that holds it, each shared as an anonymous complex type
// nested beside it is.
//
// An <element ref> particle gets no type of its own: its field holds the type
// emitted for the top-level element declaration it names, or, for a head the
// list above names, that head's sealed interface.
//
// Then, after every other declaration and in the order the walk first needs
// each, Generate emits:
//
//   - one datatype struct per date, time or duration datatype, one for QName
//     and NOTATION together, and PrecisionDecimal followed by its sealed
//     interface and that interface's four arms, each that a declaration's type
//     or a value field is declared over
//   - the five raw-content structs once an element's type is xs:anyType, a
//     model group holds a wildcard particle, or a type has an {attribute
//     wildcard} or {open content}
//   - the generic struct MixedChild once a field of mixed content holds an
//     element
//   - the generic sealed interface Nillable and its arms Nilled and Content
//     once a field holds a nillable element or the package defines the type
//     of a nillable top-level declaration other than one over AnyType or a
//     governing types' interface; an aliased one's nilled value is its
//     owner's Nillable (Generate)
//   - one attributes struct per complex type with attribute fields a nillable
//     element has
//   - one sealed interface per union simple type a declaration's type, a value
//     field, a list's item or a union's member is declared over, each followed
//     by one variant type per basic member
//
// Generate declines everything outside this slice, which the rules in the
// eight sections that follow, "Simple types" to "Element declarations", state.
//
// # Simple types
//
//   - An element whose {type definition} is a simple type gets a named type
//     over string for a special type (Datatypes §2.4.2 dt-special),
//     xs:anySimpleType or xs:anyAtomicType, known by identity whatever its
//     {variety}, and otherwise over the atomic Go type an atomic simple type
//     gets, over a slice of one, or over the union's sealed interface. A
//     special type's string holds the literal as a string: neither a value of
//     the type nor an xsi:type naming another type is represented.
//   - For an atomic type, the nearest of the eight bounded integer types on the
//     type's {base type definition} chain (§3.16.1), the type itself first,
//     gives the Go integer whose range is exactly its value space (Datatypes
//     §3.4.16–§3.4.19, §3.4.21–§3.4.24): long gives int64, int int32, short
//     int16, byte int8, unsignedLong uint64, unsignedInt uint32, unsignedShort
//     uint16, unsignedByte uint8. Failing one, a chain that reaches xs:integer
//     gives big.Int, which holds every integer (Datatypes §3.4.13): xs:integer,
//     the four unbounded integer types and every type derived from them other
//     than through the eight bounded ones; and a chain that reaches
//     dateTimeStamp, dayTimeDuration or yearMonthDuration gives that builtin's
//     datatype struct.
//   - Failing that, the type's {primitive type definition} (Datatypes §4.1.1)
//     chooses: string and anyURI give string, boolean gives bool, float gives
//     float32 and double float64, whose IEEE 754 binary32 and binary64 value
//     spaces (Datatypes §3.3.4.1, §3.3.5.1) those Go types hold exactly,
//     decimal gives big.Rat, which holds every decimal value exactly (Datatypes
//     §3.3.3), hexBinary and base64Binary give []byte, which holds every finite
//     sequence of octets exactly (Datatypes §3.3.15.1, §3.3.16.1), nil and the
//     empty slice being one value, no octets, and dateTime, time, date,
//     gYearMonth, gYear, gMonthDay, gDay, gMonth and duration each give their
//     datatype struct, QName and NOTATION give QName's (Datatypes §3.3.18,
//     §3.3.19), and precisionDecimal gives its datatype struct PrecisionDecimal
//     (precisionDecimal §3.1). That Go integer, string, bool, float32, float64,
//     big.Int, big.Rat, []byte or datatype struct is the type's atomic Go type.
//   - A date, time or duration datatype struct has one field per property its
//     datatype's values carry (Datatypes §3.3.6.1, §3.3.7.1–§3.3.14.1,
//     §3.4.26–§3.4.28), in the order of the seven-property model (§D.2.1) or of
//     duration's two properties: Year a big.Int; Month, Day, Hour and Minute a
//     uint8; Second a big.Rat; TimezoneOffset, in minutes, an int16 for
//     dateTimeStamp, whose values always carry one, and a *int16, nil when
//     absent, for the others; Months a big.Int and Seconds a big.Rat, duration
//     having both, dayTimeDuration Seconds alone and yearMonthDuration Months
//     alone.
//   - A date, time or duration datatype struct holds every value of its
//     datatype exactly, in the local property values the model stores rather
//     than converted to UTC (§D.2.1). It also holds struct values no value maps
//     to, such as a Month of 13, a Day beyond its month's last, or Months and
//     Seconds of opposite signs, and it represents neither its datatype's
//     equality nor its order.
//   - QName's datatype struct, which NOTATION shares, holds the expanded name a
//     literal resolves to (Datatypes §3.3.18, §3.3.19): Space is the namespace
//     name, "" for none, and Local the local part; no prefix is represented. It
//     also holds struct values no value maps to, such as a Local that is not an
//     NCName or, for NOTATION, a name no <notation> declares.
//   - PrecisionDecimal holds one precisionDecimal value (precisionDecimal §3.1
//     sec-vs-pD) as its one field Value, of the sealed interface
//     PrecisionDecimalValue, the closed-sum exception as a choice's is: one
//     method, unexported, "is" plus the interface's name, and one arm per case
//     of the value's ·numericalValue· (vp-pd-numVal), emitted after the
//     interface in this order. PrecisionDecimalValueNumerical holds Coefficient,
//     a big.Int, the value's significand, never negative; Scale, a big.Int, its
//     ·scale· (vp-pd-precision); and Negative, its ·sign· (vp-pd-sign), so that
//     the value is Coefficient × 10^−Scale, negative when Negative.
//     PrecisionDecimalValuePositiveInfinity,
//     PrecisionDecimalValueNegativeInfinity and PrecisionDecimalValueNotANumber,
//     the special values (dt-specialvalue), have no field: their ·scale· is
//     absent, and their ·sign· absent for notANumber and given by the
//     infinities. So 3 and 3.00 are two values, and 0 and −0 two, while the
//     literals of one value, such as 3.0e2 and 30e1, or INF and +INF, are one:
//     no lexical form is represented.
//   - PrecisionDecimal holds every value of its datatype exactly. It also holds
//     struct values no value maps to, a nil Value or a negative Coefficient,
//     and it represents neither its datatype's equality nor its order: 0 and −0
//     are equal, and NaN is incomparable with every value, itself included
//     (precisionDecimal §3.1).
//   - The generated file imports math/big exactly when a declaration
//     names it: a big.Int or big.Rat, a datatype struct, all but
//     GMonthDay, GDay, GMonth, QName and PrecisionDecimal holding one, or
//     PrecisionDecimalValueNumerical.
//   - A big.Int or big.Rat is held by value wherever a declaration names it
//     without a pointer, and [math/big] supports no shallow copy of either: a
//     shallow copy of one, or of a struct holding one, shares its backing
//     words, so an in-place call on one, such as Add, can change the other.
//     Copy one with [math/big.Int.Set] or [math/big.Rat.Set] instead. A pointer
//     to one, which an optional field holds, is shared by a copy of the
//     struct holding it; Set copies its pointee. A named type over big.Int or
//     big.Rat, an element's over its simple type or a union's variant, has none
//     of math/big's methods, nor does a pointer to it: convert it to *big.Int
//     or *big.Rat, as in (*big.Int)(&c), to print or compute with it.
//   - A list type (Datatypes §2.4.1.2) gives a slice of the Go type its {item
//     type definition} (§3.16.1) gets, an atomic Go type or a union's sealed
//     interface, a restriction of a list taking its base's item (§3.16.2.3);
//     the list declines exactly when its item does, by the item's construct.
//     Wherever a field holds a list, the pointer and slice rules below apply to
//     that slice as to any atomic Go type; in a field that is not a pointer,
//     nil and the empty slice are one value, the empty list. Facets are not
//     represented and do not change the Go type a simple type gets, and a named
//     user simple type other than a union gets no Go type of its own.
//   - A union type (Datatypes §2.4.1.3) gives a sealed interface whose one
//     method is unexported, "is" plus the interface's name, and one variant
//     type per basic member (dt-basicmember), emitted after the interface in
//     basic-member order: its {member type definitions} (§3.16.1), a
//     restriction of a union taking its base's (§3.16.2.1), in order, each
//     member that is itself a union replaced by its own basic members, and each
//     member kept at its first position only, a list member being basic. Each
//     variant is a named type over the Go type its member gets, an atomic Go
//     type or a list's slice, and implements the method; consumers type-switch
//     over the variants.
//   - Each union, named or anonymous, gets one interface however many
//     declarations reach it, and a restriction of a union gets its own. The
//     union declines exactly when one of its basic members does, by that
//     member's construct, at the first declining member in basic-member order.
//   - A union's interface does not enforce the ·active basic member·, the first
//     member in order that accepts a literal: with xs:int first, a string
//     variant can hold "5", which xs:int accepts. Facets on the union itself
//     are not represented. A union with no basic member, which §3.16.1 admits
//     though no schema document yields one
//     (src-union-memberTypes-or-simpleTypes), gets its interface alone, which
//     no variant implements.
//
// # xs:anyType
//
//   - An element whose {type definition} is xs:anyType (§3.4.7
//     any-type-itself), named by its type attribute or the default for an
//     element declared with no type and no substitutionGroup (§3.3.2), holds
//     its raw content. A top-level element gets a named type over the struct
//     AnyType. A local element's field, and a choice alternative's branch,
//     holds AnyType, by the occurrence rules below. This is xs:anyType's alone:
//     a user complex type of the same shape, or derived from xs:anyType, is a
//     complex type as the complex-type bullets below state.
//   - AnyType holds the element's [attributes], xsi: ones included, in document
//     order as AnyAttribute values of Space, Local and Value, at most one per
//     expanded name, which the struct does not enforce; then its in-scope
//     namespace bindings as Namespaces, as the bullet after next states; then
//     its mixed content as Text, the characters before the first child
//     element, "" for none, and Children, one AnyChild per child element in
//     order, holding that child as Element and as Tail the characters after
//     it, before the next child or the end, so that each gap between children
//     is one string.
//   - An AnyElement holds a child's expanded name, Space and Local, and its own
//     content as an AnyType: a wildcard's match is held raw, whether or not a
//     declaration or an xsi:type would govern it. AnyType reaches itself only
//     through the slice Children, so no element of type xs:anyType closes a
//     struct-value recursion, and none of the five names math/big.
//   - AnyType's Namespaces holds the element's [in-scope namespaces],
//     inherited bindings included, so that a prefix inside a value, such as an
//     xsi:type's or a QName's, resolves from the struct (Datatypes §3.3.18):
//     one AnyNamespace per bound prefix, Prefix "" for the default namespace
//     and Space the namespace name, sorted by Prefix, nil for none. It never
//     holds xml, which is bound everywhere, nor xmlns, nor a prefix or a
//     default undeclared there, so that no "" entry means an unprefixed name
//     is in no namespace. The struct does not enforce the order, unique
//     prefixes, a non-empty Space, or the absence of xml and xmlns; codec's
//     Append refuses a value that breaks them, its doc's item 6.
//
// # Complex types
//
//   - An element whose {type definition} is a complex type other than
//     xs:anyType with {abstract} false, named or anonymous, gets a type of
//     its own whatever its derivation, restriction or extension, of complex or
//     simple content (§3.4.2.2 dcl.ctd.ctsc, §3.4.2.3 dcl.ctd.ctcc). The type
//     is built from its own {content type} (§3.4.2.3.3 dcl.ctd.ctcc.common,
//     §3.4.2.2 dcl.ctd.ctsc) and {attribute uses}, which hold the uses it
//     inherits, all of an extension's base's and those of a restriction's base
//     it neither overrides nor prohibits (§3.4.2.4 dcl.ctd.attuses), and has
//     no Go-level relation to its base's: no embedding, no conversion.
//   - A complex type's {assertions}, inherited ones included (§3.4.2.1
//     dcl.ctd.common), are accepted and not represented. An assertion is one
//     more condition an instance must satisfy and adds no content or attribute
//     (§3.4.4.2 cvc-complex-type clause 6). So the type emits exactly as it
//     would without them, a value of it may break one, and enforcing them on a
//     value is the validator's; on a document it decides it is a fast
//     function's too ("# The Emitter seam").
//   - The complex type has one of four contents: empty content ({variety} empty,
//     §3.4.1); simple content ({variety} simple), which gives a struct of the
//     value field stated below and the attribute fields; or element-only or
//     mixed content (§3.4.2.3.3 dcl.ctd.ctcc.common), with or without {open
//     content}, whose {particle}, which carries the <sequence>'s, <choice>'s or
//     <all>'s own {min occurs} and {max occurs} (§3.9.1), or a <group ref>'s,
//     whose {term} is the referenced definition's {model group} (§3.7.2), holds
//     a sequence, a choice or an all group of element, wildcard (§3.10.2.1
//     dcl.wc.p) and model group particles, each model group particle, inline or
//     a <group ref>, a sequence, choice or all group that holds the same:
//     element particles are local element declarations, and <element ref>
//     particles, whose {term} is the top-level declaration the ref names
//     (§3.3.2.4).
//   - A sequence or an all group gives a struct, and so does empty content,
//     with no particle field; a struct with no field is spelled struct{}.
//   - Mixed content ({variety} mixed, §3.4.1) gives the struct element-only
//     content of the same {particle} gives, with two changes. Its first field,
//     ahead of every field the rules from "Simple types" to "Element
//     declarations" give, is Text, a string holding the characters before the
//     first child element, "" for none. And every field its particles give for
//     an element particle, in the struct, in an occurrence type, or in a
//     choice's or a flattened interface's branch struct, holds MixedChild[T] in
//     place of the T it would hold, whatever T is, a sealed interface included:
//     MixedChild holds that child as Element and as Tail the characters after
//     it, before the next child or the end, and the occurrence rules below apply
//     to MixedChild[T] as to any struct, so {min occurs} 0 with {max occurs} 1
//     gives *MixedChild[T]. A wildcard particle's field holds AnyChild in place
//     of AnyElement. A field holding a model group's occurrence type, a choice's
//     interface or a flattened field's slice is not wrapped: it is not a child
//     element.
//   - So the instance's character data round-trips: Text, then each child in
//     the order the struct holds it, each followed by its Tail. The characters
//     are raw and of no simple type ({simple type definition} is ·absent·,
//     §3.4.2.3.3 dcl.ctd.ctcc.common clauses 4.1.2, 4.2.3 and 6.2, and §3.4.4.2
//     cvc-complex-type clause 1.4 validates the element children alone); mixed
//     content with an empty {particle} gives Text and the attribute fields
//     alone. A present MixedChild whose Element is a nil sealed interface is
//     not a child.
//   - Mixedness is read from the type's own {content type}, never its base's: a
//     restriction of a mixed base whose own content is element-only gets
//     neither Text nor MixedChild, and an extension of a mixed base is mixed
//     (§3.4.2.3.3 clause 4.2, cos-ct-extends clause 1.4.3.2.2.1), its base's
//     particle fields wrapped as its own are.
//   - Simple content gives a struct whose first field, the value field, is
//     named from the local name value and holds a special type's string, the
//     atomic Go type, the slice, or the union's sealed interface its {simple
//     type definition} gives as an element's {type definition} does, never a
//     pointer to it; the value field declines exactly when that type does, by
//     the type's construct. That type is the base itself for an extension of a
//     simple type, the base's own for an extension of a complex type, and for a
//     restriction an anonymous restriction of the base's own or of an inline
//     <simpleType>, whose facets are not represented (§3.4.2.2 dcl.ctd.ctsc).
//   - A choice gives a sealed interface, the closed-sum exception, which a
//     complex type's content {particle} gives as the type itself unless a rule
//     below gives a struct holding it: an interface whose one method is
//     unexported, "is" plus the interface's name, and one branch struct per
//     alternative in particle order, emitted after the interface, each holding
//     the fields the alternative's particle gives as a particle of a sequence
//     would, its {min occurs} 0 read as 1 and its {max occurs} kept — an
//     element or a wildcard its one field, a sequence occurring exactly once
//     the fields of its own particles, any other model group its one field —
//     and implementing the method; consumers type-switch over the branches,
//     and "N pointer fields, exactly one non-nil" never appears. codec.Decode
//     of a type holding an interface with branches takes codec.WithBranches
//     given one value of each branch struct. A choice with no {particles},
//     which matches no sequence of children, the empty one included (§3.8.4.3
//     cvc-model-group), gets the interface alone, which no branch implements,
//     so its one value is nil, and which a content {particle} gives as the
//     type itself, or a field gives, as it does any choice.
//   - One occurrence of a choice with {particles} matches nothing exactly when
//     one of its alternatives is emptiable (§3.8.6.6 cos-choice-range,
//     §3.9.6.3 cos-group-emptiable), and the nil interface is the one value for
//     that empty match: no branch holds it, an element or a wildcard
//     alternative with {min occurs} 0 and {max occurs} 1 giving a value field,
//     never a pointer. A repeated choice's slice holds one item per occurrence
//     that matches something, so it does not count occurrences that match
//     nothing and holds fewer items than the choice's {min occurs} where the
//     occurrences it lacks match nothing (§3.9.4.3 cvc-accept 3.1-3.3).
//   - A choice particle one of whose alternatives' term is a model group,
//     inline or through <group ref>, one occurrence of which is emptiable
//     ([xsd.Schema.ParticleEmptiable]), whatever the alternative's own {min
//     occurs} and the choice's own occurrence, the content {particle}
//     included, is flattened, as stated below: a branch over that alternative
//     would hold the empty match.
//
// # Substitution groups
//
//   - An <element ref> particle to a head that has {abstract} true, or whose
//     substitution group ([xsd.Schema.SubstitutionGroup], §3.3.6.4 key-eq)
//     holds a declaration with {abstract} false other than the head, gives a
//     field holding a sealed interface over the group's declarations with
//     {abstract} false, the closed-sum exception as a choice's is: one method,
//     unexported, "is" plus the interface's name, and one branch struct per
//     such declaration, the head included when it has {abstract} false, in the
//     order [xsd.Schema.Elements] returns them, emitted after the interface,
//     each holding one field, named from the declaration's local name, of the
//     type emitted for that top-level declaration, and implementing the method.
//     codec.Decode takes codec.WithBranches for the interface as for a
//     choice's. The field takes the occurrence rules below.
//   - A substitution group's declarations' own types are emitted unchanged,
//     each at its own position, and one interface is emitted per head however
//     many particles reach it.
//   - A head with {abstract} false whose {disallowed substitutions} contains
//     substitution (cos-equiv-derived-ok-rec clause 2.1), or whose group holds
//     no other declaration with {abstract} false, gives the field of an
//     <element ref> particle to it the head's own type. {abstract} is read per
//     declaration once the group is taken: an abstract declaration gets no
//     branch, and the members the group holds through it
//     (cos-equiv-derived-ok-rec clause 2.2) get theirs. An abstract head whose
//     group holds no other declaration with {abstract} false gets the interface
//     alone, whose one value is nil. Where the interface is first needed, each
//     branch's declaration is checked in group order as at an <element ref>
//     particle to it, its properties and the shape of its type, so a declining
//     one declines the interface there.
//
// # Particles
//
//   - A sequence or all group {particle} that is not spliced, a choice
//     {particle} that occurs other than exactly once, or a choice {particle}
//     that occurs exactly once and either has {particles} one occurrence of
//     which is emptiable or whose type has mixed content, an attribute use
//     other than one of xsi:nil, an {attribute wildcard} or {open content}
//     (§3.4.2.4 dcl.ctd.attuses, §3.4.2.5 dcl.ctd.anyatt, §3.4.2.3.3
//     dcl.ctd.ctcc.common), inherited ones included, gives a struct whose first
//     field, after mixed content's Text, holds what one occurrence of its model
//     group gives — a struct of the sequence's or all group's particle fields
//     alone, or the choice's sealed interface — by the occurrence rules below,
//     followed by the open-content field and the attribute fields; the field
//     and that type are named as if from the local name sequence, choice or all
//     ("Naming"). A model group particle in a sequence or as a choice's
//     alternative, a choice or a sequence that is not spliced, gives one such
//     field in the same way, a choice occurring exactly once giving the bare
//     interface. The occurrence's fields lie behind that slice, pointer or
//     interface, so no struct-value recursion passes through it. A flattened
//     particle gives in place of either field the flattened field stated
//     below.
//   - Each particle of a sequence gives one field, in particle order, but a
//     sequence particle spliced by the occurrence rules below, inline or a
//     <group ref> to a sequence group, which gives in its place the fields its
//     own particles give, so an extension (§3.4.2.3.3 clause 4.2.3.3) gives its base
//     particle's fields and then its own: a local element with a simple type
//     gets a special type's string, the atomic Go type, the slice, or the
//     interface an element's type is declared over, one with an anonymous
//     complex type of the same shape gets a struct or interface of its own,
//     emitted after its parent.
//   - A local element with a named complex type of the same shape gets the
//     struct or interface emitted for that type, once per expanded name, after
//     the parent of the first local element of that type, and shared by every
//     local element of that type in any parent, the type's own included; a
//     top-level element of that type keeps the type named from the element.
//   - A type nested in a named complex type is emitted once per path of
//     expanded names from that type, after the first element whose walk reaches
//     it, and every element of that type or of a type extending it, top-level
//     or local, shares it; a type nested in a model group definition is emitted
//     once per path of expanded names from that group, after the first element
//     whose walk reaches it, and every <group ref> particle to the group shares
//     it, each element the group declares being one component (§3.7.2); two
//     sibling local elements whose expanded names differ only in {target
//     namespace} (§3.3.2.3), a qualified x beside an unqualified x, get a type
//     each.
//   - An <element ref> particle gets the type emitted for the top-level element
//     declaration it names, named from that element whatever its type
//     definition, or the sealed interface over its substitution group as stated
//     above, and its field is named from that declaration's local name.
//   - A wildcard particle gives one field named Any by "Naming", holding
//     AnyElement, or AnyChild in mixed content, by the occurrence rules
//     below. Neither its {namespace constraint} nor its {process contents}
//     (§3.10.1) is represented: the field holds elements the wildcard would
//     not admit (cvc-wildcard), and holds every match raw whether a strict or
//     lax wildcard would assess it; enforcing either is the validator's.
//   - A wildcard particle's field, in a struct, an occurrence type or a
//     choice's branch, holds the children attributed to the wildcard: a child
//     that an element particle could take in its place, every child before it
//     attributed as it is, is the element particle's (§3.8.4.2
//     key-competing-paths, key-vpath; §3.8.6.4 cos-nonambig), which the
//     struct does not enforce. In a sequence or a choice, whose fields hold
//     their children in the order the instance does, a value holding such a
//     child in the wildcard's field is one no validation-path yields: it
//     writes either the children of another value, the validation-path's, or
//     children no validation-path accepts, as of sequence(any?, a) an Any
//     holding <a/> and A write <a/><a/>. A child no element particle can take
//     at its point is the wildcard's whatever its name: of sequence(a, b?,
//     any?), the children <a/><b/> give A and B, never A and an Any holding
//     <b/>, and <a/><b/><b/> give A, B and an Any holding the second <b/>. In
//     an all group, whose fields hold no order, the attribution is of the
//     children the value writes: of all(a, any), the children <a/><a/> give A
//     and an Any holding the second <a/>, but a value holding in the
//     wildcard's field a child that an element particle whose field is below
//     its {max occurs} would take is one no validation-path yields, as of
//     all(a?, any) an Any holding <a/> beside no A writes <a/>, which no
//     validation-path accepts.
//   - A named complex type, a top-level element through <element ref>
//     particles, or a local element of an anonymous type through <group ref>
//     particles to the group declaring it, that reaches itself through elements
//     that each occur exactly once in a sequence or all group that is a
//     {particle} occurring exactly once or in a sequence or all group spliced
//     into one, and whose types are not choices, declines: its Go type would
//     hold itself as a struct value. Such a type has no finite valid instance:
//     an instance valid against it holds another (§3.8.4.3 cvc-model-group,
//     cvc-complex-type, cvc-elt). Every recursion a finite valid instance can
//     close already passes a pointer, a slice or an interface, so the decline
//     needs no pointer break. A field holding a substitution group's
//     interface, a governing types' interface, or a nillable element's
//     Nillable, holds no struct value, so no recursion passes it; a type a
//     branch of a governing types' interface holds is checked for one from
//     that branch.
//   - {max occurs} above 1 or unbounded gives a slice whatever {min occurs} is,
//     of a list's slice too ([][]T); {min occurs} 0 with {max occurs} 1 gives a
//     pointer to a struct, atomic Go type, or list's slice (*[]T), and the bare
//     interface, a choice's, a union's, a substitution group's, a governing
//     types' or a nillable element's Nillable, never a pointer to one, nil
//     meaning absent.
//   - A sequence or all group particle, the content {particle} or nested, is
//     spliced, giving in its place the fields its own particles give and no
//     field of its own, when it occurs exactly once, or with {min occurs} 0
//     and {max occurs} 1 when one occurrence of its model group can match
//     nothing (§3.9.6.3 cos-group-emptiable, §3.8.6.5 cos-seq-range): each of
//     its particles then has a value for matching nothing, so its absence and
//     its empty match are one value, never a nil and a non-nil pointer. A
//     sequence particle with {max occurs} above 1 or unbounded one occurrence
//     of which can match nothing is flattened, as stated below, whatever its
//     {min occurs}: a slice of its occurrences would hold an empty match both
//     as no item and as items that match nothing. So is a model group
//     particle with {max occurs} above 1 or unbounded whose model group has,
//     inline or through <group ref>, a particle that repeats — its {max
//     occurs} above 1 or unbounded and other than its {min occurs} — at both
//     its edges. A particle is at both edges of a model group when it is one
//     of the group's particles and, if the group is a sequence, each other
//     particle of that sequence is emptiable (xsd.Schema.ParticleEmptiable); or
//     when it is at both edges of the model group of such a particle that does
//     not repeat. Every alternative of a choice is at both edges. A slice of
//     its occurrences would hold one child sequence under more than one
//     grouping into occurrences (§3.9.4.3 cvc-accept).
//   - A model group particle meeting one of those three gates — a choice
//     with an alternative whose term is an emptiable model group, a repeated
//     emptiable sequence, a repeated model group with a repeating edge — is
//     flattened when it is the first such particle on the walk from the
//     content {particle} inward: the walk tests a particle before the
//     particles of its model group, and the model groups inside a flattened
//     one are its reach's, each given no field, no type and no gate test of
//     its own. A flattened particle, the content {particle} or nested, inline
//     or a <group ref>, gives one field, named as if from the local name
//     sequence or choice ("Naming"), holding a slice of a sealed interface
//     whatever the particle's occurrence, a choice occurring exactly once
//     included, nil and the empty slice being one value, no child. The
//     interface is the closed-sum exception as a choice's is: one method,
//     unexported, "is" plus the interface's name, and one branch struct per
//     basic particle (Structures §2.2.3.2 key-basic-particle) the particle's
//     model group reaches, emitted after the interface in reach order, each
//     implementing the method. The reach is a depth-first walk of the model
//     group's {particles} in order, an element particle, local or an <element
//     ref>, or a wildcard particle being one basic particle, and a model group
//     particle, inline or a <group ref>, giving in its place its own model
//     group's; it never enters an element's type. Each point of that walk is a
//     branch of its own, so a <group ref> reaching one group twice, or two
//     local declarations of one name, give two branches. A model group
//     reaching no basic particle gives the interface alone, which no branch
//     implements. Inside it a particle with {max occurs} 0 declines at any
//     depth, before any branch is emitted, and a local element declaration
//     with {abstract} true at its branch.
//   - A flattened interface's branch struct holds one field, the one its basic
//     particle would give occurring exactly once as a particle of a sequence,
//     never a pointer or a slice: an element's type, through a substitution
//     group's or governing types' interface and Nillable as stated below, and
//     MixedChild in mixed content; or a wildcard's AnyElement, AnyChild in
//     mixed content. The slice holds one item per child element the particle
//     matches, in document order, each in a branch whose basic particle
//     accepts it; a nil item is not a child. The grouping of those children
//     into occurrences of the model group, and of each group inside it, is not
//     represented: the spec fixes no partition of them into occurrences
//     (§3.9.4.3 cvc-accept clause 3 and its Note). The slice also holds child
//     sequences the particle does not accept, in another order, count or
//     grouping, which the struct does not enforce. Under Unique Particle
//     Attribution a child sequence has at most one validation-path (§3.8.4.2
//     key-vpath), but a slice may hold a child in a branch other than the one
//     that path takes, as two branches whose particles both accept it can;
//     attributing each child to its particle is the validator's and the
//     codec's, as for a wildcard particle's field. The field lies behind its
//     slice, so no struct-value recursion passes through it.
//   - An all group gives the fields a sequence of the same particles gives, in
//     particle order, by the same occurrence rules, an all group particle
//     occurring exactly once in it, a <group ref> to an all group (§3.8.6.2
//     cos-all-limited clause 1.3), giving in its place the fields its own
//     particles give. The order in which its children occur in the instance is
//     not represented: each field holds, in order, the children its particle
//     accepts, and how one particle's children interleave with another's is
//     lost. Every such interleaving is valid (§3.8.4.1.3 all-mg: an all group's
//     language is the interleave of its particles').
//
// # Open content
//
//   - A complex type's {open content} (§3.4.2.3.3 dcl.ctd.ctcc.common clauses 5
//     and 6), read from its own {content type}, so one an extension inherits
//     counts (clauses 4.2.2 and 4.2.3) and an <openContent mode="none"> adds
//     none of its own, so an extension keeps the {open content} its base's
//     {content type} carries (clause 6.1), gives one field in the struct the
//     type itself gives, never in an occurrence type or a branch struct, after
//     the particle fields and before the attribute fields, named as if from the
//     local name openContent ("Naming"), so that beside an element openContent,
//     which keeps OpenContent, the field is OpenContent2. The field is a slice
//     of AnyElement, or of AnyChild in mixed content, never a pointer, nil and
//     the empty slice being one value. Empty explicit content that clause 6.2
//     makes element-only, with a sequence of no {particles}, gives a struct
//     holding the field alone.
//   - The open-content field holds, in order, the children attributed to the
//     open content (§3.4.4.4): a child that the {particle} could take at that
//     point in the sequence is the particle's, which the struct does not
//     enforce (§3.4.4.3 cvc-complex-content clauses 2.3 and 3.3). Each field
//     holds its own children in order, and how the open content's children
//     interleave with the particle's is not represented: under {mode}
//     interleave they may occur anywhere among them, and under suffix every
//     one follows them all (clauses 2 and 3). Neither the {mode} nor the
//     {wildcard}'s {namespace constraint} or {process contents} (§3.10.1) is
//     represented; enforcing either is the validator's.
//
// # Attributes
//
//   - Each attribute use of a type emitted as a struct, but one whose
//     {attribute declaration} is the built-in xsi:nil, gives one field after
//     the particle fields and the open-content field, or the value field, if
//     any, in the order [xsd.ComplexType.AttributeUses] returns its {attribute
//     uses} (§3.4.2.4). The field is named from the attribute declaration's
//     local name, so a qualified and an unqualified attribute of one local
//     name, or an attribute named like an element of the struct, like the
//     open-content field or like the value field, take the suffix "Naming"
//     states, the later field taking it: an attribute value beside the value
//     field gives Value2.
//   - An attribute use's {type definition}, xs:anySimpleType for a declaration
//     with no type attribute and no <simpleType> child (§3.2.2.1
//     dcl.att.global, §3.2.2.2 dcl.att.local), gives a special type's string,
//     an atomic Go type, a slice, or a union's sealed interface, as an
//     element's does. {required} true gives that type, and so does an
//     effective value constraint (below) on a use whose declaration is not a
//     built-in xsi: one; any other use gives a pointer to it (*[]T for a
//     list), but the bare interface for a union, nil meaning absent from the
//     post-schema-validation infoset.
//   - The use's effective value constraint (§3.5.4 key-evc), default or fixed,
//     whether the use or a global declaration it references carries it, is
//     accepted and changes the field's Go type as above, not its name. The
//     field holds the attribute of the post-schema-validation infoset, so for
//     an optional use whose declaration is not a built-in xsi: one, an absent
//     attribute's field holds the constraint's value (§3.4.4.2 key-dflt-att,
//     §3.4.5.1 sic-attrDefault). Enforcing a fixed value is the validator's.
//   - An {attribute wildcard} of a type emitted as a struct, its own, one an
//     extension inherits, or one an attribute group reference or the schema's
//     defaultAttributes brings (§3.4.2.5 dcl.ctd.anyatt), gives one field after
//     every attribute field, the struct's last, named as if from the local name
//     anyAttribute ("Naming"), so that an attribute anyAttribute gives the
//     wildcard's field AnyAttribute2.
//   - An {attribute wildcard}'s field is a slice of AnyAttribute, never a
//     pointer, nil and the empty slice being one value, and holds the element's
//     [attributes] that no attribute use's declaration names, in document
//     order, but xsi:type, xsi:nil, xsi:schemaLocation and
//     xsi:noNamespaceSchemaLocation (cvc-complex-type clause 2, a use taking
//     precedence by clause 2.1), at most one per expanded name and none named
//     like a declared use, which the struct does not enforce; AnyType's
//     Attributes, by contrast, holds the xsi: ones.
//   - Neither an {attribute wildcard}'s {namespace constraint} nor its {process
//     contents} (§3.10.1) is represented: the field holds attributes the
//     wildcard would not admit (cvc-wildcard, cvc-complex-type clause 2.2.2),
//     and holds every match raw whether a strict or lax wildcard would assess
//     it; enforcing either is the validator's.
//
// # Element declarations
//
//   - An element declaration with {nillable} true (§3.3.1 ed-nillable) and no
//     {value constraint} of {variety} fixed is nillable: a field over it holds,
//     in place of the T the rules from "Simple types" to "Element declarations"
//     give it, Nillable[T, A], a generic sealed interface, the closed-sum
//     exception as a choice's is, whose one method is unexported and takes T
//     and A, so that an arm implements it for its own type arguments alone. Its
//     arms are Nilled[T, A], holding as Attributes the attributes of a nilled
//     element, which has no character or element children (§3.3.4.3 cvc-elt
//     clause 3.2.3) and keeps its attributes (§3.4.4.2 cvc-complex-type clauses
//     2 to 4), and Content[T, A], holding T as Content for an element that is
//     not nilled. The three are emitted once per package. The field takes the
//     occurrence rules above as a sealed interface: the bare interface, nil
//     meaning absent, which a required element's field admits though no valid
//     instance gives it, as a required choice's does; a slice of it when
//     repeated; MixedChild over it in mixed content.
//   - A is struct{} when T is a simple type's Go type or a complex type's with
//     no attribute field, and otherwise T's attributes struct, one per T,
//     shared by every nillable element of that type: T's attribute fields and
//     then its {attribute wildcard} field, named as T names them, so an
//     attribute value beside the value field keeps Value2, and no value, Text,
//     particle or open-content field. Neither T nor A holds xsi:nil: an {attribute
//     wildcard}'s field excludes it, as stated above, and an attribute use
//     whose {attribute declaration} is the built-in xsi:nil (§3.2.7.2) gives no
//     field, whatever the element's {nillable}. An interface T keeps its own
//     nil inside Content, so an absent element, a nilled one and an emptiable
//     choice's empty match are three values.
//   - No field holding AnyType is wrapped: xs:anyType's AnyType holds xsi:nil
//     among its Attributes. Nor is a field holding a substitution group's
//     interface or a governing types' interface: each branch of the former
//     wraps its field when its own declaration, the head's when it has a
//     branch, is nillable, and each branch of the latter when the declaration
//     whose governing types it holds is. A nillable top-level declaration's
//     type is emitted unchanged, Nillable over it being a nilled root's value.
//     A declaration with {nillable} true and a fixed {value constraint} emits
//     as if {nillable} were false: every nilled instance of it is invalid
//     (cvc-elt clause 3.2.3.2).
//   - A top-level element declaration with {abstract} true (§3.3.1
//     ed-abstract) gets no type of its own and no branch: no element is
//     valid against it, as a root or in a content model (§3.3.4.3 cvc-elt
//     clause 2), and a field over an <element ref> particle to it holds its
//     substitution group's interface, stated above. Any other member of a
//     substitution group is emitted as every top-level declaration is, and
//     enters the interface of each head whose group holds it.
//   - An element declaration's governing types, which it is emitted from, are the types that can
//     govern a valid instance of it. Their slots are, with a {type table} (§3.12), the types the
//     table can select (§3.3.4.1 key-selected-type): the {type definition} of each of its
//     {alternatives} in order, then that of its {default type definition}, which is the declared
//     {type definition} when the last <alternative> has a test (§3.3.2.1), xs:error, which no
//     instance is valid against (§2.2.1.1 key-error, §3.16.7.3), omitted; and without one, its
//     {type definition}. A complex type with {abstract} true, which no instance is valid against
//     (§3.4.1 ctd-abstract, §3.3.4.4 cvc-type clause 2), gives in its place its members: the named
//     complex types with {abstract} false of the Schema's {type definitions}, in
//     [xsd.Schema.Types] order, ·validly substitutable· for it ([xsd.Schema.ValidlySubstitutable])
//     subject to the declaration's {disallowed substitutions} and its own {prohibited
//     substitutions}, the types an xsi:type that ·overrides· it may name (§3.3.4.2 key-overrides
//     clause 2, §3.3.4.3 cvc-elt clause 4). So a derived type that is itself abstract is no
//     member, though a type derived from it can be; an anonymous one is none; and a member need
//     not be any element's type. Each type is kept at its first slot only: two slots hold one type
//     exactly when both name a type and the names are equal, so two anonymous types are never one.
//     When one type remains, the declaration emits as if that type were its {type definition}.
//     Otherwise it gets, in place of the type it would get, a sealed interface, the closed-sum
//     exception as a choice's is: one method, unexported, "is" plus the interface's name, and one
//     branch struct per type in that order, emitted after the interface, each holding one field of
//     the type a local element of that type occurring exactly once holds, and implementing the
//     method; with no type remaining, the interface alone, whose one value is nil. A field over
//     the declaration takes the occurrence rules below; a top-level declaration's interface is
//     shared by every <element ref> particle to it, and a local one's as an anonymous complex type
//     in its place would be. The types the branches hold are emitted unchanged and carry no
//     method.
//   - Neither an alternative's {test} nor an xsi:type naming a type that is
//     not a governing type (cvc-elt clause 4) is represented: a branch holds a
//     value of its type whatever selected it, and selecting the branch an
//     instance takes is the codec's. Where a slot's type is abstract, its
//     members are the types an xsi:type may name in its place; an xsi:type
//     naming a type derived from a governing type with {abstract} false is
//     not represented.
//   - An element declaration's {value constraint}, default or fixed, and its
//     {identity-constraint definitions} are accepted and not represented. A
//     value constraint supplies a value only for an empty element and changes
//     neither its content nor the type its value is drawn from (§3.3.1). An
//     identity constraint restricts the values an instance holds and adds no
//     content or attribute (§3.11.1). So xsd_gen.go emits the element exactly
//     as it would without either, but for the fixed {value constraint} of a
//     declaration with {nillable} true, stated above, and a field over it
//     holds the post-schema-validation infoset's value, the constraint's for
//     an empty element that is not nilled (cvc-elt clause 5.1); enforcing a
//     fixed value or an identity constraint is the validator's.
//
// # Determinism
//
// The output is a function of the schema and of each document's location
// relative to the target's Dir, so two trees laid out alike under different
// absolute roots produce byte-identical output; "Naming" states where a
// header's location is not relative. Under Generate's import rule it is also
// a function of the earlier targets of the same call: their slice order, their
// Schemas, each owner's Package and import path, and which of them have
// the target's nearest go.mod. No map iteration anywhere near the emitter;
// emission order is the walk's, which document order alone fixes, as
// "Coverage" states (datatype structs, PrecisionDecimal's interface and arms
// with it, raw-content structs, MixedChild, Nillable with its arms, attributes
// structs, and union interfaces with their variants last, in the order the
// walk first needs each). Golden-file tests pin the output.
//
// # Naming
//
// A single namer component owns every XSD-name → Go-identifier decision. Each
// XSD local name becomes an exported identifier: '_' and every rune Go does
// not admit in an identifier break words, every word starts upper-case, and a
// result with no upper-case first letter is prefixed with X. That upper-case
// start is also what keeps every identifier clear of the Go keywords. A
// top-level element's type is named from the element; a named complex type a
// local element reaches, and a named union's interface, from the type; a
// datatype struct, PrecisionDecimal included, from its datatype; the
// raw-content structs, MixedChild, and Nillable and its arms Nilled and
// Content, from fixed local names; and every other type, such as an anonymous
// type, an occurrence type, a branch, a variant, or PrecisionDecimal's
// interface and arms, by a path: a name it lies under, followed by local names
// of its own. A residual collision — two names folding to one identifier,
// among a package's types or one struct's fields — is disambiguated
// deterministically by document order: the later name takes the smallest free
// numeric suffix from 2, so a top-level element ct and a complex type ct
// reached locally take Ct in the order they are first reached.
//
// A type named by a path from a declaration — an anonymous complex type, an
// occurrence type and a flattened group's interface, a local declaration's
// governing types' interface, and an anonymous union but one under a variant —
// takes the shortest suffix of that path that starts at a declared step and is
// unique, and the whole path when no shorter suffix is. A suffix is a run of
// whole steps, each one local name compared as its identifier, so shipTo,
// ShipTo and ship_to are one step. A declared step is the path's root, an
// element, an attribute or its owner, or a named list; a generated word —
// sequence, choice or all, a {type table} branch's step such as alternative2Type
// or defaultType, value, union — starts no suffix. A suffix is unique when no
// other type's whole path ends with it and its identifier is no fixed name's:
// the whole path of a branch, a variant, an attributes struct or an arm is the
// whole path of the name it extends followed by its own local names, and a fixed
// name is one named from an element, a named type or a datatype,
// PrecisionDecimal's interface, a substitution group's interface, or the fixed
// local names above. Uniqueness is measured over every type name the package
// claims, the whole composed Schema's, so a declaration in one document can
// lengthen the name of a type declared in another. Each such type takes the
// suffix of its own whole path, whatever the type it lies under is named
// (element address under element shipTo under element purchaseOrder → Address,
// when no other path ends in address). A branch, a variant, an attributes
// struct, an arm, and an anonymous union under a variant are never shortened:
// each extends the final name of what it extends (OrderLine shortened to Line
// gives the branch LineAlternative2; PriceAttributes follows Price). Shortening
// runs first, and the numeric suffix then runs over the shortened names in
// claim order. Under element order, local elements address, shipTo and billTo,
// and an element address in each of the last two, all of anonymous types, give
// OrderAddress, ShipTo, ShipToAddress, BillTo and BillToAddress, three paths
// ending in address, and a choice in shipTo's type gives ShipToChoice. Each
// arrow below to a path-named type, written → path, gives its whole path.
//
// A package that imports a document's types from an earlier target (Generate)
// claims their names as if it defined them, so its uniqueness is measured over
// the same names, imported ones included. Each alias carries its owner's name,
// which agreement (Generate) makes the name the importer's own composition
// gives it. The fields of an imported type name its owner's types, never the
// importer's.
//
// Generated identifiers are not stable before v1.0: a release may rename any
// type or field this section names.
//
// A top-level element's type is named from the element, its name claimed when the walk first
// reaches the element: at its own position, at the first <element ref> particle to it met before
// that, or at the branch of the first substitution-group interface holding it. A named complex
// type a local element reaches is named from the type (complex type ct → Ct), whichever local
// elements have type ct. An anonymous type nested in either is named by the path of names from
// the named complex type that declares its element, when one does (element x in complex type ct →
// path CtX, whichever elements have type ct or a type extending ct, which reaches it through ct's
// own particle), and otherwise from its nearest named ancestor: the top-level element when the
// element's own type is anonymous (element shipTo under element purchaseOrder → path
// PurchaseOrderShipTo). The original of a complex type a <redefine> redefines has no name (§4.2.4
// src-expredef clause 1.1), so the types of the local elements it declares are named from the
// nearest named ancestor: its element x → path TX for elements of type t, path UX for a type u
// extending t. An anonymous type of a local element a model group definition declares, and every
// type nested in it, is named by the path of names from that group (element e in group g → path
// GE), whichever <group ref> particles reach it. Each such name, a named complex type's or a
// nested anonymous type's, is claimed when the walk first reaches a field holding its type, ahead
// of the names that type's own walk claims (beside a top-level element x, element x in complex
// type ct, holding an <element ref> to a later top-level element ctX → path CtX, and CtX2 for
// ctX). The type for one occurrence of a model group particle is named by the path of names of
// the complex type whose content model holds it — Ct for a named complex type ct, the path an
// anonymous one is named by above, GE for the anonymous type of element e in group g — never from
// a name its interface or a branch claimed, followed by the local name sequence, choice or all of
// each occurrence type enclosing it and then its own (path CtSequence; a choice in that sequence
// → path CtSequenceChoice; a repeated sequence in a branch of named choice type alt, reached by
// element fifth → path AltSequence, never FifthSequenceSequence), and the types nested in its
// particles as if it were absent; it is named and keyed under that complex type whichever <group
// ref> particle brought its group, so two complex types referencing one group get an occurrence
// type each. Its name is claimed when the walk first reaches its field, ahead of the names its
// particles claim (the repeated sequence of complex type rows, holding an <element ref> to a
// later top-level element rowsSequence → path RowsSequence, and RowsSequence2 for rowsSequence).
// A flattened model group particle's sealed interface takes the name its occurrence type would
// take, claimed where that name would be, and is shared as it would be (the repeated sequence
// content particle of element many's anonymous type → path ManySequence); each of its branch
// structs is named from the interface's name plus the basic particle's word: the element
// declaration's local name, the referenced declaration's for an <element ref>, or any for a
// wildcard, the model groups between contributing none, so that two basic particles of one word
// take the numeric suffix in reach order (an unqualified and a qualified element x of
// ManySequence → ManySequenceX, ManySequenceX2). The branches' names are claimed right after the
// interface's, in reach order, each followed by the names its field's type first claims, and the
// types nested in their elements are named as if the flattened group were absent. A choice's
// branch struct is named from its interface's name plus the alternative's local name, its
// compositor for a model group alternative, or any for a wildcard alternative (alternative a of
// interface First → FirstA, a sequence alternative → FirstSequence, a wildcard alternative →
// FirstAny), so two top-level elements of one named choice type get distinct interfaces and
// branches.
//
// A substitution group's interface is named from its head's local name plus
// SubstitutionGroup (head h → HSubstitutionGroup), and each branch from the
// interface's name plus its declaration's local name (member m1 →
// HSubstitutionGroupM1); the interface's name is claimed at the first <element
// ref> particle to the head, then each branch's in group order, each followed,
// when the walk has not reached its declaration yet, by the names that
// declaration's type claims as at an <element ref> particle to it. A governing
// types' interface, a {type table}'s or an abstract complex type's alike, takes
// the name the declaration's own type would take, claimed where that name
// would be: from the element for a top-level declaration, and by the path an
// anonymous complex type of a local one would take (element line in complex
// type order → path OrderLine). Each of its branches is named from the interface's
// name plus the branch's local name: the governing type's local name when it
// is named, a member of an abstract type included (member circle of element
// shape → ShapeCircle), and otherwise alternative and the 1-based position of
// its alternative among the {alternatives}, or default for the {default type
// definition} (a type book, and an anonymous fourth alternative, of interface
// Product → ProductBook and ProductAlternative4; an anonymous default of Memo →
// MemoDefault). An anonymous type a branch holds is named by the interface's
// path followed by the branch's local name and the local name type, every type
// nested in it extending that path, and an anonymous union with union last
// (paths ProductAlternative4Type, OrderLineAlternative2TypeNote,
// UAlternative1TypeUnion). The branches' names are claimed after the
// interface's, at a top-level declaration's own position, in branch order, each
// followed by the names its field's type first claims. Each choice branch's
// name is claimed when the walk reaches its alternative, after the types every
// earlier alternative first needs and ahead of its own, so the raw-content
// structs a wildcard alternative first needs follow its branch and every
// earlier one and precede every later one: alternatives type, a wildcard and
// element of interface Any name the branches AnyType, AnyAny and AnyElement2,
// and the raw-content structs AnyType2, AnyAttribute, AnyChild, AnyElement and
// AnyNamespace.
//
// A datatype struct is named from its datatype's local name (dateTime →
// DateTime, gYearMonth → GYearMonth, dayTimeDuration → DayTimeDuration, QName
// → QName, which an xs:NOTATION type shares), claimed when the walk first
// needs it: for a top-level element of a simple type, ahead of that element's
// own type, so that a top-level element date of type xs:date names its type
// Date2; for a field of a struct, the value field and attribute fields
// included, after that struct's own name, so that a top-level element date
// whose complex type extends xs:date names its type Date and the datatype
// struct Date2. PrecisionDecimal's interface is named from the path
// precisionDecimal, value, and each arm from the interface's name plus
// numerical, positiveInfinity, negativeInfinity or notANumber
// (PrecisionDecimalValueNotANumber), the five claimed in that order right
// after PrecisionDecimal's own name. The raw-content structs are named
// AnyType, AnyAttribute, AnyChild, AnyElement and AnyNamespace, claimed
// together in that order when the walk first reaches a declaration of type
// xs:anyType or a wildcard particle, ahead of that declaration's own type, so
// that a top-level element anyType with no type names its type AnyType2; or
// when it first reaches the {open content} of a type emitted as a struct,
// after that struct's own name and the types its particle fields first need,
// or its {attribute wildcard}, after the types its other fields first need,
// so that a top-level element anyType whose anonymous complex type has an
// <openContent> or an <anyAttribute> names its type AnyType and the
// raw-content structs AnyType2, AnyAttribute, AnyChild, AnyElement and
// AnyNamespace. A wildcard particle's field is named as if from local name
// any, a model group particle's, holding its occurrence type or flattened, as
// if from its compositor's local name, sequence, choice or all, an {open
// content}'s as if from local name openContent, and an {attribute wildcard}'s
// as if from local name anyAttribute. Mixed content's Text field is named as
// if from local name text, ahead of the particle fields, so that an element
// text in it gives the field Text2. The generic struct MixedChild is named
// from local name mixedChild, claimed when the walk first needs it as a
// datatype struct is: for an element field of mixed content, after that
// struct's own name and ahead of the names the field's type first claims, so
// that an <element ref> particle there to a top-level element mixedChild that
// the walk has not reached names the generic struct MixedChild and that
// element's type MixedChild2. The generic sealed interface Nillable and its
// arms Nilled and Content are named from the local names nillable, nilled and
// content, claimed together in that order when the walk first needs them: for
// a field over a nillable element, after the names the field's type first
// claims, so after MixedChild's in mixed content; and at a nillable top-level
// declaration's own position, after the names its type claims. A complex
// type's attributes struct is named from that type's Go name followed by the
// local name attributes (Price → PriceAttributes), claimed right after
// Nillable's names would be at the same point.
//
// A union's interface is named from the type when it is named (simple type
// size → Size), claimed when the walk first needs it as a datatype struct is:
// for a top-level element of a union type, ahead of that element's own type,
// so that a top-level element size of type size names its type Size2; for a
// field of a struct, after that struct's own name. An anonymous union is named
// by the path of names an anonymous complex type would take in its place, with
// the local name union last: a top-level element's (element pin → path PinUnion), a
// local element's (element code in complex type box → path BoxCodeUnion), an
// attribute's from the global attribute declaration, the named complex type or
// attribute group definition declaring it, or the path of the struct holding
// it for an anonymous complex type (attribute mode in attribute group shared →
// path SharedModeUnion, attribute kind of element tag → path TagKindUnion), and a value
// field's from its struct's path with value before union (complex type narrow
// → path NarrowValueUnion). A list's item is named from the list whose <list>
// declares it: from that list's local name when it is named (simple type codes
// → path CodesUnion, for codes and every restriction of it), and from the path the
// list takes otherwise. An anonymous union's interface but one under a variant,
// a list's item included, is claimed as a named union's is, a struct's fields
// claiming in field order, wherever its <simpleType> lies: attributes kind and Kind of
// element root, each of an anonymous union → paths RootKindUnion and RootKindUnion2;
// the item of list codes, declared first in the document, claimed at a top-level
// element of type codes that follows a top-level element codesUnion → path CodesUnion2.
// A variant is named from its interface's name plus its member's local name: an
// anonymous list member's is list, and any other anonymous member's is that of the
// nearest named type on its {base type definition} chain, the member itself first
// (xs:int in Size → SizeInt, an anonymous restriction of xs:string → SizeString). The
// variants are claimed after their interface in basic-member order, each ahead of its
// member's own Go type, which takes the variant's name as its path (an anonymous union
// item of the list variant MixedList → MixedListUnion).
//
// Every other generated type's header comment but a union interface's or
// variant's, or MixedChild's, Nillable's, Nilled's or Content's, records the
// QName and the schema Loc of the declaration it is named from: the element
// declaration, or the complex type definition for a type named from one, an
// attributes struct's being its type's, followed by a second line naming that
// type. A union interface's header records the simple type it is generated
// from, by its QName or as (anonymous), and that type's schema Loc, and a
// variant's header its member the same way, a builtin member, having no schema
// document, by its QName alone. A datatype struct's header records its
// datatype's QName alone, a builtin having no schema document, then a second
// line stating what its fields' names do not, when there is any:
// TimezoneOffset's unit and whether it may be absent, that duration's Months
// and Seconds share one sign, or that QName's Space is "" for no namespace;
// PrecisionDecimal's interface and arms record the same QName, the numerical
// arm then a second line stating its value's formula and that Coefficient is
// never negative. A raw-content struct's header records xs:anyType's QName
// alone, then, for AnyType, AnyChild and AnyNamespace, a second line stating
// what Text, Tail or Prefix holds. MixedChild's header records no declaration,
// since every mixed content shares it, and states that it holds one child
// element and the characters after it, then a second line stating what Tail
// holds. Nillable's, Nilled's and Content's headers record no declaration,
// since every nillable element shares them, and state what each holds.
//
// A Loc whose URI filepath.IsAbs accepts renders relative to the target's Dir
// made absolute against the working directory, slash-separated and climbing
// with ".." out of Dir. A document outside the tree laid out alike, such as
// one an absolute schemaLocation names, renders a climbing path that differs
// with that tree's depth below the filesystem root. Any other URI renders as
// is, a URL or a relative loader key alike, as does one with no path relative
// to Dir, such as one on another Windows volume. Symbolic links are not
// resolved.
//
// # Planned (M10 — not yet implemented)
//
// Generated readers/views expose the narrowest interface a consumer needs.
//
// # The Emitter seam (value.Emitter)
//
// A backend's value.Mapping may carry a value.Emitter, whose doc states the
// functions it writes. The fast file, xsd_fast_gen.go beside xsd_gen.go, holds
// a fast function only for a top-level element declaration that is not
// abstract, has a {value constraint} only as the paragraph on {value
// constraint}s below admits, a unique, a key or a keyref among its
// {identity-constraint definitions} only as the paragraph on uniques, keys and
// keyrefs below admits, and a {type table} only as the paragraph on {type
// table}s below admits, which then states what each type the table can select
// must be, and whose {type definition}, with no {type table} its one governing
// type, is not a complex type with {abstract} true (cvc-type clause 2) and is
// either
//
//   - a special type ("# Simple types"), or a simple type of {variety}
//     atomic whose Go type is over bool, big.Int, big.Rat, []byte, float32,
//     float64 or a sized integer, int8 to uint64, or is the datatype struct
//     of xs:duration, xs:dayTimeDuration, xs:yearMonthDuration or
//     xs:dateTimeStamp, or a date or time datatype struct, xs:dateTime's,
//     xs:time's, xs:date's, xs:gYearMonth's, xs:gYear's, xs:gMonthDay's,
//     xs:gDay's or xs:gMonth's, or xs:QName's, which xs:NOTATION shares, or
//     xs:precisionDecimal's, or whose {primitive type definition} is
//     xs:string or xs:anyURI;
//   - a simple type of {variety} list whose {item type definition} is a
//     leaf type, or a union the next bullet admits, and whose facets are
//     none but a whiteSpace collapse, a pattern each of whose values
//     regex.Translate translates and whose translations, joined, the
//     standard-library regexp compiles, a length, minLength or maxLength
//     whose {value} a Go int holds, and an enumeration each of whose
//     members the paragraph below on what a list is held to admits;
//   - a simple type of {variety} union with at least one basic member
//     (dt-basicmember), in "Simple types"' basic-member order, each a leaf
//     type and no list, no union among its {member type definitions}, at any
//     depth, having a facet in its {facets}, and whose facets are none but a
//     pattern each of whose values regex.Translate translates and whose
//     translations, joined, the standard-library regexp compiles, and an
//     enumeration of at least one member, where no basic member is over bool
//     or xs:QName's datatype struct, whose chains have no stage that holds a
//     union's enumeration, each member mapping, as the union's fast function
//     (below) reads it, to a form that, over the Go type of each basic member
//     of its {primitive type definition}, the sentence below on an
//     enumeration's members admits, under that basic member's governing
//     mapping where it names the type's own;
//   - a complex type each {test} of whose {assertions} (cvc-complex-type clause 6), none or any
//     number, an inherited one among them, is of a form that the method Conditions of package
//     github.com/kud360/goxsd8/xpath's AssertionTest states and reads, and reads no xsi:nil the
//     type has a use of, whose {attribute uses}, none or any number, are each either one of xsi:nil
//     (§3.2.7.2) whose {required} and {inheritable} are both false, or one of another declaration,
//     the other three built-in ones of the XML Schema Instance namespace (§3.2.7) among them, whose
//     type is a leaf type, a list the second bullet admits or a union the third does, and which is
//     no constrained use or one the paragraph on constrained uses below admits, with no {attribute
//     wildcard} but where the {attribute wildcard} paragraph below admits one, and whose content is
//     either empty ({variety} empty), simple ({variety} simple), its {simple type definition}
//     (§3.4.2.2 dcl.ctd.ctsc) a leaf type, a list the second bullet admits or a union the third
//     does, that, of the declaration's own type, is of neither role xs:ID nor role xs:IDREF
//     (below), or element-only or mixed, with an {open content} only as the {open content}
//     paragraph below admits one, its content particle's term, a model group here and below being
//     written inline or named by a <group ref>, whose own {min occurs} and {max occurs} are then
//     the particle's (§3.7.2 declare-namedModelGroup), either a sequence or an all, each of any
//     number of particles, none included, README's order.xsd holding one, or a choice holding one
//     or more particles, the particle, whatever its occurrence, spliced, held by its occurrence or
//     flattened ("# Particles"), but only of a type xsd.Schema.ContentMatcher answers true for,
//     since codec.Decode decodes no document of any other, and, where it is flattened, only with no
//     particle of its model group having a model group as its term and no two branch structs of its
//     interface having a field of one name, two that codec.Decode may decline as of one shape, a
//     sequence's or an all's particles counted after "# Particles" splices each particle of it
//     whose term is a sequence, or, in an all, an all, holding any number of particles, at any
//     depth, its own particles then in its place, and, for any type, nested or not, whose content
//     particle is spliced, each particle of it whose term is a choice or, held by its occurrence, a
//     sequence, whatever that occurrence, not flattened and holding one or more particles but for a
//     choice of {min occurs} 0, counted as its own particles, a choice's each a choice's particle
//     and a sequence's read as the content sequence's are, and, in any choice so read but a
//     flattened one, each particle whose term is a model group holding one or more particles, its
//     {min occurs} 0 read as 1 as its branch struct holds it, that is then spliced or is a choice
//     occurring exactly once and not flattened, counted as that group's particles, each a choice's
//     particle, one of them whose term is a model group held by its occurrence, of {max occurs} 1,
//     counted so too, at any depth, but no model group held by its occurrence anywhere inside
//     another so held, the content particle among them, since codec.Decode decodes no document of a
//     type holding one: each particle with any {min occurs} and any {max occurs} but 0; each term
//     an inline element declaration, or the top-level one an <element ref> names (§3.3.2.4
//     ref.elt.global), or, where that is a head whose ref's field "Substitution groups" makes a
//     sealed interface, each declaration that interface has a branch for in its place, a member
//     below, not nillable ("# Element declarations") but of xs:anyType itself, as codec.Decode
//     declines one that is, each meeting the conditions above on a declaration, its one governing
//     type, or each of those the paragraph on {type table}s below reads, a leaf type, or a list the
//     second bullet admits, which for an <element ref>, and for each declaration in a head's place,
//     is of neither role xs:ID nor role xs:IDREF (below), a union the third bullet admits,
//     xs:anyType itself (§3.4.7 any-type-itself), its element held raw (below), or a nested type
//     (below), no two branch structs of a choice holding such a model group particle having as many
//     fields, of one name at each position, two that codec.Decode may decline as of one shape, but
//     where two fields at one position hold choices' interfaces of unequal numbers of branch
//     structs, or one of which holds a branch struct that so matches none of the other's, or a
//     sequence's or an all's wildcard (below), or, of a choice that is the type's whole content, a
//     wildcard alternative (below), or, for a type with no attribute use but one of xsi:nil, the
//     one wildcard of a wildcard wrapper (below); or
//   - xs:anyType itself (§3.4.7 any-type-itself), the document element held
//     raw (below),
//
// a leaf type being a simple type the first bullet admits, and only when the governing mapping of each such type
// but a special type or a list, of a list's {item type definition} but a union, whose basic members are such
// types, and, for a nillable declaration but of xs:anyType itself, of xs:boolean, which its xsi:nil is read as,
// and, for one with a {type table}, of each type a {test} of it maps an attribute's value by, carries an Emitter
// that emits a function literal for that type's Go type, string for a type whose {primitive type definition} is
// xs:string or xs:anyURI and, for a datatype struct, the unnamed struct of its fields, which any struct
// xsd_gen.go declares for it converts from, but for xs:dateTimeStamp's the unnamed struct of xs:dateTime's
// fields, which its chain narrows to xs:dateTimeStamp's (below), and for xs:precisionDecimal's the unnamed struct
// the next paragraph gives, importing nothing beyond the standard library and xsderr: by Emit, and, over
// xs:QName's datatype struct, by EmitScoped, the Emitter being a value.ScopedEmitter, its function passed the
// namespace bindings in scope at the element holding the lexical (Datatypes §3.3.18), a document element's or a
// child's own for its character content, the element carrying an attribute for its value, and, for each of a
// list's items or a union's basic members, the bindings its list or its union is read under.
//
// xs:precisionDecimal's unnamed struct, the one target codegen asks its Mapping's Emitter for, is
//
//	struct {
//		Signed *struct {
//			Negative bool
//			Finite   *struct {
//				Coefficient big.Int
//				Scale       big.Int
//			}
//		}
//	}
//
// whose Signed is nil for notANumber, which has no ·sign·, and whose Signed.Finite is nil for an
// infinity, which has no ·scale·, negativeInfinity where Negative holds and positiveInfinity
// otherwise; any other value of it is the numerical one PrecisionDecimalValueNumerical holds under the
// same three field names. No type xsd_gen.go declares converts from it, so each chain over it returns
// the package's PrecisionDecimal, holding the arm of the value's case ("Simple types"), by one function
// the fast file holds once. Where xsd_gen.go declares no PrecisionDecimal, as one whose
// xs:precisionDecimal declarations are all top-level attributes', or all imported from an earlier
// target, declares none, a chain returns the unnamed struct unconverted, each of its stages having
// tested the value as anywhere else: only an {attribute wildcard}'s match, which discards its value
// (below), has one there.
//
// A {value constraint} of the declaration, or of the declaration a particle or a member below
// names, is decided so (cvc-elt clause 5). An element of it that is empty and not nilled takes the
// {lexical form} of its constraint, default or fixed, as its character content (clause 5.1), which
// every condition below on that content, cvc-id's and cvc-identity-constraint's among them, then
// reads as one the document holds. "Empty" there means neither element nor character children,
// never empty after whiteSpace: a comment, a processing instruction and an empty CDATA section are
// none, white space alone is, and an element holding it is mapped as it stands (clause 5.2.1). An
// absent element supplies nothing, and neither does the default of an element of xs:anyType itself,
// held raw as codec.Decode holds it (package codec's doc, "# xs:anyType"), or of a type of mixed
// content, whose Text package codec's doc, "# What decodes", states. Of a fixed one, a last stage
// of the mapping holds any content to the {value} (clause 5.2.2.2.2) as the paragraph below on
// constrained uses states a use's holds an attribute's. The constraint is the declaration's and not
// its type's, so a type of simple content has a function for each constraint its elements have. No
// declaration, and none of a particle or a member, is admitted with a {value constraint}, default
// or fixed, that the paragraph on constrained uses admits of no use of the type it is read under,
// or with a fixed one over, since clause 5.2.2.1 then admits no element child and clause 5.2.2.2.1
// compares the ·initial value·, xs:anyType itself or a type of mixed content.
//
// Four forms of a {test} keep a complex type whose {assertions} hold one without a fast function,
// each because, of the instances of the W3C XSD test suite that {test}s counting nodes or reading
// an element below the one assessed, or ones CompileAssertionTest declines, and nothing else leave
// without one, only those of a single schema need what it reads of the document, and not because no
// DecodeN could decide it: a predicate on the preceding axis, which reads which elements precede a
// child anywhere in the element's subtree and what each of those holds; an `instance of` expression,
// which tests the type of a child's typed value and not the value; a sum over a path below the
// element's children, which does decimal arithmetic over attribute values two levels below the
// element, and with it an `if` over a wildcard step that filters a child by that child's own
// children; and a cast to xs:double of a substring of an attribute of each child and of its next
// sibling.
//
// A nested type is a complex type the fourth bullet admits with empty or simple content, or with
// element-only or mixed content whose term is a sequence, an all or a choice each of whose
// particles, counted as that bullet counts them, is a wildcard alternative of that choice, that
// sequence's wildcard or that all's (each below) or has a governing type, or each of its members
// has one, that is a leaf type, a list the second bullet admits, a union the third does, xs:anyType
// itself or a nested type in its turn, at any depth, that type itself among them, one with a {type
// table} having each of its governing types be one of these, and which is the type of the top-level
// declaration an <element ref> names, or of a member of the group of the head it names, or an
// inline declaration's, named or anonymous (cvc-elt clause 5.2.1, cvc-type clause 3.2). Nested
// types may reach one another and themselves: they are the largest set of the complex types so
// reached each of which is so admitted when that set's are. A DecodeN decodes each child of a
// nested type by a function of that type's own, which the entries admitting the type alike share
// where it reaches no type that reaches itself, and which calls itself, through its children's,
// where it does reach itself.
//
// An element of xs:anyType itself, the document element, a particle of the declaration's own type
// or of a nested type, inline or by <element ref>, or a member of one, is held raw as "#
// xs:anyType" states, as codec.Decode holds it, by one function the fast file holds once: its own
// declaration governs it, and each element in its content is laxly assessed against xs:anyType
// (cvc-assess-elt clause 3.3, key-lva) where no top-level element declaration has its expanded
// name, and, where one does, which governs it (key-governing-ed clause 3) and against which it is
// strictly assessed (cvc-assess-elt clause 1), is held so too where that declaration meets the
// conditions above on a declaration, has no {type table}, no {value constraint} and no
// {identity-constraint definitions} and has xs:anyType itself as its one governing type, is held
// raw, its content decided, where that declaration is a match of a lax wildcard that is
// xs:anyType's own content (§3.4.7 any-type-itself), on the conditions the wildcard wrapper
// paragraph below sets a match and a child naming one, and is undecided otherwise, at any depth.
// An attribute of the element, or of one in it so held that names no match, which a top-level
// attribute declaration names is held raw as one of a lax {attribute wildcard} is, where its
// value is decided valid against that declaration, on the conditions the paragraph below on one
// sets, and is undecided otherwise; and an element that names no match is undecided where it
// carries xsi:type, xsi:nil (key-governing-type-elem clause 8, cvc-elt clause 3) or,
// conservatively, any other attribute in the XML Schema Instance namespace but xsi:schemaLocation
// and xsi:noNamespaceSchemaLocation. The xs:ID and xs:IDREF values of each join the document's in
// deciding cvc-id (below).
//
// A wildcard wrapper is a complex type of element-only content, not mixed, with no {open content},
// no attribute use but one of xsi:nil and no {attribute wildcard}, its content particle occurring
// exactly once and its term a sequence holding one particle alone, occurring exactly once, whose
// term is a wildcard, whatever its {process contents} (§3.10.1) and {namespace constraint}: one
// beside another particle makes no wildcard wrapper. Of a strict or a lax wildcard, its matches are
// the top-level element declarations whose expanded name the wildcard admits, as
// xsd.Schema.ContentMatcher attributes the name, cvc-wildcard in full (§3.10.4.1), which meet the
// conditions above on a declaration and have no {type table}, no {value constraint} and no
// {identity-constraint definitions} and whose one governing type is either a leaf type, or a list
// the second bullet admits, that is of neither role xs:IDREF nor role xs:ENTITY (below), none of
// it, its {item type definition} and that definition's basic members being over xs:QName's datatype
// struct, or a complex type other than xs:anyType itself, of the content and the uses the
// nested-type paragraph above admits, no element of it at any depth being of a declaration with a
// {type table}, whose {test}s would read attributes handed down to it, and, of either kind, is
// validly substitutable, as xsd.Schema.ValidlySubstitutable answers with no blocking keyword, for
// the locally declared type xsd.Schema.LocallyDeclaredElementType gives the expanded name within
// the type, where it gives one (cvc-complex-type clause 5). Where a wildcard in the content of such
// a complex type needs a match, another such declaration, or the one whose type it is, may be it:
// the declarations of complex types that are matches of the wildcards admitting them are the
// largest set of them each of whose types is so admitted when that set's are, whichever comes first
// in the schema. A match is the governing declaration of a child naming it (key-governing-ed clause
// 3, cvc-resolve-instance), against which the child is strictly assessed (cvc-assess-elt clause 1),
// and an xs:ID value of one of a simple type, or each xs:ID item of a list, binds the element
// holding the child (below), which of a wildcard wrapper is the document element, the validation
// root (§3.17.5.2 sic-id, key-eas clause 3), so none in a wrapper breaks a cvc-id clause and the
// decline of xs:ID at a document element below does not apply to a match, while the xs:ID and
// xs:IDREF values in a child of a complex type join the document's as those of a nested type's
// element do (below). A DecodeN maps the character content of the child of a match of a simple type
// as the fast function of its governing type maps a document element's, in a function the fast file
// holds once however many DecodeN entries call it, that declaration's own among them, and decides
// one of a complex type, its attributes and its content at any depth, by the function that decodes
// a nested type's element of that type, no {nillable} admitting an xsi:nil on it, which a function
// of the match's own calls, held once so too; it holds each raw, as codec.Decode does, and never as
// a value of the match's type. Of a strict wildcard, and of a lax one on a type whose {base type
// definition} is not xs:anyType, where a base's element declaration can give a child no top-level
// declaration names a locally declared type (key-governing-type-elem clauses 6 and 7, #2081), at
// least one declaration must be a match or one whose child the wildcard holds raw: one whose
// expanded name the wildcard admits, which is of xs:anyType itself and meets the conditions the
// paragraph above sets one of an element it holds raw, and whose type is validly substitutable for
// the locally declared type as a match's is (cvc-complex-type clause 5). A child naming a
// declaration of the second kind is held raw where it meets the conditions on attributes the next
// sentence states, and is undecided otherwise, and one naming a declaration of neither kind, or
// naming none, is undecided, whether codec.Decode decodes it or charges it. Of a lax wildcard on a
// type whose {base type definition} is xs:anyType, a child naming no top-level declaration is laxly
// assessed against xs:anyType (cvc-assess-elt clause 3.3, key-lva) and held raw where the wildcard
// admits its expanded name and, xsi:schemaLocation and xsi:noNamespaceSchemaLocation aside, it
// carries no attribute a top-level attribute declaration names, xsi:nil among them
// (cvc-assess-attr), no xsi:type (key-governing-type-elem clause 8) and, conservatively, no other
// attribute in the XML Schema Instance namespace, and undecided otherwise. Of such a wildcard, a
// child naming a top-level declaration that is no match is held raw on those conditions where that
// declaration is of xs:anyType itself and meets the conditions the paragraph above sets one, and is
// undecided otherwise. Of a skip wildcard, which has no match, a child the wildcard admits is not
// assessed (cvc-assess-elt clause 2, key-governing-ed clause 4.1), its attributes and xsi:type
// included (key-governing-type-elem clause 5), and is held raw, and any other is undecided. The
// answer to whether a wildcard admits a name is fixed at generation time:
// xsd.Schema.ContentMatcher's for a name a top-level element declaration has, and, for any other,
// whether the name is no {disallowed names} member and its namespace name is one the {namespace
// constraint} allows. A package holds no DecodeN that fills a value of a raw-content struct into a
// type it imports from an earlier target, the declaration's own, a choice's, a flattened particle's
// or a substitution group's branch struct, a nested type or the type of the top-level declaration
// an <element ref> names or of a member, as the DecodeN of xs:anyType itself, of a wildcard
// wrapper, of a type the {attribute wildcard} paragraph below admits one on, or of a type holding a
// wildcard alternative, a sequence's or an all's wildcard, an {open content} or an element of
// xs:anyType itself does: the earlier target's package declares those structs, and holds the
// DecodeN of each such declaration it declares. Nor does it hold one that fills such an imported
// type with a Nillable, which that package's own alone is, as the DecodeN of an imported nillable
// declaration, or of a type with a nillable particle, neither of xs:anyType itself, does, or with a
// MixedChild ("# Complex types"), which each package declares for itself, as the DecodeN of an
// imported type of mixed content, or of a type with a child of one, does; a simple type's match,
// held raw, fills none. Nor does it hold a DecodeN, or the unexported function a simple type's
// calls, that fills such an imported type with a PrecisionDecimal, whose sealed interface the arms
// of its own implement no more than they do another package's: one whose declaration's type, or the
// type of a match, of a simple type, of whose wildcard wrapper, wildcard alternative, sequence's or
// all's wildcard or {open content}, names, through any number of the package's declarations, an
// imported type that so names PrecisionDecimal. No match of a complex type withholds a DecodeN, nor
// does one of a simple type that an element of xs:anyType itself, or a child held raw as one is,
// may hold: where the function decoding the match's content would fill an imported type with any of
// these, or call a function so withheld, a child naming it is undecided.
//
// A wildcard alternative is a particle whose term is a wildcard, whatever its {process contents},
// {namespace constraint} and {max occurs} but 0, of a choice that is the whole content of the
// declaration's own type or of a nested type, at any depth: one a sequence holds, itself or in a
// choice of its own, or a model group that is a choice's particle does, is a sequence's wildcard
// (below). It takes a child whose expanded name xsd.Matcher.NextParticle, asked first of a new
// xsd.Schema.ContentMatcher, attributes to that particle (cvc-accept clause 1, cvc-wildcard), so none
// naming an element declaration a first child may be attributed to, a member of a head's substitution
// group among them, {abstract} true or not, whichever particle comes first (cos-nonambig, §3.8.4.2
// key-vpath), none another wildcard that a first child may be attributed to takes, and none an
// element particle takes behind an earlier child of its own occurrence of the choice; one naming such
// a declaration behind an earlier child of the wildcard's, which no element particle then takes, is
// undecided, and so, conservatively, is any the wildcard takes naming an {abstract} declaration of
// the substitution group of a head that a particle refers to. It decides the child as a wildcard
// wrapper on the same type, of a wildcard of the same {process contents}, does, its matches and the
// declarations whose child it holds raw those stated above and at least one of either needed where
// such a wrapper needs one, but for two differences. A child that names no match and is held raw may
// hold elements, at any depth: of a strict or a lax wildcard, it is held, or left undecided, as the
// xs:anyType paragraph above holds an element of xs:anyType itself, and of a skip wildcard, each
// element in it is unassessed as it is (cvc-assess-elt clause 2) and held whatever its expanded name
// and attributes. And of a lax wildcard, a child that is no match and whose expanded name has a
// locally declared type (xsd.Schema.LocallyDeclaredElementType) is held raw only where that type and
// the governing type of a top-level declaration of the name are each xs:anyType itself, and is
// undecided otherwise (cvc-complex-type clause 5, key-governing-type-elem clause 7). The
// alternative's field holds the child raw, as codec.Decode holds a wildcard's child, which "#
// xs:anyType" states.
//
// A sequence's wildcard is a particle whose term is a wildcard, whatever its {process contents},
// {namespace constraint} and {max occurs} but 0, of a sequence not flattened that is the content of
// the declaration's own type or of a nested type, at any depth, its particles counted as the
// complex-type bullet above counts them, or of a choice that bullet counts as one particle of such a
// sequence, or of a model group that bullet counts, at any depth, as one particle of such a choice or
// of a choice that is itself such a content. An all's is none (the next paragraph), nor a flattened
// sequence's, nor one inside a nested model group held by its occurrence ("# Particles"), at any
// depth, nor one of a type with an {open content}, nor one that is, itself and through no sequence
// spliced, the one particle of the sequence that is the whole content of the declaration's own type,
// where that content is mixed, or where each of the two occurs exactly once, the shape of a wildcard
// wrapper's. A child that an element particle the sequence or model group may take next names, or one
// that may open the next occurrence of a sequence or a choice not spliced does, is that particle's
// and never the wildcard's, whichever comes first in {particles} (§3.8.4.2 key-vpath, cos-nonambig),
// so a child that particle then refuses, for an attribute as for its content, is undecided; and an
// element particle behind the wildcard, or one that opens the next occurrence, may be next once the
// wildcard has taken one child, so a document in which it takes a child the wildcard's {min occurs}
// still needs is undecided too, as is one in which a particle that opens the next occurrence of a
// choice takes a child while the occurrence in hand still needs one of any particle. The wildcard
// takes any other child whose expanded name xsd.Matcher.NextParticle attributes to its particle
// (cvc-accept clause 1, cvc-wildcard), asked of a new xsd.Schema.ContentMatcher behind children that
// fill each particle ahead of it in its sequence or model group and in those around that, no particle
// of a choice being ahead of another: {max occurs} children of one name where that is at most 16, and
// otherwise {min occurs}, and, of a model group, those that fill a sequence's particles or one of a
// choice's, {min occurs} times, or once where that is 0. Where a particle ahead has no such children
// to give, a wildcard of {min occurs} 1 or more or a particle of a {min occurs} above 16 among those,
// it is asked of no name. Any other child with the name of a top-level element declaration, or of a
// declaration the type contains, that is not so attributed is undecided, whatever codec.Decode makes
// of it where it stands; so is one with the name of an {abstract} declaration the type contains, a
// member of a head's substitution group's, which an element particle may take (cvc-elt clause 2). It
// decides the child it takes as a wildcard alternative on the same type, of a wildcard of the same
// {process contents}, does. The particle's field, or its branch struct's in a choice, holds the child
// raw, as an alternative's does.
//
// An all's wildcard is a particle whose term is a wildcard, whatever its {process contents},
// {namespace constraint} and {max occurs} but 0, of an all, spliced or not, that is the content of
// the declaration's own type or of a nested type, at any depth, its particles counted as the
// complex-type bullet above counts them. Its children stand anywhere among the other particles'
// (§3.8.4.1.3). A child whose expanded name an element particle admits is that particle's and never
// the wildcard's while the particle holds fewer children than its {max occurs}, whichever comes
// first in {particles} (§3.8.4.2 key-vpath), so a child that particle then refuses, for an
// attribute as for its content, is undecided; behind {max occurs} of them, it is the wildcard's.
// The wildcard takes a child no element particle so takes whose expanded name
// xsd.Matcher.NextParticle, given up to 17 consecutive children of that name by a new
// xsd.Schema.ContentMatcher, attributes to its particle for the first of them that any wildcard
// takes (cvc-accept clause 1, cvc-wildcard), so none of the name of an element particle of a {max
// occurs} above 16. A child whose name it so refuses is undecided as beside a sequence's wildcard,
// one naming an {abstract} declaration included, but where an {open content} takes the child
// (below); and the wildcard decides and holds the child it takes as a sequence's does.
//
// An {open content} (§3.4.1) is admitted on a type, the declaration's own or a nested one at any
// depth, whose content particle's term is a sequence, holding any number of particles, none a
// wildcard, itself or in a model group of its own, or an all, holding any number, an all's wildcard
// among them or not, only where that particle is spliced ("# Particles"), and, of a strict
// {wildcard}, only where it has a match or a declaration whose child it holds raw, a child naming
// neither being undecided. The {wildcard} decides a child as a wildcard alternative's of the same
// {process contents} does, its matches chosen as those are, but for a lax one: it holds a child it
// has no match for raw, on that paragraph's conditions, whatever the type's {base type definition},
// and leaves undecided one that has a locally declared type, xsd.Schema.LocallyDeclaredElementType
// answering true for its expanded name within the type, and names no match, since that type, which
// a match's is validly substitutable for, governs it (key-governing-ed clause 4.3). A child goes to
// the {open content} where no particle takes it at its place (cvc-complex-content clauses 2.3 and
// 3.3) and, of {mode} suffix, wherever a child before it did (clause 2.1), and joins no particle's
// count, so that each particle's {min occurs} is tested of the others alone (clauses 2.2 and 3.2).
// Undecided are a child a particle takes there whose start tag carries an attribute its type does
// not admit; one the {wildcard} does not admit (clauses 2.4 and 3.4); one naming an {abstract}
// declaration of a particle's substitution group, whether or not that particle takes it, but where
// another particle takes it there; one whose expanded name an all's wildcard leaves undecided while
// it holds fewer children than its {max occurs}, where its {namespace constraint} allows the
// child's namespace name, conservatively whether or not the name is a {disallowed names} member of
// it; and, conservatively, one no particle takes there, with the name of a top-level element
// declaration or of a declaration the type contains, where xsd.Matcher.Next, given 16 children of
// that name, alone or behind one child of each name each element particle admits, in order,
// attributes none to the {open content}, as where an all's wildcard of a {max occurs} of 16 or more
// takes each, and any document holding, of a sequence, a child that names a particle, and that none
// before it takes, while a particle before it, or the alternative or the occurrence a nested model
// group before it last holds, has one or more children but fewer than its {min occurs}, where that
// is above 1, or, being a model group, none of a particle it requires, or that nested model group
// fewer occurrences than its {min occurs}, and every particle between the two is emptiable, or a
// child that may open the next occurrence of a nested model group while its last one holds as few.
//
// A constrained use is an attribute use with an effective value constraint ("# Attributes"),
// default or fixed, of a declaration other than the four built-in ones of the XML Schema Instance
// namespace (§3.2.7). A use of one of those four, default or fixed, is as one of no constraint: an
// absent attribute is supplied no value (§3.4.4.2 key-dflt-att clause 4), as "# Attributes" states,
// and a present one is held to no fixed {value} (cvc-complex-type clause 2). A constrained use's
// constraint is admitted unless the use's type, or its {item type definition}, is over xs:QName's
// datatype struct, which xs:NOTATION shares, or that {item type definition} is a union with a basic
// member over it, a {lexical form} resolving under the schema document's bindings (Datatypes
// §3.3.18) and a DecodeN's function under an element's; or the use's type is a union with such a
// basic member, but not where the ValidDefault of value.NewValueSpace decides the {lexical form}
// valid against a basic member ahead of the first such one, in basic-member order, and invalid
// against each basic member ahead of that one, so that none over that struct reads it; or it is
// fixed and its {value} is not one the next sentence admits; or the use's own {lexical form} is not
// its declaration's, both being fixed. The {value} of a fixed one is admitted, of a special type,
// whatever it is; of any other atomic type, where it is decided valid against that type and folds
// to a form the stage that holds a value to it (below) admits; of a list, where it is decided valid
// against that type and the paragraph on what a list is held to (below) admits it; and, of a union,
// where the first basic member, in basic-member order, that it is not decided invalid against is
// one it is decided valid against, and it folds to a form that such a stage of every basic member
// of that member's {primitive type definition} admits. Where the attribute is absent, its element
// nilled or not, and its use's field then holds the constraint's value, a DecodeN maps the {lexical
// form} by the function it maps a present one's normalized value by, and that value meets each test
// a present one's does, of an xs:ENTITY (cvc-simple-type clause 3), of cvc-id and, as a node a
// {fields} member selects, of a unique, a key and a keyref (§3.17.5.2 sic-id,
// cvc-identity-constraint clause 3's Note), each below. A default constraint adds no check on a
// present attribute. Of a fixed one, a last stage of the mapping, after the Emitter's function and
// every stage of the type's own, whatever the type, rejects a value not equal or identical to its
// {value}, the use's own (cvc-au) or its declaration's (cvc-attribute clause 4), folded to its
// canonical form at generation time, and compares the two as an enumeration of the type compares a
// value with a member (below), a list's among them, or, over bool, by Go's ==, and of a union as
// the paragraph below on its fast function states, so 01 is decided of a fixed 1 over xs:integer,
// and -0, which the field then holds, of a fixed 0 over xs:double. Over a special type, whose
// lexical mapping is no function (Datatypes §3.2.1.2, §3.2.2.2), so that no one form of the {value}
// stands for it, that stage admits the constraint's {lexical form} byte for byte and leaves any
// other value undecided, 01 of a fixed 1 among them, which codec.Decode decodes.
//
// An {attribute wildcard} is admitted on a document element's complex type, or a nested type, of
// empty or simple content, or of element-only or mixed content whose term is a sequence, an all or
// a choice, and on no wildcard wrapper, whatever its {process contents} and {namespace constraint}
// (§3.10.1). A DecodeN decides an attribute no use claims (cvc-complex-type clause 2.1) as
// xsd.Schema.AllowsAttributeWildcardName answers for the wildcard and its expanded name (clause
// 2.2, cvc-wildcard, §3.10.4.1), or leaves the document undecided: an attribute the wildcard admits
// is held raw, its expanded name and value as the Reader reports them, in the type's wildcard
// field, in document order, the field nil where none is; one it does not admit is undecided. The
// answer is fixed at generation time: an attribute a {disallowed names} member names, or a
// top-level attribute declaration the wildcard does not admit, is undecided. Of a lax or strict
// wildcard, an attribute a top-level attribute declaration names is assessed against that
// declaration, its governing one (key-governing-ad clause 3, cvc-resolve-instance,
// cvc-assess-attr). Where that declaration's {type definition} is a leaf type, or a list the second
// bullet admits, but one over xs:QName's datatype struct, a list of one, or a list of a union that
// xsd_gen.go declares no interface for, as where the types of top-level attribute declarations
// alone hold it, or that has a basic member over xs:QName's or xs:precisionDecimal's datatype
// struct, whose facets and Emit function, or its {item type definition}'s or that union's basic
// members', meet every condition the paragraph on facets below sets on a simple type, a DecodeN
// maps the attribute's normalized value as it maps a use's of that type, holds the attribute raw
// where that mapping accepts the value, never what it maps it to, and is undecided where it rejects
// it (cvc-attribute clause 3). A default {value constraint} adds no check on a present attribute.
// Of a fixed one, the last stage the paragraph above on constrained uses states holds the value to
// it (clause 4), so " 05" is held of a fixed 5 over xs:int. Each xs:ENTITY value that mapping gives
// must name an unparsed entity, as a use's must (below), and each xs:ID and xs:IDREF value it gives
// joins those of the document's leaves in deciding cvc-id (below), by what the mapping gives and
// not the raw value held. An attribute any other declaration names is undecided, though the
// wildcard's type keeps its DecodeN, whichever of these the declaration has: a union, or a list the
// second bullet does not admit; a type over xs:QName's datatype struct, or a list of one; a list of
// a union the sentence above excepts; a facet or an Emit function that paragraph declines a simple
// type for; or a fixed {value constraint} the paragraph above on constrained uses admits of no use
// of that type. Any other attribute is decided by its namespace name alone, so a match of a lax or
// strict wildcard no top-level declaration names is held raw, as codec.Decode decodes it,
// uncharged.
//
// A unique or a key (§3.11.1) of the declaration given a fast function, or of one a particle or a
// member names, is admitted, over its element, the document element or the child that declaration
// governs, where its type is not xs:anyType itself; where, whether or not a path reaches it, the
// declaration has no {type table} and neither its content nor that of a nested type, at either
// level, has an {open content} of a strict or a lax wildcard or holds such a wildcard, an element
// of xs:anyType itself or one of a declaration with a {type table}, as a particle of its own, a
// choice's alternative, a particle of a model group nested in it, flattened ("# Particles") or not,
// or a member of the substitution group an <element ref> names; where package icpath compiles its
// {selector} and each of its {fields}; and where, evaluated over the expanded names its element,
// that element's attribute uses and the elements below it, with theirs, may have, a member of a
// substitution group having its own name and never its head's (cvc-accept clause 2.3.2), and a skip
// wildcard's child and the elements below it, which are ·skipped· (key-skipped), left out
// (cvc-identity-constraint clauses 1 and 3), no field can select, at an element the selector
// selects, a node whose type is neither a simple type nor of simple content, a node of simple
// content being of its {simple type definition} here and below and its value the value field's, an
// attribute in the XML Schema Instance namespace but xsi:type, which no element a DecodeN decides
// carries (below), that the element may carry, or any attribute of an element whose type has an
// {attribute wildcard}; of a key, no field can select, at an element the selector selects, an
// element of a nillable declaration, nilled or not, which leaves no document holding one valid
// (clause 4.2.3), and every field can select a node at each element the selector selects that every
// value of its element holds: its element itself, or one below no element of a nillable declaration
// that is, as each element holding it but its element is, of no optional and no repeated particle,
// in no sequence or all that is not spliced, no choice's alternative and no flattened content, and
// no member of a group whose field "Substitution groups" makes a sealed interface; and, where the
// selector can select an element at two places, a place being the particles, and the members of a
// group, that lead from its element down to it, so that two particles of one type put each particle
// of that type at two, or at one led to through a repeated particle, its own among them, a repeated
// model group or a flattened content, the nodes each {fields} member selects are of one leaf type
// that is neither over xs:hexBinary or xs:base64Binary nor over xs:precisionDecimal: two values
// of either need a test of their own, by octets and by ·numericalValue· with NaN identical to
// itself, and no case of the W3C suite is known to compare two such members. Two alternatives of
// one choice are two places, though no document holds both, so a key over an xs:string alternative
// and an xs:int one is not admitted. A keyref is admitted where its {referenced key} is a unique or
// a key among the same declaration's {identity-constraint definitions} and among those of no
// declaration whose element may stand below its element, as a <unique> or a <key> that refers to it
// puts it (§3.11.2), since that element's node table would hand its entries up (§3.11.5 sic-key),
// its {selector} and {fields} meet the conditions above a unique's do but the last, and, where the
// keyref's selector can select an element at which each of its {fields} members can select a node,
// the nodes its i-th {fields} member and its {referenced key}'s select are all of one such leaf
// type. Where a DecodeN compares key-sequences of a unique, a key or a keyref (clauses 4.1, 4.2.2
// and 4.3, below), no {fields} member of that one selects a node whose leaf type is a special type,
// whose lexical mapping is no function (Datatypes §3.2.1.2, §3.2.2.2). A DecodeN decides
// cvc-identity-constraint (cvc-elt clause 6), of the declaration given a fast function once the
// document is read, and of one a particle or a member names once for each child it governs, that
// child's own (clause 1), once the child is read, at any depth, below a child held raw as a
// wildcard's match included: at an element the selector selects, of a unique, a key or a keyref,
// whichever alternative or member of a group holds it, a field selecting a second node leaves the
// document undecided (clause 3), whether or not another field selects one there, a nilled element
// counting as a node and its attributes as any other's, while nothing is below it; past that test,
// an element with a field selecting no node, as where an alternative or a member the field does not
// select, or a skip wildcard's child, stands in the place of one it does, or a nilled one, which
// has no value (clause 3's Note), is no member of the qualified node set, which a unique and a
// keyref skip and which leaves a key's document undecided (clause 4.2.1), two members whose
// key-sequences are equal member for member, two values of big.Int or of big.Rat being equal where
// Cmp gives 0, two of a float type where Go's == holds or both are NaN, two of a date or time
// datatype struct, xs:dateTimeStamp's included, where both or neither have a timezoneOffset and
// they are one point of the timeline (Datatypes §E.3.4), two of a duration datatype struct where
// Cmp gives 0 of each field, and two of any other Go type where Go's == holds, leave the document
// undecided (clause 4.1, and 4.2.2 of a key), and, once the {referenced key}'s members are read, a
// keyref's member whose key-sequence equals none of theirs by that test leaves the document
// undecided (clause 4.3), which decides as codec's runtime path does where the backend's values of
// one leaf type are equal or identical exactly when their Go values are equal by that test, as
// strict's are, the {referenced key}'s node table holding only the members of its own qualified
// node set, since no element below hands it an entry. It tests any of the three wherever its
// selector can select an element at which a {fields} member can select two nodes, two alternatives'
// counted as above, or one led to so below that element, a key wherever its selector can select one
// at which a {fields} member selects no node, or selects a node within an optional particle, a
// sequence or an all that is not spliced, a choice's alternative, a flattened content or a member
// of a group whose field "Substitution groups" makes a sealed interface, below that element, below
// an element of a nillable declaration, itself among them, or an attribute whose use's {required}
// is false and which is no constrained use's, a unique or a key wherever its selector can select an
// element at two places, or at one led to so, at one of which each {fields} member can select a
// node, or a keyref referring to it can select an element at which each of its own can, and that
// keyref wherever it can. Nor is a unique, a key or a keyref admitted where a nested type stands
// below the second level under its element, whose own type, a child's nested one too, is at none:
// that of the nested types of the elements a nested type of the declaration's own content admits,
// whether by a particle, an alternative or a member of a group and whether or not a path reaches
// it, so none is over an element whose own type reaches itself, though one may be over a child in a
// type that does.
//
// An element declaration with a {type table} (§3.3.4.1 key-selected-type), the one given a fast
// function or one a particle or a member names, is admitted where each {test} of the table's
// {alternatives} is, parenthesized or not, one of these forms, @a and @b being attribute steps of
// an exact name: `@a`; `@a = 'lit'` or `@a != 'lit'`, the StringLiteral on the right; a general
// comparison of @a with a NumericLiteral, on either side; a cast of @a to xs:boolean, alone; a
// cast of @a to xs:int, alone, in a general comparison with an IntegerLiteral, on either side, or
// in one with such a cast of @b; or an `and`, an `or` or an fn:not of these, nested to any depth,
// a cast being `cast as`, with `?` or not, or a constructor function call; where xs:double, for a
// comparison with a NumericLiteral, and a cast's target are each a leaf type, and xs:double's own
// governing mapping parses that NumericLiteral and renders it back by its own Canonical with no
// error; where some {alternatives} member or the {default type definition} holds a type that is
// neither xs:error nor a complex type with {abstract} true; where each of its governing types ("An
// element declaration's governing types"), one an xsi:type alone can name among them, meets the
// conditions a particle of it in the declaration's place must, those on an inline declaration's
// where there are two or more, a document element's being those on a particle of its own type,
// and, of a document element, neither it nor its {simple type definition} is of role xs:ID
// or xs:IDREF (below), nor it a union of role xs:ENTITY, where a table slot holds it; where no two
// branch structs of the interface over them have a field of one name, two that codec.Decode may
// decline as of one shape; and where it is not nillable, but for one of a single governing type
// and no slot of xs:error, since codec.Decode decodes no document of any other. A {test} of any
// other form, a cast to any other datatype, a StringLiteral on a comparison's left, a wildcard
// step and two attributes compared among them, leaves its declaration with no fast function
// whatever its other {test}s are. A DecodeN decides an element of the declaration by the type its
// table selects: the first {alternatives} member whose {test} is true, else the {default type
// definition} (key-cta-select). It evaluates each {test} on the element's start tag, before any
// attribute is mapped, over the [normalized value] of each of its [attributes], an xsi attribute
// and one the selected type has no use for among them, and of each of its [inherited attributes]
// (§3.3.5.6) none of those has the name of (key-cta-ta-select clause 1.1), so that no whiteSpace
// is collapsed but by the lexical mapping of xs:double, by which @a is compared with a
// NumericLiteral, or of a cast's target, and no default of the element's own is supplied. An
// absent attribute makes a comparison false, and a cast of it too, but that a `cast as` without
// `?` raises an error, as a value outside the lexical space of the type it is mapped by does. A
// {test} that raises one is false, whole, and never the inversion of one under fn:not
// (key-cta-ta-select clause 2), an operand that decides an `and` or an `or` alone deciding it
// whatever another raises, as codec's runtime path decides it. A conversion fault, the error of no
// Rule that the function @a is mapped by returns on a lexical its mapping parses (value.Emitter),
// is no error a {test} raises, and an absent @a meets none: it leaves the element undecided,
// unless an earlier {test} is true or another operand of an `and` or an `or` makes the {test} that
// meets it true. The [inherited attributes] of an element are, of a document element, none, and,
// of any other, each attribute of the element holding it whose use is inheritable, or, no use
// claiming it, whose top-level declaration is where a lax or strict {attribute wildcard} admits
// it, then each inheritable constrained use's {lexical form} where the attribute is absent, then
// the holding element's own [inherited attributes] of any other name (key-p-inherited,
// e-inherited_attributes), as codec's runtime path composes them. The element is then decoded as
// one that type governs, its {value constraint} and its xsi:nil read under that type, and is
// undecided where the table selects xs:error or a complex type with {abstract} true, against which
// none is valid, or where it carries an xsi:type, which may override the selection (cvc-elt clause
// 4). Its value is the branch struct of that type, or, of a declaration of one governing type,
// that type's own.
//
// No DecodeN admits the xsi:type that every valid instance of a declaration with no {type table} whose {type definition} has
// {abstract} true carries ("An element declaration's governing types", cvc-elt clause 4). A simple type whose {primitive
// type definition} is xs:string or xs:anyURI, compared by identity with the schema's builtins, so not a special type, must
// have one whiteSpace facet, of {value} preserve, replace or collapse, and no other facet but a length, minLength and
// maxLength whose {value} a Go int holds, a pattern each of whose values regex.Translate translates and whose translations,
// joined, the standard-library regexp compiles, the builtin ones of xs:Name, xs:NCName, xs:NMTOKEN and xs:language among
// them, and an enumeration. A simple type is of role xs:ID, xs:IDREF or xs:ENTITY where it is or derives from that type,
// is a list whose {item type definition} is of that role, as xs:IDREFS and xs:ENTITIES are, or is a union with
// a basic member that is or derives from that type, so a union may be of several. A declaration of a simple type of role
// xs:ID or xs:IDREF, or of a union of role xs:ENTITY, gets no fast function; an xs:ID or xs:IDREF value of a document
// element breaks cvc-id clause 1 (Structures §3.3.4.5, §3.17.5.2): an ID binds the document element's parent, outside
// the validation root, and an IDREF finds no ID. The type of a complex type's attribute use, particle or simple content
// may be of either role where the complex-type bullet and the nested-type paragraph above admit it, and its DecodeN
// decides cvc-id (cvc-elt clause 7) as codec's runtime path does, over the whole document, each item of a list a value of
// its own, and a value or an item of a union an ID, an IDREF or an ENTITY value only where its ·active basic
// member· is or derives from that type (Structures §3.16.4 key-vtype): an ID value of an attribute binds the
// attribute's element, and one of the content of a child of simple type or of simple content binds the element
// holding that child (§3.17.5.2 iib-binding clause 2), a nilled child having no value; a document one of whose
// ID values binds two elements (clause 2), or one of whose IDREF values equals no ID value that binds one (clause
// 1), wherever in the document it stands, is undecided. Each ENTITY value must be a name the HasUnparsedEntity
// of the Reader of package github.com/kud360/goxsd8/parser/xmltree that read the document reports true for,
// the Reader codec's runtime path reads [unparsedEntities] from (cvc-simple-type clause 3), a document holding one it
// reports false for being undecided. A simple type over bool must have no facet but a whiteSpace collapse and a pattern each
// of whose values regex.Translate translates and whose translations, joined, the standard-library regexp compiles; one over
// a duration datatype struct none but a whiteSpace collapse, such a pattern, an enumeration, and a minInclusive,
// minExclusive, maxInclusive and maxExclusive whose {value}, folded by the Canonical of the governing mapping package
// value's doc names for the facet, the type's own governing mapping parses and renders back by its own Canonical with no
// error, a value beyond either mapping's capacity (Datatypes §5.4, value.Mapping), or of no canonical form, as an
// xs:yearMonthDuration of 0 months has none (Datatypes §3.4.26.1), declining the type as a form its own mapping's Parse
// rejects does; and one over a date or time datatype struct none but those and an explicitTimezone, which fails no value
// where its {value} is optional, as a whiteSpace collapse fails none (Datatypes §4.3.6, §4.3.14.3 clause 3), and which a
// stage tests where it is required or prohibited (below); and one over xs:dateTimeStamp's datatype struct none but those and
// an explicitTimezone required, which, with a whiteSpace collapse, are the two facets Datatypes §3.4.28.2 fixes and
// timezone-valid-restriction (§4.3.14.4) keeps on every type derived from it, and which its {facets}, in the order
// xsd.SimpleType.EffectiveFacets gives them, must hold ahead of every bound and enumeration. One over xs:precisionDecimal's
// datatype struct must have no facet but those the sentence above admits over a duration datatype struct, on the same
// conditions, a totalDigits whose {value} is at most 2147483647, and a minScale and a maxScale, whose {value} may be any
// integer (xsd-precisionDecimal §3.3). One over xs:QName's datatype struct, which xs:NOTATION shares, must have no facet but
// a whiteSpace collapse, a pattern each of whose values regex.Translate translates and whose translations, joined, the
// standard-library regexp compiles, which a stage matches against the lexical, never the expanded name it resolves to, and a
// length, minLength and maxLength, which no stage tests, since every value of xs:QName and xs:NOTATION is facet-valid for
// each (cvc-length-valid, cvc-minLength-valid and cvc-maxLength-valid, clause 1.3 each), and an enumeration, each of whose
// members, normalized under the whiteSpace in force on the {base type definition} of the type declaring the facet, is
// Datatype Valid against that base and resolves at generation time to an expanded name under the bindings in scope at its
// <enumeration> element (Datatypes §3.3.18), never the document's, which a stage after the Emitter's function tests; and,
// unless it has an enumeration, its {primitive type definition} must not be xs:NOTATION, whose lexical mapping accepts the
// name of a notation no declaration names, which its value space excludes (Datatypes §3.3.19), while each member of an
// enumeration, Datatype Valid against its base, names a declared one. Its enumeration stage compares the expanded name that
// function returns with each member's by Go's ==, which decides as codec's runtime path does where the backend's xs:QName
// and xs:NOTATION values are equal exactly when the expanded names they resolve to are, as strict's are. One over a sized
// integer must have no facet but a whiteSpace collapse, a pattern, fractionDigits 0, totalDigits, minExclusive, maxExclusive
// and an enumeration, and at least one minInclusive and one maxInclusive, an exclusive bound counting toward neither; one
// over big.Int the same facets but for the inclusive bounds, of which it needs none, since big.Int holds every integer and
// no Go range needs guarding. One over big.Rat must have no facet but a whiteSpace collapse, a pattern, totalDigits,
// fractionDigits, minInclusive, minExclusive, maxInclusive, maxExclusive and an enumeration. A totalDigits or fractionDigits
// of one of these three must have a {value} to 2147483647, which xsd.SchemaBuilder.Finalize admits from 1 for a totalDigits
// and from 0 for a fractionDigits. One over []byte, the Go type "Simple types" gives xs:hexBinary and xs:base64Binary, must
// have no facet but a whiteSpace collapse, a length, minLength and maxLength whose {value} a Go int holds, a pattern each of
// whose values regex.Translate translates and whose translations, joined, the standard-library regexp compiles, and an
// enumeration. One over float32 or float64, the Go types "Simple types" gives xs:float and xs:double, must have no facet but
// a whiteSpace collapse, a pattern each of whose values regex.Translate translates and whose translations, joined, the
// standard-library regexp compiles, a minInclusive, minExclusive, maxInclusive and maxExclusive whose {value}, folded by the
// Canonical of the governing mapping package value's doc names for the facet, the type's own governing mapping parses and
// renders back by its own Canonical with no error, and an enumeration. An enumeration of one of these nine, or of a type
// whose {primitive type definition} is xs:string or xs:anyURI, must have each member, normalized under the whiteSpace in
// force on the {base type definition} of the type declaring the facet, map, under the governing mapping package value's doc
// names for the facet, to a value that mapping's Canonical folds to a canonical integer, over big.Rat to a canonical
// decimal, over []byte, float32, float64, a duration datatype struct, xs:precisionDecimal's, a date or time datatype struct
// and xs:dateTimeStamp's datatype struct to a form the type's own governing mapping parses and renders back by its own
// Canonical with no error, and over string to any string. Beside the facets these sentences admit on each, a type whose
// {primitive type definition} is xs:string, xs:anyURI or xs:date, or one over a sized integer or big.Int, may have an
// assertions facet, each {test} of whose {value}, an inherited one among them, is of a form that the function of package
// github.com/kud360/goxsd8/xpath for the type, StringFacetConditions, DateFacetConditions or IntegerFacetConditions, states
// and reads, and each xs:date constant of such a {test} one that xs:date's own governing mapping parses, to a value whose
// Canonical form the type's governing mapping parses and renders back by its own Canonical with no error. A {test} calling
// fn:current-date is of none, since a DecodeN is given no instant. Codegen evaluates no {test}, so a condition of this
// section that a lexical, an enumeration member's item or a fixed {value} among them, be Datatype Valid against a type is
// met by none where the type has an assertions facet. A declaration whose type, one of whose complex type's leaf types, or
// whose list's or one of whose complex type's lists' {item type definition}, has an enumeration over a Go type the sentences
// above admit none for, a totalDigits or fractionDigits whose {value} exceeds 2147483647, an assertions facet the sentences
// above do not admit, or a pattern that regex.Translate or regexp refuses, therefore gets no fast function, and neither does
// one whose list type, or one of whose complex type's list types, has an assertions facet, a pattern that regex.Translate or
// regexp refuses, or an enumeration the list bullet above does not admit. The fast function of an atomic simple type whose
// {primitive type definition} is xs:string or xs:anyURI chains the whiteSpace stage of its facet's {value}, none for
// preserve, each #x9, #xA and #xD made #x20 for replace, and that and then each run of #x20 made one and none leading or
// trailing for collapse (rf-whiteSpace, Datatypes §4.3.6), then a pattern stage per derivation step that has pattern facets,
// in {facets} order, each matching the whole normalized value against one regexp compiled at generation time from its step's
// values, translated by regex.Translate, as the branches of one, so a value must match one of each step's values
// (cvc-datatype-valid clause 1, cvc-pattern-valid), then the Emitter's function, and then a stage per length, minLength,
// maxLength and enumeration: a length stage measures the string that function returns in characters, Unicode code points and
// not bytes (cvc-length-valid, cvc-minLength-valid and cvc-maxLength-valid, clause 1.1 each), and an enumeration stage
// compares that string with each member, folded at generation time, by Go's ==, which decides as codec's runtime path does
// where the backend's string values are equal exactly when their Canonical forms are, as strict's are. That of a special
// type is this package's own function, which returns the lexical as a string, unchanged. That of any other atomic simple
// type chains the whiteSpace stage collapse; then, for an integer, the pattern stage of xs:integer's pattern, compiled at
// generation time from regex.Translate's output into a standard-library regexp; then, for an integer, big.Rat, []byte,
// float32, float64, bool or a datatype struct, a pattern stage per other derivation step that has pattern facets, in
// {facets} order, each compiled from its step's values as a string's is, so a value must match one of each step's values,
// and an integer xs:integer's pattern too (cvc-pattern-valid), and is charged a pattern it fails before the Emitter's
// function and every other stage, as codec's runtime path charges it; then, for an integer, the Emitter's function, a stage
// per bound facet, comparing sign and digits with the bound's {value} folded to a canonical integer, a stage per
// enumeration, comparing as the bound stages do with each member folded at generation time to a canonical integer, and a
// stage per totalDigits; and, for big.Rat, the Emitter's function and then a stage per bound facet and per enumeration,
// comparing in xs:decimal's value space the sign, integer digits and fractional digits of the lexical that function accepted
// with the bound's {value}, or each member, folded to a canonical decimal, and a stage per totalDigits and per
// fractionDigits; and, for a datatype struct, the Emitter's function, whose value, the unnamed struct of its fields, the
// chain converts to the type xsd_gen.go declares for an element whose governing type it is, and returns as it is for a
// complex type's child, attribute or simple content and for a list's item, whose field or list takes it by assignment
// whichever package declares the struct, but, for xs:precisionDecimal's, the chain converts that value to the package's
// PrecisionDecimal for each of these, as the paragraph on its unnamed struct states, and, for xs:dateTimeStamp's, that
// function returns the unnamed struct of xs:dateTime's fields, a stage then charges cvc-explicitTimezone-valid (Datatypes
// §4.3.14.3 clause 1) where that value has no timezoneOffset, after the function's own cvc-datatype-valid, as codec's
// runtime path charges both, then a stage per minInclusive, minExclusive, maxInclusive, maxExclusive and enumeration
// compares that value as one of a date or time datatype struct does (below), after the timezone stage, the {facets} order
// the sentence above on xs:dateTimeStamp's datatype struct requires, which codec's runtime path charges them in and
// cvc-datatype-valid clause 3 leaves to it, ordering no value-based facet before another, and the chain then builds the
// unnamed struct of xs:dateTimeStamp's fields from its fields, the timezoneOffset its pointer's value, which it converts or
// returns as it would the function's value, and then, for a date or time datatype struct, a stage per minInclusive,
// minExclusive, maxInclusive, maxExclusive and enumeration, in {facets} order, comparing that value with the bound's
// {value}, or with each member, mapped from its canonical form by the same function when the package initializes, in the
// order of Datatypes §D.2.1 on their timeOnTimeline (§E.3.4), exact for any year, so that where exactly one of the two has a
// timezoneOffset, the order is the one imputing both +14:00 and -14:00 to the other gives, and where the two imputations
// give different orders the value is incomparable with the {value} or the member, fails the bound, charged its rule
// (cvc-minInclusive-valid, cvc-minExclusive-valid, cvc-maxInclusive-valid, cvc-maxExclusive-valid), and is equal to no
// member it is incomparable with, so a timezone-less value equals no timezoned member, while a value equals a member of
// another timezoneOffset on the same timeline, which decides as codec's runtime path does wherever the backend's values of
// the type are ordered, and equal, as §D.2.1 orders them, and identical only where they are equal, as strict's are, and a
// stage per explicitTimezone required or prohibited among them, in {facets} order, charging cvc-explicitTimezone-valid
// (Datatypes §4.3.14.3) clause 1 where that value has no timezoneOffset under required and clause 2 where it has one under
// prohibited, a timezoneOffset of 0 being one (§D.2.1), and, for a duration datatype struct, a stage per minInclusive,
// minExclusive, maxInclusive, maxExclusive and enumeration, in {facets} order, comparing that value with the bound's
// {value}, or with each member, mapped from its canonical form by the same function when the package initializes: with a
// bound in the order of Datatypes §3.3.6.1, exactly, which over xs:duration's is both added to each of its four reference
// dateTimes, so that a value those four order differently against the {value}, P1M against P30D among them, is incomparable
// with it and fails the bound, charged its rule, and so is one all four order equal to it but not identical to it, as
// P22M31D is to P23M, which fails every bound, and which over xs:dayTimeDuration's and xs:yearMonthDuration's, whose values
// differ in their one field alone, is the numeric order of that field, Seconds or Months, under which no two values are
// incomparable (Datatypes §3.4.27, §3.4.26.2); and with a member by identity, each of its fields equal to the member's,
// which §3.3.6.1 makes its equality, so P12M equals the member P1Y, PT24H the member P1D and P22M31D not the member P23M;
// which decides as codec's runtime path does wherever the backend's durations are ordered as §3.3.6.1 orders them and equal
// only where identical, as strict's are; and, for xs:precisionDecimal's datatype struct, a stage per minInclusive,
// minExclusive, maxInclusive, maxExclusive, enumeration, totalDigits, minScale and maxScale, in {facets} order, testing that
// value ahead of its conversion: a bound or an enumeration stage compares it with the bound's {value}, or with each member,
// mapped from its canonical form by the same function when the package initializes, in the order of xsd-precisionDecimal
// §3.1, exact at any exponent and building no power of ten, under which 3 equals 3.00, 0 equals -0, each infinity equals
// itself alone and NaN is incomparable with every value, so that NaN fails every bound, charged its rule, and a value
// matches a member it is equal to or, both being NaN, identical to; a totalDigits stage counts the digits of its
// coefficient, trailing zeros included, so 3.00 has 3 and 0.05 has 1, and passes a zero, an infinity and NaN
// (cvc-totalDigits-valid, xsd-precisionDecimal §4.1.1); and a minScale or maxScale stage compares its ·scale·, a zero's too,
// with the facet's {value}, both whole integers of any magnitude, and passes an infinity and NaN, which have none
// (cvc-minScale-valid, cvc-maxScale-valid); which decides as codec's runtime path does wherever the backend's values are
// ordered and equal as that section makes them, NaN is identical to itself, and each value's total digits and ·scale· are
// the ones these stages read, as strict's are; and, for []byte, the Emitter's function and then a stage per length,
// minLength, maxLength and enumeration: a length stage measures the octets that function returns, never the lexical's
// characters (cvc-length-valid, cvc-minLength-valid and cvc-maxLength-valid, clause 1.2 each), and an enumeration stage
// compares those octets, as octets, by bytes.Equal with each member, mapped from its canonical form by the same function
// when the package initializes, which decides as codec's runtime path does where the backend's values of the type are equal
// exactly when their octets are, as strict's are; and, for float32 or float64, the Emitter's function and then a stage per
// minInclusive, minExclusive, maxInclusive, maxExclusive and enumeration, comparing the value that function returns with the
// bound's {value}, or with each member, mapped from its canonical form by the same function when the package initializes, by
// Go's order operators and ==, under which a NaN is neither less than, greater than nor equal to any value, itself included,
// and -0 equals 0, so that a NaN value fails every bound, every value fails a bound whose {value} is NaN, and a value
// matches a member it is equal to or, both being NaN, identical to (Datatypes §3.3.4.1, §3.3.5.1), which decides as codec's
// runtime path decides where the backend's values are ordered, equal and identical as IEEE binary32/binary64 values are, as
// strict's are. A totalDigits or fractionDigits stage of an integer or of big.Rat counts the digits of the lexical the
// Emitter's function accepted as codec's runtime path counts those of its value, its sign uncounted, its leading integer
// zeros and trailing fractional zeros stripped, so 0012.50 has 3 total digits and 1 fraction digit, -123 has 3 total digits,
// 0.012 has 3 total digits, and zero has 1 total digit and no fraction digit, and rejects a value whose count exceeds the
// facet's {value} (cvc-totalDigits-valid, cvc-fractionDigits-valid). Each length, bound, enumeration, explicitTimezone,
// totalDigits, fractionDigits, minScale and maxScale stage runs in {facets} order, the order codec's runtime path tests them
// in, which the spec, whose {facets} is a set, leaves to it, so a value is charged the first of those facets it fails; each
// rejects a value equal to the {value} of a minExclusive or maxExclusive (cvc-minExclusive-valid, cvc-maxExclusive-valid),
// admits one equal to that of a minInclusive or maxInclusive, and rejects a value equal or identical to no member of an
// enumeration (cvc-enumeration-valid, Datatypes §2.2.2), so 01 equals the member 1 and, over big.Rat, 1.50 the member 1.5. A
// stage per {test} of an assertions facet, in the order of its {value}, a base type's ahead of those a derivation adds,
// follows all of these stages, wherever the facet stands in {facets}, as codec's runtime path runs them, and rejects a value
// of which its {test} is not true (cvc-assertions-valid, Datatypes §4.3.13.3): over a type whose {primitive type definition}
// is xs:string or xs:anyURI, of the string the Emitter's function returned; over an integer, of the integer its lexical
// spells, whatever its magnitude; and over xs:date's datatype struct, of the value that function returned, its year the Year
// it holds, never normalized to UTC, and its order against a constant that of their timeOnTimelines alone, a value with no
// timezoneOffset standing at Z, so that the two are never incomparable, as a bound's order makes them. Such a stage decides
// as codec's runtime path does where the backend's values of xs:string, xs:anyURI, xs:boolean, xs:integer, xs:decimal and
// xs:date, those of a type derived from one among them included, implement value.Canonical wherever strict's do and have the
// canonical forms, the equality, the order and the timezone presence strict's have. Whatever the backend, an integer's chain
// returns the *xsderr.Error the Emitter's function gives for a lexical its Mapping's Parse rejects before any bound,
// enumeration, totalDigits or assertion stage runs, and holds any other error of that function, a conversion fault, until
// every bound, enumeration, totalDigits and assertion stage has passed, so a value outside a sized Go type's range but
// within the backend's capacity is charged to the first bound, enumeration, totalDigits or assertions facet it fails;
// big.Rat's value stages follow the function, so they read no lexical outside xs:decimal's lexical space, and a datatype
// struct's stages follow it too. A complex type's leaf whose {primitive type definition} is xs:string, with a whiteSpace
// preserve and no pattern, length, minLength, maxLength, enumeration or assertions facet, and which neither a fixed
// constrained use nor an element of a fixed {value constraint} has, gets the Emitter's function alone; any other leaf gets
// the chain an atomic simple type's fast function is, with the last stage the paragraphs above on constrained uses and on
// {value constraint}s state for a fixed one's, in a function of its own that the fast file holds once however many leaves
// call it. The fast function of a list first, where its type has patterns, collapses its character content's whiteSpace and
// matches the whole result against the pattern of each derivation step in turn, each compiled at generation time from its
// step's values, translated by regex.Translate, as the branches of one regexp (cvc-datatype-valid clause 1,
// cvc-pattern-valid), so a list's pattern is charged before its items' rules, as codec's runtime path charges it; it then
// splits its character content into items at each run of XML 1.0's S, which is the list's whiteSpace collapse and then its
// split at each #x20 (Datatypes §2.4.1.2), maps each item as a complex type maps a leaf of its {item type definition}, or,
// where that is a union, as the union's fast function (below) maps it, by its own ·active basic member· (clause 2.2,
// Structures §3.16.4 key-vtype clause 2), and then tests the list against each length, minLength and maxLength, which
// measure a list in items (cvc-length-valid, cvc-minLength-valid and cvc-maxLength-valid, clause 2 each), against an
// enumeration, and then, of an element or an attribute of a fixed {value constraint} the paragraphs above admit, against the
// constraint's {value}, each as the next paragraph states. It tests the facets in {facets} order and the constraint after
// them, all after every item is mapped, the order codec's runtime path tests them in. A DecodeN maps the character content
// of a child, the normalized value of an attribute or simple content whose type is such a list as the list's fast function
// maps a document element's, in a function the fast file holds once for each {value} and rule of a fixed {value constraint}
// over it, and once for none, however many DecodeN entries call it, whose result, a slice of what its items' function
// returns, the field takes item by item where that is a datatype struct.
//
// What a list is held to is the {value} of a fixed {value constraint} (cvc-elt clause 5.2.2.2.2, cvc-au, cvc-attribute
// clause 4) or some member of its type's enumeration (cvc-enumeration-valid): the list must be equal or identical to it. Two
// lists are equal where they hold as many items and each is equal to the other's item at its position, and identical where
// they hold as many and each is identical to it, never some of each (Datatypes §2.2.1, §2.2.2), so NaN 0 matches NaN 0 and 1
// -0 matches 1 0, but NaN -0 matches NaN 0 by neither. Over any item but a union, two items are compared as an atomic value
// is with a member, or, over bool and over xs:QName's datatype struct, by Go's ==, and only over float32 and float64 is one
// of two identical items not equal to the other. Over a union, each item, the literal's too, is of its own ·active basic
// member·, two of different {primitive type definition}s are never equal, and two of one are compared in the Go type of the
// list's item's own member, so over a union of xs:int and xs:boolean 01 true matches 1 true and 1 1 does not, and over one
// of xs:int and xs:decimal 1.0 matches 1; there a date or time item equal to the literal's is identical to it where their
// timezoneOffsets are one, so over a union of xs:double and xs:dateTime an item of another timezoneOffset matches beside a 1
// and not beside a NaN. Such a literal is read at generation time, split into items by the list's whiteSpace collapse and at
// each #x20 (Datatypes §4.3.5.2), and is admitted where the {item type definition} is no union and is over neither
// xs:dateTimeStamp's nor xs:precisionDecimal's datatype struct, or is a union with no basic member over either or over
// xs:QName's, and each item is Datatype Valid against the {item type definition}. Over any but a union, an item must also
// map, under that type's governing mapping, to a value its Canonical folds to true or false over bool, to a canonical
// integer over big.Int, to a canonical integer the Go type holds over a sized integer, to a canonical decimal over big.Rat,
// to a form that mapping's Parse accepts and its Canonical renders back with no error over []byte, float32, float64, a
// duration datatype struct and a date or time datatype struct, and to any string for a type whose {primitive type
// definition} is xs:string or xs:anyURI; over xs:QName's datatype struct, which xs:NOTATION shares and which a fixed {value
// constraint} is admitted over nowhere, it must instead be Datatype Valid under the bindings in scope at the member's
// <enumeration> element, never the document's, and resolve under them to an expanded name (Datatypes §3.3.18). Over a union,
// an item must be read as the paragraph on constrained uses requires of a fixed {value} over that union, a sized integer
// that does not hold its form being the Go type of no value equal to it. A form over []byte, float32, float64, a duration
// datatype struct or a date or time datatype struct is mapped, when the package initializes, by the Emitter's function of
// its type's governing mapping, never by that type's pattern stages.
//
// The fast function of a union maps its character content by the chain of each basic member in turn, in basic-member order,
// the chain an atomic simple type's fast function is, one over xs:QName's datatype struct called with the bindings the
// union's own function takes, and takes the first that accepts it, its ·active basic member· (Datatypes §2.4.1.3,
// cvc-datatype-valid clause 2.3): a chain rejecting it with an *xsderr.Error, its Emitter's function's or a stage's of the
// member's own facets alike, moves on to the next member, as codec's runtime path does, any other error of a chain leaves
// the document undecided, and every chain rejecting it rejects it (clause 2.3). It then matches the content, normalized by
// that member's whiteSpace stage, against the union's pattern of each derivation step in turn (clause 1,
// cvc-pattern-valid), and then tests that member's value against the union's enumeration (clause 3, cvc-enumeration-valid),
// neither stage moving on to a later member, so a value either fails is rejected. Each member of the enumeration is read at
// generation time under its own ·active basic member·, the first basic member the ValidDefault of value.NewValueSpace
// decides it valid against (src-enumeration-value), normalized by that member's whiteSpace and mapped and folded by the
// Parse and Canonical of the mapping of that member's {primitive type definition}, and a value is equal to a member only of
// its own basic member's {primitive type definition} (Datatypes §2.2.1, §2.2.2), compared as that basic member's
// enumeration stage compares a value with its own members (above), so xs:int's 1 equals the member 1.0 read under
// xs:decimal, and a value of a basic member no member of whose primitive the enumeration holds fails it. Of an element or
// an attribute of a fixed {value constraint} the paragraphs above admit, it last tests that member's value against the
// constraint's {value}, moving on to no later member either: the {value} is read at generation time as a member of the
// enumeration is, a value of a basic member of another {primitive type definition} than the {value}'s fails it, and any
// other is compared with it as with a member, or, over bool, by Go's ==, so true fails a fixed 1 over a union of xs:int and
// xs:boolean, and 1 meets a fixed 1.0 over one of xs:int and xs:decimal. A DecodeN maps the character content of a child,
// the normalized value of an attribute or simple content whose type is such a union as the union's fast function maps a
// document element's, in a function the fast file holds once for each {value} and rule of a fixed {value constraint} over
// it, and once for none, however many DecodeN entries call it.
//
// The fast file holds each Emitter's function, an Emit, EmitScoped or EmitAppend one, once as its own function however many fast
// functions call it, under the file's one import block. So an Emitter's function counts as one its Emitter does not emit where
// one of its import paths shares a package name, read as the path's last element or, where that element is v followed by digits,
// the element before it, with a different path that the function itself imports or that a function reached before it imports.
// Functions are reached declaration by declaration in document order, and within a declaration given a fast function first,
// where it is nillable but of xs:anyType itself, xs:boolean's, then each Emit or EmitScoped function of its leaf types,
// xs:boolean's ahead of a nillable particle's, those a {type table}'s {test}s map an attribute's value by ahead of the types it
// selects', one of xs:anyType itself apart, its nested types', attribute uses' but xsi:type's, an {attribute wildcard}'s
// declared matches' and a wildcard alternative's, a sequence's or an all's wildcard's, an {open content}'s and a wildcard
// wrapper's matches' included, in the order its decode functions call them, then those of the content of each match of a complex
// type those functions reach, through another's among them, in the schema's order of the matches, then, where one of those
// functions holds an element of xs:anyType itself, or a child raw as one is, those of each match of a simple type of the lax
// wildcard that is xs:anyType's own content, and then those of its {attribute wildcard}'s declared matches, and, ahead of all of
// these, each EmitAppend function the AppendN below calls; each is reached whether or not a type xsd_gen.go declares, or the
// wildcard wrapper paragraph above, withholds the entry calling it, and one reached before is not reached again. An Emit or
// EmitScoped function that counts so declines its leaf type, as one answering ok false does, and an EmitAppend function
// withholds AppendN alone. A declaration whose fast function, asked again, reaches such a function more times than its first
// answer reached functions gets no fast function. The agreement each fast function keeps with codec's runtime path is the one
// package codec's doc states in "# Runtime and generated paths".
//
// For each declaration given a fast function, whose type is N, the fast file
// also declares the entry
//
//	func DecodeN(data []byte) (N, error)
//
// unless xsd_gen.go declares a type named DecodeN or the wildcard wrapper paragraph above withholds
// it, returning, for a nillable declaration ("# Element declarations") but of xs:anyType itself in
// place of N, Nillable[N, A], its Nilled arm for a nilled document element and its Content arm for
// any other, each a value and no pointer. A nil error means codec.Decode of that result's type, R
// here, called with the target's Schema and Backend and, where R is or holds a Nillable, the
// codec.WithBranches of Nilled and Content for each instantiation, and, where it is or holds a
// choice's, a flattened particle's, a substitution group's or a union's sealed interface, the
// codec.WithBranches "# Complex types" states for the first two, "# Substitution groups" for a
// substitution group's, and for a union's one value of each variant in basic-member order, and,
// where it is or holds a PrecisionDecimal, the codec.WithPrecisionDecimalArms of the package's four
// arms in "Simple types"' order, and no other option, returns a pointer to a value equal to the one
// DecodeN returns: of a list, in N or in a field, one holding no item where its lexical holds none,
// and a []byte an empty lexical maps to, each empty and not nil, as codec.Decode's are, and each
// float32 and float64 of the same bits, any NaN standing for any other, so -0 is not 0; but of a
// document nested past the bound package codec's doc states in "# What decodes", which codec.Decode
// declines, DecodeN may return a value and a nil error, as the marker below states. Any other
// error wraps errors.ErrUnsupported and nothing else, comes with the zero R, nil for a Nillable,
// and is no verdict on data: DecodeN returns it for every document it does not decide, valid,
// invalid, ill-formed or one codec declines alike, but one nested deeper than the goroutine
// stack holds, and codec.Decode gives the verdict. GAP(codegen): the function of a type that
// reaches itself, by its nested types, by a wildcard's match or by an element held raw as
// xs:anyType's content is, calls itself once per level, with that stack alone to bound it, so it
// decodes past that bound of codec.Decode's, and that stack's overflow ends the process, no error
// returned (#5032). DecodeN reads data through the Reader of package
// github.com/kud360/goxsd8/parser/xmltree and decides a document only when it is well-formed, its
// document element has the declaration's expanded name (cvc-elt clause 1), and no element in it but
// a skip wildcard's child and those in it, held raw as the wildcard wrapper, wildcard alternative,
// sequence's wildcard, all's wildcard and {open content} paragraphs above state, carries xsi:type,
// whether or not its type has a use of it, so that no document holding an element of a type with a
// required one is decided, or carries xsi:nil but one a nillable declaration of R or of a field
// holding a Nillable, in R or in the type of a wildcard's match, governs (cvc-elt clauses 3 and 4),
// so a wildcard's match and an element of xs:anyType itself that carry it are undecided, whether or
// not codec.Decode decodes them. Such an element is nilled where the value of its xsi:nil, read as a
// leaf of xs:boolean is, is true, so " 1 " nills it, not nilled where it is false or the element
// carries none, and undecided where that leaf rejects it. A nilled one must hold what an element of
// empty content may (below; cvc-elt clause 3.2.3.1), and meet each condition below on its
// attributes, its type's required uses, its ID and IDREF values and its type's {assertions} among
// them (cvc-complex-type clauses 2 to 4 and 6), and none on its content (clause 1); its Nilled arm
// holds those attributes as its type's own fields would. Any other meets every condition below,
// xsi:nil apart. Of a simple type, the document element must carry no attribute but
// xsi:schemaLocation and xsi:noNamespaceSchemaLocation (cvc-type clause 3.1.1) and hold no element
// (cvc-type clause 3.1.2), and the fast function must accept its character content. Of xs:anyType
// itself, the document element must be one the xs:anyType paragraph above holds raw. Of any other
// complex type, the document element must carry no attribute but a declared use's, xsi:type's apart,
// those two and one its {attribute wildcard} admits as stated above (cvc-complex-type clauses 2.1,
// 2.2.1 and 2.2.2), and carry each required use's (clause 3), and each leaf's stages and Emitter's
// function, or a list's or a union's fast function, must accept each attribute's normalized value,
// an absent constrained use's as stated above among them, and each child's character content, and
// each {test} of its type's {assertions} must be true of its attributes so read, an absent
// constrained use's among them, and of its element children, whichever particle, wildcard or {open
// content} each is for: of how many of a name it has, a nilled child among them, of the value its
// fast function gives each of a name that is not nilled, and of a nilled element none (clause 6,
// cvc-assertion); but where a {test} reads the value of a child of a name, one of that name that a
// wildcard or an {open content} takes is undecided unless it names a match whose type is simple, a
// child held raw having no value read off it. Of simple content, the document element must hold no
// element, and the stages and the Emitter's function of its {simple type definition}, a leaf type,
// or a list's or a union's fast function, must accept its character content whole, white space
// included, a comment or a processing instruction in it dividing nothing (cvc-complex-type clause
// 1.2, key-iv), N's value field then holding what they map it to. Of empty content, the document
// element must hold no element and no character information item, white space included
// (cvc-complex-type clause 1.1); a comment, a processing instruction and an empty CDATA section are
// none. Of element-only or mixed content, it must hold, of a sequence not flattened ("# Particles"),
// for each particle in {particles} order, consecutive children with the expanded name of its element
// declaration, or, of a sequence's wildcard, each one the paragraph above on one gives it, or, of an
// <element ref> to a head whose field "Substitution groups" makes a sealed interface, each with that
// of any one of its members (cvc-accept clause 2.3), the member then the child's declaration, its
// type the child's type below, and the field holding, for each child, its member's branch value, one
// run whichever members its children name, and none naming an abstract declaration (cvc-elt clause
// 2): at least {min occurs} of them and, where its {max occurs} is a number, at most {max occurs}
// (cvc-accept clauses 2.1 and 2.2), and, of a sequence not spliced, one such run per occurrence, a
// child whose particle precedes the previous child's, or is that particle and follows {max occurs}
// children of it in that occurrence, opening the next occurrence, at least {min occurs} occurrences
// and, where its {max occurs} is a number, at most {max occurs} (cvc-accept clause 3), N's field nil
// where there is none, and, of an all, in any order, whatever children precede each (Structures
// §3.8.4.1.3), children each of one of its particles, attributed to it by name as a sequence's are
// or, of an all's wildcard, as the paragraph above on one states, consecutive or not, of each
// particle at least {min occurs} and, where its {max occurs} is a number, at most {max occurs}
// (cvc-accept clauses 2.1, 2.2 and 3), its field holding them in document order, or, of an all not
// spliced, no child, N's field then nil, and, of a nested choice (above), one particle of the
// sequence, which may be absent exactly where its {min occurs} is 0 or the choice is emptiable, its
// run the children of one of its particles alone, as of a choice with {max occurs} 1 below, or the
// occurrences a choice of its {max occurs} holds below, N's field of its sealed interface then
// holding that particle's branch value, or one per occurrence, nil where the run is empty, and, of
// a nested sequence held by its occurrence, one particle of the sequence too, which may be absent
// exactly where its {min occurs} is 0, its run its occurrences, each as of a sequence not spliced
// above, N's field holding a struct per occurrence, nil where the run is empty, and, of a choice
// with {max occurs} 1, the children of one particle alone, the one a child of the first child's
// expanded name may open, or the wildcard alternative or the sequence's wildcard that takes it, at
// least one of them, at least its {min occurs} and, where its {max occurs} is a number, at most
// {max occurs} (cvc-accept clause 3, Structures §3.8.4.1.2), or none where the choice is emptiable
// (§3.8.6.6 cos-choice-range, §3.9.6.3 cos-group-emptiable), N's sealed interface then nil and
// otherwise a value of that particle's branch struct, and, of a choice not flattened with {max
// occurs} above 1 or unbounded, occurrences each of any one of its particles, each a run of its
// {max occurs} children or, of a model group, as below, at least {min occurs} occurrences unless
// the choice is emptiable, whose missing ones match empty, and, where its {max occurs} is a number,
// at most {max occurs} (cvc-accept clause 3), N's field holding a branch value per occurrence in
// document order and nil where there is none, and, of a choice's particle whose term is a model
// group (above), in place of a run, the children of one occurrence of that group, a sequence's
// matched as a spliced sequence's, a nested choice or a nested sequence held by its occurrence
// among its particles as above, and a choice's as such a nested choice's, the particle's branch
// struct holding them as N holds a spliced sequence's, a child an element particle of such a group
// may take behind the previous child being that particle's and no wildcard's (Structures §3.8.4.2
// key-vpath), and, of a sequence or a choice that is flattened, children that some partition into
// occurrences of its model group takes, each occurrence valid against that group, so holding no
// child only where it is emptiable, at least {min occurs} occurrences and, where its {max occurs}
// is a number, at most {max occurs} (cvc-accept clause 3), whichever partition does, since the spec
// fixes none (its Note), N's field holding a branch value per child in document order and nil where
// there is none, and no other child (cvc-complex-type clause 1.4, cvc-complex-content, Structures
// §3.8.4.1.1), each child of a leaf type, a list or a union carrying no attribute but those two and
// holding no element (cvc-type clauses 3.1.1 and 3.1.2), and each child of a nested type meeting,
// as an element of that type, the conditions this paragraph sets the document element of a complex
// type of the same content, empty (white space included), simple, element-only or mixed, whichever
// the nested type's is (cvc-elt clause 5.2.1, cvc-type clause 3.2), and each child of xs:anyType
// itself held raw as the paragraph above on such an element states, each child a wildcard
// alternative, a sequence's wildcard or an all's takes decided as the paragraph above on that one
// states, and, beside those children, each child an {open content} takes decided as the paragraph
// above on one states; and, of element-only content, hold no character data outside its children
// but XML 1.0's S (cvc-complex-type clause 1.3, read conservatively), while mixed content may hold
// any, white space alone included, which decides nothing and goes to the fields the mixed content
// bullet of "# Complex types" states. Of a wildcard wrapper, it must hold exactly one child
// (cvc-accept clauses 1.1 and 1.2) and no character data outside it but XML 1.0's S; a child with
// the expanded name of one of the wildcard's matches must, of a simple type, carry no attribute but
// those two and hold no element (cvc-type clauses 3.1.1 and 3.1.2) and hold character content its
// match's mapping accepts, and, of a complex type, meet, as an element of that type, the conditions
// a child of a nested type does above, and any other must hold no element and be one the wildcard
// wrapper paragraph above holds raw; the wildcard's field then holds the child raw, as codec.Decode
// holds a wildcard's child, which "# xs:anyType" states. Of a simple or a complex type, each
// xs:IDREF and xs:ENTITY value must meet the cvc-id and cvc-simple-type clause 3 conditions stated
// above, and each unique, key and keyref the paragraph on uniques, keys and keyrefs above admits,
// of the document element's declaration or of a child's, one below a wildcard's match among them,
// the cvc-identity-constraint clause 3, 4.1, 4.2.1, 4.2.2 or 4.3 conditions stated there, over each
// element that declaration governs. The error carries no violation and no rule ID.
//
// For each declaration given a fast function that is not nillable, has no {value constraint} but a
// default of the empty string, has a namespace name and whose type is either a simple type over
// bool or a sized integer, or a complex type of element-only content with no {assertions}, no
// {attribute wildcard} and no {open content} whose sequence, spliced ("# Particles"), holds one
// particle, counted as the complex-type bullet above counts a sequence's particles, its term an
// inline element declaration, not nillable and with no {value constraint} but such a default,
// occurring one or more times without bound, and whose {attribute uses}, one of xsi:nil not
// counted, are exactly one, optional and with no effective value constraint, in README's order.xsd
// namespace layout, the particle's element declaration having the declaration's namespace name and
// the attribute declaration none, and no unique, key or keyref among whose {identity-constraint
// definitions}, nor among those of the particle's element declaration, its DecodeN tests, as the
// paragraph on uniques, keys and keyrefs above states, the fast file also declares the entry
//
//	func AppendN(dst []byte, v N) ([]byte, error)
//
// when the simple type, or, for a complex type, the particle's type and the
// attribute use's each, is a leaf type and is either a special type, a type
// whose {primitive type definition} is xs:string and which has no facet but a
// whiteSpace preserve, or a type over bool or a sized integer that has no
// totalDigits facet, no assertions facet and no pattern facet but xs:integer's,
// whose governing mapping's Emitter emits, by EmitAppend, a function literal
// for that type's Go type, importing nothing beyond the standard library and
// xsderr, and each of whose bounds, and each member of whose enumeration, that
// Go type holds; and unless xsd_gen.go declares a type named AppendN. Each
// entry is withheld for its own name alone, so a declared DecodeN withholds no
// AppendN, and a declaration of a complex type given neither entry contributes
// nothing to the fast file. A nil error means codec.Append, called with dst,
// the target's Schema and Backend, the declaration's expanded name and v and no
// option, returns the same bytes. Any other error wraps errors.ErrUnsupported
// and nothing else, comes with dst unextended, though AppendN may have written
// into its spare capacity, as codec.Append may, and is no verdict on v:
// codec.Append gives that. AppendN writes v only when every integer v holds
// lies within the minInclusive, minExclusive, maxInclusive and maxExclusive of
// its type, equal to neither exclusive bound, and, where its type has an
// enumeration, equals one of its members, which AppendN tests before it writes
// a byte, so a value outside the enumeration is unwritten, as
// Emitter.EmitAppend's doc requires of its caller, and, of a complex type, when
// the particle's field holds one or more values (cvc-complex-type clause 1.4,
// cvc-complex-content) and every string v holds is UTF-8 of XML 1.0 [2] Char
// characters, the check codec.Append makes whatever the backend, and, but for a
// special type's, is accepted by the Emitter's function. That acceptance stands
// for codec.Append's check that the governing mapping's Canonical renders the
// value as the string itself, which value.Emitter's doc makes the Emitter's
// promise for target string; a bool or an integer is written as the EmitAppend
// function writes it, which value.Emitter's doc makes the lexical Canonical
// renders. A written v is the document element's start tag declaring the
// namespace name as the default namespace, then, of a simple type, v itself,
// and, of a complex type, the attribute where v's field holds a value, the
// empty string included, then each value of the particle's field as a child, an
// empty element for the empty string, each string escaped as codec.Append
// escapes it; and then the end tag: no xsi:nil and no xsi:type (cvc-elt clauses
// 3 and 4). The fast file imports the standard library, xsderr and that
// Reader's package alone.
package codegen
