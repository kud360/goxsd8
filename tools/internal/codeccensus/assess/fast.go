package assess

import (
	"errors"
	"fmt"
	"io"
	"reflect"
	"slices"
	"strings"

	"github.com/kud360/goxsd8/codec"
	"github.com/kud360/goxsd8/internal/deepequal"
	"github.com/kud360/goxsd8/value"
	"github.com/kud360/goxsd8/xsd"
)

// A FastSummary is what [DriveFast] writes: each case DriveFast reads lands
// in exactly one of its rows (fastOutcomeOf), and every other case in none.
// Equal is a count; every other row holds the IDs of its cases, in the order
// DriveFast met them, and its count is its list's length (STYLE D3), so that
// the census's -paths can name the cases behind it. Every field is exported
// for the JSON the census reads.
type FastSummary struct {
	// Equal counts the cases whose generated Decode<N> returned no error and
	// a value deepequal.Equal to the one codec.Decode returned.
	Equal int
	// NoEntry holds one Tally per declaration shape ([Shape]) of the cases
	// whose type's package declares no Decode<N> for it, in the order the
	// cases first met each.
	NoEntry []Tally
	// NoEntryConditions holds one Tally per declining condition of the cases
	// NoEntry holds, keyed by the label their Codec carries
	// ([DeclinedCodecFor]), in the order the cases first met each: each case
	// lands in exactly one, so their lengths sum to NoEntry's.
	NoEntryConditions []Tally
	// NoEntryLeaves holds one Tally per leaf datatype ([Leaves]) of the cases
	// NoEntry holds, in the order the cases first met each, and one keyed
	// [NoLeaf] for those whose declaration reaches no leaf: a case lands in
	// the Tally of each datatype its declaration's leaves have, once each, so
	// the Tallies overlap and their lengths do not sum to NoEntry's.
	NoEntryLeaves []Tally
	// Punted holds one Tally per declaration shape of the cases whose
	// Decode<N> returned an error that errors.Is reports as
	// errors.ErrUnsupported, with the zero value of the type it returns,
	// in the order the cases first met each.
	Punted []Tally
	// Unequal holds the cases whose Decode<N> returned no error and a value
	// deepequal.Equal does not report equal to codec.Decode's.
	Unequal []string
	// Failed holds the cases whose Decode<N> panicked, or returned an error
	// errors.Is does not report as errors.ErrUnsupported, or one it does
	// beside a value other than that zero one: codec.Decode decoded each.
	Failed []string
}

// FastCodecFor returns [CodecFor]'s Codec of T under bound, which also calls
// entry, a generated Decode<N>, on a case's instance: T is N, or, of a
// nillable declaration, the package's Nillable over it.
func FastCodecFor[T any](entry func(data []byte) (T, error), bound ...codec.Option) Codec {
	k := CodecFor[T](bound...)
	k.fast = func(data []byte) (any, error) { return entry(data) }
	return k
}

// DeclinedCodecFor returns [CodecFor]'s Codec of T under bound, for a T whose
// package declares no Decode<N>, carrying decline, the label the census gives
// the reason: the one [DriveFast] tallies its cases under in
// [FastSummary.NoEntryConditions].
func DeclinedCodecFor[T any](decline string, bound ...codec.Option) Codec {
	k := CodecFor[T](bound...)
	k.decline = decline
	return k
}

