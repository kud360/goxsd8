package assess

import (
	"errors"
	"fmt"
	"io"
	"reflect"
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
	// Punted holds one Tally per declaration shape of the cases whose
	// Decode<N> returned an error that errors.Is reports as
	// errors.ErrUnsupported, with the zero N, in the order the cases first
	// met each.
	Punted []Tally
	// Unequal holds the cases whose Decode<N> returned no error and a value
	// deepequal.Equal does not report equal to codec.Decode's.
	Unequal []string
	// Failed holds the cases whose Decode<N> panicked, or returned an error
	// errors.Is does not report as errors.ErrUnsupported, or one it does
	// beside a value other than the zero N: codec.Decode decoded each.
	Failed []string
}

// FastCodecFor returns [CodecFor]'s Codec of T under bound, which also calls
// entry, the generated Decode<N> whose N is T, on a case's instance.
func FastCodecFor[T any](entry func(data []byte) (T, error), bound ...codec.Option) Codec {
	k := CodecFor[T](bound...)
	k.fast = func(data []byte) (any, error) { return entry(data) }
	return k
}

// DriveFast reads one JSON [Request] from r and writes one JSON
// [FastSummary] to w. It reads each case [DriveEncode] round-trips, and no
// other: for each it calls the Codec's Decode<N>, where [FastCodecFor] gave
// it one, on the instance's bytes, and compares what it returns with the
// value the Codec's decode returned, under the bound options and
// codec.WithURI that decode passes (fastOutcomeOf). Its errors are Drive's,
// and [Shape]'s for a case it keys by its declaration's shape.
func DriveFast(r io.Reader, w io.Writer, codecs []Codec) error {
	var sum FastSummary
	// noEntry and punted map a shape to its position in sum.NoEntry and
	// sum.Punted, for lookup only; nothing ranges over them (STYLE D2).
	noEntry, punted := map[string]int{}, map[string]int{}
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
			shape, err := documentShape(schema, data, c.Instance)
			if err != nil {
				return err
			}
			if o == fastNoEntry {
				sum.NoEntry = addTally(sum.NoEntry, noEntry, shape, shape, c.ID)
				return nil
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
	// fastPunted: an error wrapping errors.ErrUnsupported, with the zero N.
	fastPunted
	// fastUnequal: no error, and a value unequal to codec's.
	fastUnequal
	// fastFailed: a panic, any other error, or an errors.ErrUnsupported
	// beside a value other than the zero N.
	fastFailed
)

// fastOutcomeOf classifies k's Decode<N> on data against v, the *T k's
// decode returned for data. The equality is deepequal.Equal of the N
// Decode<N> returns and *v, reflect.DeepEqual as #4319's ruling has it, a
// nil and an empty slice unequal, but for a float compared by its bits with
// every NaN one, so a NaN equals a NaN and -0 differs from 0; it is not the
// round trip's same. It differs from a fast golden's differential
// (checkEntry) in that v comes from codec.Decode under k's bound options and
// codec.WithURI, where checkEntry calls codec.Decode with no option, as
// codegen's doc "# The Emitter seam" states the entry's agreement. A punt is
// checked to come with the zero N, by isZero, as that section requires; that
// its error wraps errors.ErrUnsupported "and nothing else" is not checked.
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

// isZero reports whether v, an N boxed as an any, is N's zero value, which
// deepequal.Equal reports it equal to, so a float -0 is not the zero 0; an
// N that is an interface type boxes its zero value as nil.
func isZero(v any) bool {
	rv := reflect.ValueOf(v)
	return !rv.IsValid() || deepequal.Equal(v, reflect.Zero(rv.Type()).Interface())
}

// documentShape returns the [Shape] of the top-level element declaration of
// schema the document element of data, the instance named uri, names.
func documentShape(schema *xsd.Schema, data []byte, uri string) (string, error) {
	name := DocumentElement(data, uri)
	decl, ok := schema.Element(name)
	if !ok {
		return "", fmt.Errorf("assess: instance %s: no top-level element declaration of %s", uri, name)
	}
	return Shape(schema, decl)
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
	for b := t; b != nil; {
		if b.Name().Space == xsd.XMLSchemaNS {
			return "simple type, atomic, from xs:" + b.Name().Local, nil
		}
		next, err := b.Base(schema)
		if err != nil {
			return "", fmt.Errorf("reading the {base type definition} of %s: %w", b.Name(), err)
		}
		b = next
	}
	return "simple type, atomic, from no XSD-namespace type", nil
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