// DriveFast reads one JSON [Request] from r and writes one JSON
// [FastSummary] to w. It reads each case [DriveEncode] round-trips, and no
// other: for each it calls the Codec's Decode<N>, where [FastCodecFor] gave
// it one, on the instance's bytes, and compares what it returns with the
// value the Codec's decode returned, under the bound options and
// codec.WithURI that decode passes (fastOutcomeOf). Its errors are Drive's,
// and [Shape]'s for a case it keys by its declaration's shape, and [Leaves]'
// for one without an entry, which it keys by its leaves' datatypes and its
// Codec's decline too; a case without an entry whose Codec carries no decline,
// which [DeclinedCodecFor] did not make, is an error.
func DriveFast(r io.Reader, w io.Writer, codecs []Codec) error {
	var sum FastSummary
	// noEntry and punted map a shape to its position in sum.NoEntry and
	// sum.Punted, conditions a decline to its position in
	// sum.NoEntryConditions, and leaves a leaf datatype to its position in
	// sum.NoEntryLeaves, for lookup only; nothing ranges over them (STYLE
	// D2).
	noEntry, conditions, leaves, punted := map[string]int{}, map[string]int{}, map[string]int{}, map[string]int{}
	err := walk(r, codecs, func(schema *xsd.Schema, backend value.Backend, data []byte, c Case, k Codec, own bool) error {
		v, in := roundTripped(schema, backend, data, c, k, own)
		if !in {
			return nil
		}
		o := fastOutcomeOf(k, data, v)
		switch o {
		case fastEqual:
			sum.Equal++
		case fastUnequal:
			sum.Unequal = append(sum.Unequal, c.ID)
		case fastFailed:
			sum.Failed = append(sum.Failed, c.ID)
		case fastNoEntry, fastPunted:
			decl, err := documentDeclaration(schema, data, c.Instance)
			if err != nil {
				return err
			}
			shape, err := Shape(schema, decl)
			if err != nil {
				return err
			}
			if o == fastNoEntry {
				if k.decline == "" {
					return fmt.Errorf("assess: case %s: its Codec carries neither a Decode<N> nor a declining condition", c.ID)
				}
				sum.NoEntry = addTally(sum.NoEntry, noEntry, shape, shape, c.ID)
				sum.NoEntryConditions = addTally(sum.NoEntryConditions, conditions, k.decline, k.decline, c.ID)
				return tallyLeaves(&sum, leaves, schema, decl, c.ID)
			}
			sum.Punted = addTally(sum.Punted, punted, shape, shape, c.ID)
		}
		return nil
	})
	if err != nil {
		return err
	}
	return writeSummary(w, sum)
}

// fastOutcome is the class of one case's Decode<N> call. The zero value is
// invalid (STYLE T1).
type fastOutcome uint8

const (
	// fastEqual: Decode<N> returned no error and a value equal to codec's.
	fastEqual fastOutcome = iota + 1
	// fastNoEntry: the Codec carries no Decode<N>.
	fastNoEntry
	// fastPunted: an error wrapping errors.ErrUnsupported, with the zero T.
	fastPunted
	// fastUnequal: no error, and a value unequal to codec's.
	fastUnequal
	// fastFailed: a panic, any other error, or an errors.ErrUnsupported
	// beside a value other than the zero T.
	fastFailed
)

// fastOutcomeOf classifies k's Decode<N> on data against v, the *T k's
// decode returned for data. The equality is deepequal.Equal of the T
// Decode<N> returns and *v, as its package doc states it, and not the round
// trip's same. It differs from a fast golden's differential (checkEntry) in
// that v comes from codec.Decode under k's bound options and codec.WithURI,
// where checkEntry calls codec.Decode with the options codegen's doc "# The
// Emitter seam" states the entry's agreement under, which pass no
// codec.WithURI. A punt is checked to come with the zero T, by isZero, as
// that section requires; that its error wraps errors.ErrUnsupported "and
// nothing else" is not checked.
func fastOutcomeOf(k Codec, data []byte, v any) fastOutcome {
	if k.fast == nil {
		return fastNoEntry
	}
	got, err, panicked := callFast(k.fast, data)
	if panicked {
		return fastFailed
	}
	if err != nil {
		if !errors.Is(err, errors.ErrUnsupported) || !isZero(got) {
			return fastFailed
		}
		return fastPunted
	}
	if !deepequal.Equal(got, reflect.ValueOf(v).Elem().Interface()) {
		return fastUnequal
	}
	return fastEqual
}

// callFast calls fast on data, and reports a panic it recovers as panicked
// true, so that one Decode<N>'s panic is a defect the census counts and not
// the end of its driver.
func callFast(fast func([]byte) (any, error), data []byte) (v any, err error, panicked bool) {
	defer func() {
		if recover() != nil {
			panicked = true
		}
	}()
	v, err = fast(data)
	return v, err, false
}

// isZero reports whether v, a T boxed as an any, is T's zero value, as
// deepequal.Equal compares them; a T that is an interface type boxes its
// zero value as nil.
func isZero(v any) bool {
	rv := reflect.ValueOf(v)
	return !rv.IsValid() || deepequal.Equal(v, reflect.Zero(rv.Type()).Interface())
}

// documentDeclaration returns the top-level element declaration of schema
// the document element of data, the instance named uri, names.
func documentDeclaration(schema *xsd.Schema, data []byte, uri string) (xsd.ElementDeclaration, error) {
	name := DocumentElement(data, uri)
	decl, ok := schema.Element(name)
	if !ok {
		return xsd.ElementDeclaration{}, fmt.Errorf("assess: instance %s: no top-level element declaration of %s", uri, name)
	}
	return decl, nil
}

// NoLeaf is the key of the Tally of cases with no leaf that the doc of
// [FastSummary.NoEntryLeaves] names.
const NoLeaf = "no leaf"

// tallyLeaves adds the case id, of the declaration decl of schema, to
// sum.NoEntryLeaves as that field's doc states, index mapping a key to its
// Tally's position.
func tallyLeaves(sum *FastSummary, index map[string]int, schema *xsd.Schema, decl xsd.ElementDeclaration, id string) error {
	keys, err := Leaves(schema, decl)
	if err != nil {
		return err
	}
	if len(keys) == 0 {
		keys = []string{NoLeaf}
	}
	for _, k := range keys {
		sum.NoEntryLeaves = addTally(sum.NoEntryLeaves, index, k, k, id)
	}
	return nil
}

// Shape returns the shape of the element declaration decl of schema, the
// key the fast census tallies a case without a fast decode under. It is the
// shape the declaration's own properties give it, read through package xsd,
// and never the condition codegen's fast admission failed on: a case is
// keyed the same whichever of its shape's properties, or of the properties
// the key leaves out, kept codegen from giving it a Decode<N>. The key is
// its {type definition}'s: a simple type's {variety} and, for an atomic
// one, the nearest of it and its bases in the XSD namespace; a complex
// type's {content type} {variety}, its particle's model group's
// {compositor} and particle count, and its {attribute uses}' count, each
// count 0, 1 or 2 or more; and then, each where decl has it, a {type
// table}, {nillable} true, a {value constraint} and identity-constraint
// definitions. Its error is a base chain or model group reference the
// finalized schema does not resolve.
func Shape(schema *xsd.Schema, decl xsd.ElementDeclaration) (string, error) {
	td, ok := schema.ResolvedType(decl.TypeDefinition())
	if !ok {
		return "", fmt.Errorf("assess: element %s: its {type definition} does not resolve", decl.Name())
	}
	shape, err := typeShape(schema, td)
	if err != nil {
		return "", fmt.Errorf("assess: element %s: %w", decl.Name(), err)
	}
	parts := []string{shape}
	if _, ok := decl.TypeTable(); ok {
		parts = append(parts, "a type table")
	}
	if decl.Nillable() {
		parts = append(parts, "nillable")
	}
	if _, ok := decl.ValueConstraint(); ok {
		parts = append(parts, "a value constraint")
	}
	if len(decl.IdentityConstraints()) > 0 {
		parts = append(parts, "identity constraints")
	}
	return strings.Join(parts, "; "), nil
}

// typeShape returns the part of [Shape] its doc states for td.
func typeShape(schema *xsd.Schema, td xsd.TypeDefinition) (string, error) {
	switch t := td.(type) {
	case *xsd.SimpleType:
		return simpleShape(schema, t)
	case xsd.ComplexType:
		return complexShape(schema, t)
	}
	return "", fmt.Errorf("a type definition of kind %T", td)
}

// simpleShape returns [Shape]'s part for the simple type t.
func simpleShape(schema *xsd.Schema, t *xsd.SimpleType) (string, error) {
	variety, err := t.Variety(schema)
	if err != nil {
		return "", fmt.Errorf("reading the {variety} of %s: %w", t.Name(), err)
	}
	switch variety.(type) {
	case xsd.List:
		return "simple type, list", nil
	case xsd.Union:
		return "simple type, union", nil
	}
	key, err := atomicKey(schema, t)
	if err != nil {
		return "", err
	}
	return "simple type, atomic, from " + key, nil
}

// atomicKey returns the key of the atomic simple type t, or of
// xs:anySimpleType, whose {variety} is absent: the nearest of t and its bases
// in the XSD namespace, as "xs:" and its local name, or "no XSD-namespace
// type" where the chain holds none. [Shape] and [Leaves] each key an atomic
// type by it.
func atomicKey(schema *xsd.Schema, t *xsd.SimpleType) (string, error) {
	for b := t; b != nil; {
		if b.Name().Space == xsd.XMLSchemaNS {
			return "xs:" + b.Name().Local, nil
		}
		next, err := b.Base(schema)
		if err != nil {
			return "", fmt.Errorf("reading the {base type definition} of %s: %w", b.Name(), err)
		}
		b = next
	}
	return "no XSD-namespace type", nil
}

// complexShape returns [Shape]'s part for the complex type t.
func complexShape(schema *xsd.Schema, t xsd.ComplexType) (string, error) {
	shape := "complex type, " + t.ContentType().Variety().String() + " content"
	if content, ok := t.ContentType().(xsd.ElementContent); ok {
		particle, err := particleShape(schema, content.Particle)
		if err != nil {
			return "", err
		}
		shape += ", " + particle
	}
	return shape + ", " + countOf(len(t.AttributeUses()), "attribute use", "attribute uses"), nil
}

// particleShape returns [Shape]'s part for p, a content type's {particle}:
// its model group's {compositor} and particle count, or the kind of a term
// that is no model group.
func particleShape(schema *xsd.Schema, p xsd.Particle) (string, error) {
	var group xsd.ModelGroup
	switch term := p.Term().(type) {
	case xsd.ModelGroupRef:
		def, ok := schema.ModelGroup(term.Name)
		if !ok {
			return "", fmt.Errorf("model group %s does not resolve", term.Name)
		}
		group = def.ModelGroup()
	case xsd.ResolvedTerm:
		g, ok := term.Term.(xsd.ModelGroup)
		if !ok {
			return fmt.Sprintf("a particle of %T", term.Term), nil
		}
		group = g
	default:
		return fmt.Sprintf("a particle of %T", term), nil
	}
	return group.Compositor().String() + " of " + countOf(len(group.Particles()), "particle", "particles"), nil
}

// Leaves returns the keys of the datatypes of the leaves the element
// declaration decl of schema reaches, each key once, in the order the read
// below first meets it: the keys the fast census tallies a case without a
// Decode<N> under, beside its [Shape]. A leaf is a simple type, keyed as
// [Shape] keys an atomic one, by the nearest of it and its bases in the XSD
// namespace, when it is atomic or is xs:anySimpleType; by its {item type
// definition}'s keys when it is a list; and by each of its {member type
// definitions}' keys when it is a union.
//
// The simple types read are decl's {type definition} when that is one; and
// when it is a complex type, its {simple type definition} where its {content
// type} is simple, the {type definition} of each of its {attribute uses}'
// declarations, and the {type definition} of each element declaration its
// content model contains, by Schema.ContainedElementDeclarations, <element
// ref> and <group ref> resolved and substitution-group members included;
// where such a contained declaration's type is complex, the same three are
// read from it, but for its own contained declarations of complex type. The
// read thus goes two levels of element declarations deep and stops
// there, on a recursive content model too, with no visited set (STYLE D4).
// No {type table}'s alternatives, wildcard, {attribute wildcard} or {open
// content} is read. A declaration reaching no simple type has no leaf, and
// Leaves returns nil. Its error is a reference the finalized schema does not
// resolve.
func Leaves(schema *xsd.Schema, decl xsd.ElementDeclaration) ([]string, error) {
	l := leafReader{schema: schema}
	if err := l.declaration(decl, true); err != nil {
		return nil, fmt.Errorf("assess: element %s: %w", decl.Name(), err)
	}
	return l.keys, nil
}

// leafReader holds the keys [Leaves] has read so far from one declaration's
// schema, in the order it first met each.
type leafReader struct {
	schema *xsd.Schema
	keys   []string
}

// add appends key to l's keys unless they hold it, so that a case counts
// once under each datatype however many of its leaves have it.
func (l *leafReader) add(key string) {
	if !slices.Contains(l.keys, key) {
		l.keys = append(l.keys, key)
	}
}

// declaration reads the leaves of decl's {type definition}, a complex one's
// contained declarations of complex type among them only where descend is
// true, as [Leaves]' doc states.
func (l *leafReader) declaration(decl xsd.ElementDeclaration, descend bool) error {
	td, ok := l.schema.ResolvedType(decl.TypeDefinition())
	if !ok {
		return fmt.Errorf("the {type definition} of element %s does not resolve", decl.Name())
	}
	switch t := td.(type) {
	case *xsd.SimpleType:
		return l.simple(t)
	case xsd.ComplexType:
		return l.complex(t, descend)
	}
	return fmt.Errorf("a type definition of kind %T", td)
}

// complex reads the leaves of the complex type t: its simple content's type,
// its attribute uses' declarations' types, and its contained declarations',
// those of complex type only where descend is true, each read with descend
// false.
func (l *leafReader) complex(t xsd.ComplexType, descend bool) error {
	if content, ok := t.ContentType().(xsd.SimpleContent); ok {
		if err := l.simple(content.SimpleType); err != nil {
			return err
		}
	}
	for _, u := range t.AttributeUses() {
		decl, ok := l.schema.ResolvedAttributeDeclaration(u)
		if !ok {
			return fmt.Errorf("the declaration of attribute use %s does not resolve", u.DeclarationName())
		}
		st, ok := l.schema.ResolvedSimpleType(decl.TypeDefinition())
		if !ok {
			return fmt.Errorf("the {type definition} of attribute %s does not resolve", decl.Name())
		}
		if err := l.simple(st); err != nil {
			return err
		}
	}
	for _, child := range l.schema.ContainedElementDeclarations(t) {
		if err := l.child(child, descend); err != nil {
			return err
		}
	}
	return nil
}

// child reads the leaves of child, a declaration a complex type's content
// model contains: those of a simple type always, and those of a complex type
// only where descend is true.
func (l *leafReader) child(child xsd.ElementDeclaration, descend bool) error {
	td, ok := l.schema.ResolvedType(child.TypeDefinition())
	if !ok {
		return fmt.Errorf("the {type definition} of element %s does not resolve", child.Name())
	}
	if _, complexType := td.(xsd.ComplexType); complexType && !descend {
		return nil
	}
	return l.declaration(child, false)
}

// simple reads the leaves of the simple type t, keyed as [Leaves]' doc
// states.
func (l *leafReader) simple(t *xsd.SimpleType) error {
	variety, err := t.Variety(l.schema)
	if err != nil {
		return fmt.Errorf("reading the {variety} of %s: %w", t.Name(), err)
	}
	switch variety.(type) {
	case xsd.List:
		item, err := t.Item(l.schema)
		if err != nil {
			return fmt.Errorf("reading the {item type definition} of %s: %w", t.Name(), err)
		}
		return l.simple(item)
	case xsd.Union:
		members, err := t.Members(l.schema)
		if err != nil {
			return fmt.Errorf("reading the {member type definitions} of %s: %w", t.Name(), err)
		}
		for _, m := range members {
			if err := l.simple(m); err != nil {
				return err
			}
		}
		return nil
	}
	key, err := atomicKey(l.schema, t)
	if err != nil {
		return err
	}
	l.add(key)
	return nil
}

// countOf renders n as the shape's buckets render it: "no", "1" or "2 or
// more", then one or many.
func countOf(n int, one, many string) string {
	switch n {
	case 0:
		return "no " + one
	case 1:
		return "1 " + one
	}
	return "2 or more " + many
}
