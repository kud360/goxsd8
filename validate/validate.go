package validate

import (
	"fmt"
	"log/slog"
	"slices"
	"strconv"
	"time"

	"github.com/kud360/goxsd8/value"
	"github.com/kud360/goxsd8/xpath"
	"github.com/kud360/goxsd8/xsd"
	"github.com/kud360/goxsd8/xsderr"
)

// Option configures [New]. The zero set of options is a complete, usable
// configuration: options only replace defaults, never combine into an
// invalid one.
type Option func(*config)

// config is the resolved [New] configuration. Every field is non-nil from
// construction onward, since each Option installs a usable replacement.
type config struct {
	log *slog.Logger
}

// newConfig applies opts over the defaults: nothing is logged.
func newConfig(opts []Option) config {
	cfg := config{log: slog.New(slog.DiscardHandler)}
	for _, opt := range opts {
		opt(&cfg)
	}
	return cfg
}

// WithLogger sets the logger the validator reports assessment progress on,
// at debug level, under the "validate" group [New] installs. A
// nil logger selects the silent default ([slog.DiscardHandler]), so
// assessment is quiet unless a logger is asked for.
func WithLogger(l *slog.Logger) Option {
	if l == nil {
		l = slog.New(slog.DiscardHandler)
	}
	return func(c *config) { c.log = l }
}

// Validator assesses instance documents against one compiled schema.
//
// It is immutable and reusable by layout, not by promise: it holds the
// schema, the backend and the logger and nothing else — no cache of a
// governing mapping, no compiled facets (package value recomputes both by
// design) — and every piece of walk state lives in a struct
// [Validator.Assess] creates and drops, so a second assessment cannot
// observe the first one's state.
type Validator struct {
	schema  *xsd.Schema
	backend value.Backend
	log     *slog.Logger
}

// New returns a [Validator] assessing instances against schema, reading
// instance lexicals in backend's value space. It takes the one finalized
// [xsd.Schema] parser.Parse assembles — the §3.17.1 Schema component is
// already multi-namespace-capable, so there is no separate schema-set type.
//
// backend MUST be the backend schema was compiled with. Its facets were
// checked in the value space [xsd.SchemaBuilder.FinalizeWith] installed at
// assembly, so assessing with a different one parses instance lexicals in a
// space no facet on the schema was ever checked against: a bound facet
// admitting a value the instance mapping cannot represent, or representing
// it differently, turns into a rejection of a document the schema admits.
// Nothing here can detect that — the schema does not carry the capability —
// so it is the caller's to honor. parser.Parse's own backend option is the
// one to pass.
//
// A nil backend panics, on [value.NewValueSpace]'s and parser.WithBackend's
// grounds: it is a caller bug, not a validity verdict about any document,
// and a parameter cannot be forgotten the way an option can. There is no
// default — installing one would either assess a schema compiled elsewhere
// under the wrong value space with no error, or make "a Validator that
// charges no datatype violation" a representable state whose empty [Result]
// is indistinguishable from a valid document.
//
// It returns an error on exactly one condition, a nil schema, and that
// error is a plain one rather than an [xsderr.Error]: a missing schema is a
// caller's unchecked [xsd.SchemaBuilder.Finalize] result, not a validity
// verdict about any document.
func New(schema *xsd.Schema, backend value.Backend, opts ...Option) (*Validator, error) {
	if backend == nil {
		panic("validate: New: nil value.Backend")
	}
	if schema == nil {
		return nil, fmt.Errorf("validate: New: nil *xsd.Schema")
	}
	cfg := newConfig(opts)
	return &Validator{schema: schema, backend: backend, log: cfg.log.WithGroup("validate")}, nil
}

// SchemaView is the read-only view of the compiled schema a source adapter
// reads to build the infoset it hands [Validator.Assess]: a root
// element declaration resolved by expanded name, the top-level declarations
// to choose one from when the source names a root by local name alone, a
// declaration's {type definition} resolved to its component, and the
// declarations and wildcards a complex type's content model contains, against
// which an adapter whose source need spell no namespace classifies a child by
// local name, or names one only a wildcard admits. It carries too the content
// model of a complex type as the cvc-accept walk that ·attributes· a child
// (ContentMatcher), and what key-p-inherited reads, from which
// [Validator.HandedDown] composes the [inherited attributes]: a top-level
// attribute declaration resolved by expanded name (Attribute), an attribute
// use's {inheritable} (ResolvedInheritable), whether an attribute wildcard
// admits a name (AllowsAttributeWildcardName), and the ·effective value
// constraint· of an attribute use (EffectiveValueConstraint).
//
// Each method is the [xsd.Schema] method of the same name and answers on its
// terms.
type SchemaView interface {
	xsd.ElementResolver
	xsd.AttributeResolver
	Elements() []xsd.ElementDeclaration
	ResolvedType(ref xsd.TypeDefinitionOrRef) (xsd.TypeDefinition, bool)
	ContainedElementDeclarations(within xsd.ComplexType) []xsd.ElementDeclaration
	ContainedWildcards(within xsd.ComplexType) []xsd.Wildcard
	ContentMatcher(t xsd.ComplexType) (*xsd.Matcher, bool)
	ResolvedInheritable(u xsd.AttributeUse) bool
	AllowsAttributeWildcardName(w xsd.Wildcard, name xsd.QName) bool
	EffectiveValueConstraint(u xsd.AttributeUse) (xsd.ValueConstraint, bool)
}

var _ SchemaView = (*xsd.Schema)(nil)

// Schema returns the [SchemaView] of the compiled schema v assesses against.
// The walk reads the *xsd.Schema itself and not this narrowing. A schema read
// a source adapter newly makes widens SchemaView, so an adapter reads the
// schema through this view alone.
func (v *Validator) Schema() SchemaView { return v.schema }

// Result is the outcome of one [Validator.Assess] call. Read it through
// [Result.Standing], the acceptance test, and not through an empty
// [Result.Violations].
//
// A report of both lists — an HTTP 422 body, a CI report, a log — is two
// loops, one per list, whose entries stay distinguishable as a charge or a
// check not performed. Each entry gives a rule, an instance location and a
// message, reached two ways: a violation's [xsderr.Error] carries them as the
// FIELDS Rule, Loc and Msg, and an [Unevaluated] answers them through the
// METHODS [Unevaluated.Rule], [Unevaluated.Loc] and [Unevaluated.Msg]. No
// exported type covers both, and an Unevaluated is not an error: its doc says
// why. The correspondence is of types, not of meaning: xsderr.Error's Err has no
// counterpart, and [Unevaluated.Rule] says when it is not a chargeable rule.
// ExampleResult runs the two loops.
type Result struct {
	violations  []*xsderr.Error
	unevaluated []Unevaluated
	err         error
	// now is the current dateTime of the assessment episode's XPath
	// dynamic context (xpath20.md §2.1.2), at which every {test} the walk
	// evaluates, of either kind, is decided; the package doc's "Assessment
	// semantics designed in from the start" section states when it is
	// read. It is the zero time exactly on a Result no [Validator.Assess]
	// call returned.
	now time.Time
}

// Violations returns the violations the assessment charged, in the order the
// walk charged them, which is not document order: each check is charged when
// the walk settles it. The walk reaches elements in document order and, at
// each, charges the element's own checks first, then its attributes', then its
// [[children]]'s. A check that reads the element's [[attributes]] or its
// [[children]] as a whole, or its value, is settled only once those are
// exhausted, so it follows every charge on them and sits at the element's own
// location. Among such checks are a required attribute's absence
// (cvc-complex-type clause 3), a ·defaulted attribute·'s {lexical form}
// (cvc-complex-type clause 4), the {content type} ending short
// (cvc-complex-content), the element's value (cvc-complex-type clause 1.2,
// cvc-type clause 3.1.3), a fixed {value constraint} (cvc-elt clause 5.2.2) and
// the {assertions} (cvc-assertion). A cvc-identity-constraint charge sits at a
// target or field node and follows the whole subtree of the element whose
// declaration carries the constraint. cvc-id charges follow the whole walk, in
// the order each id first appeared. The order is deterministic for a given
// schema, backend and instance.
//
// The first violation is therefore not necessarily the earliest in the
// document: a consumer wanting document order sorts the list itself.
//
// The slice is copied; each *xsderr.Error is r's own, so writing through one
// writes r's. No violation yields nil.
//
// An empty slice is not acceptance: [Result.Standing] is the acceptance test.
// [Result] says how a report reads these beside [Result.Unevaluated].
func (r *Result) Violations() []*xsderr.Error {
	if len(r.violations) == 0 {
		return nil
	}
	return append([]*xsderr.Error(nil), r.violations...)
}

// Unevaluated is one check the assessment REACHED and did not perform: the
// spec rule that check answers to, the instance location it was reached at,
// and what was skipped. It is produced by the assessment alone, the way a
// [Result] is, so its fields are unexported and it has no exported
// constructor.
//
// It is not a violation and deliberately does NOT satisfy error: it has no
// Error method, and must not grow one. A value that decides nothing about a
// document must not be an error, or a consumer can errors.Is it, join it into a
// violation list, or append it to the violations of a Result and turn a
// skipped check into a false reject.
//
// Every site is reached by the walk, one record per withheld check at the item
// it withheld a verdict on:
//
//   - assertions: each {assertions} member of a complex ·governing type
//     definition· left unevaluated (cvc-assertion), and the first
//     assertions-facet {test} the value pipeline declined in place of the
//     String Valid decline it causes (cvc-assertions-valid);
//   - the ·governing type definition·: each withheld one, not one per
//     alternative the {type table} scan never tried — a {test} outside the
//     §3.12.6 subset (key-cta-ta-select), a selected {type definition} that
//     is nil (cvc-elt clause 1, §5.3), and an undecided ·override· of the
//     ·selected type definition· (cvc-elt clause 4) or of a ·locally declared
//     type· (key-sva (§3.3.4.6) clause 1.2);
//   - content: String Valid (§3.16.4) over an element's ·initial value·
//     (cvc-type clause 3.1.3, cvc-complex-type clause 1.2), a fixed {value
//     constraint} comparison (cvc-elt clause 5.2.2.2.2), and, where
//     xsd.Schema.ContentMatcher does not decide an element's {content type},
//     each element [[child]] left unmatched, or the element itself where it has
//     none (cvc-complex-content);
//   - attributes: cvc-attribute clauses 3, 4 and 5, cvc-au, and a ·defaulted
//     attribute·'s {lexical form} (cvc-complex-type clause 4);
//   - the ID/IDREF table: each item that could have been in the
//     ·eligible item set· and could not be read (cvc-id clause 1), an element
//     whose ·governing type definition· was withheld among them;
//   - identity constraints: a path outside the subset, a field node with
//     no readable value, and an undecided ·key-sequence· comparison
//     (cvc-identity-constraint clauses 3 and 4).
//
// Where [xpath.CompileAssertionTest] or [xpath.CompileCTATest] declined a
// {test} — the cvc-assertion entry for an {assertions} member, the
// key-cta-ta-select entry for a Type Alternative — Msg carries the
// [xpath.Decline]'s reason after "declined it because". A cvc-assertions-valid
// entry carries the decline's message [value.IsAssertionDeclined] states. No
// exported field or method carries that cause, and [Unevaluated.Rule] does not
// tell a declined cvc-assertion {test} from one whose data model input was
// missing. Msg is for people, and a caller must not parse it.
//
// An empty Unevaluated claims that the walk performed every check it reached.
// The walk records nothing for an attribute use whose {attribute declaration}
// does not resolve, and no *xsd.Schema carries one: Finalize charges src-resolve
// on a dangling <attribute ref>, and the zero Schema holds no attribute use.
type Unevaluated struct {
	// The sites the doc above lists are recorded from cvcassertion.go
	// (assertions), assess.go and cta.go (the governing type definition),
	// cvccomplexcontent.go (content), cvcattribute.go (attributes), cvcid.go
	// (the ID/IDREF table) and cvcidentityconstraint.go (identity constraints).
	rule xsderr.Rule
	loc  xsderr.Loc
	msg  string
}

// newUnevaluated builds one record, mirroring [xsderr.New]'s shape so a site
// that charges and a site that declines are written the same way.
func newUnevaluated(rule xsderr.Rule, loc xsderr.Loc, format string, args ...any) Unevaluated {
	return Unevaluated{rule: rule, loc: loc, msg: fmt.Sprintf(format, args...)}
}

// Rule returns the spec rule the check answers to. For a check whose failure is
// a charge, that is the ID it would have been charged under — cvc-assertion,
// cvc-assertions-valid and each content site's cvc-type, cvc-complex-type,
// cvc-elt or cvc-complex-content all are, the clause going in [Unevaluated.Msg].
// It is NOT always a chargeable rule: §3.12.4 gives conditional type assignment
// no Validation Rule of its own, so a withheld Type Alternative {test} is
// recorded under the [Definition:] anchor key-cta-ta-select, whose
// failure selects no type rather than charging one.
func (u Unevaluated) Rule() xsderr.Rule { return u.rule }

// Loc returns the INSTANCE location the check was reached at: the element for
// a check on an element information item, the attribute for one on an
// attribute information item. The zero Loc means unknown.
func (u Unevaluated) Loc() xsderr.Loc { return u.loc }

// Msg returns the human-readable statement of which check was skipped and on
// which component.
func (u Unevaluated) Msg() string { return u.msg }

// Unevaluated returns r's [Unevaluated] checks in the order the walk records
// them. That is the order [Result.Violations] states for violations, except for
// cvc-id and cvc-identity-constraint records, which fall where the walk reaches
// the check they withhold. A cvc-id record falls at the item the walk could not
// read into the ID/IDREF table, when the walk reads that item: an attribute's,
// a ·defaulted attribute·'s included, on its element's entry, before the
// records on that element's attributes, and an element's own after the records
// on its value and {assertions}. A cvc-identity-constraint record falls on
// entry to the element whose declaration carries the constraint for a
// {selector} or {fields} outside the path subset, where the walk reads a field
// node whose value could not be read, and, for a ·key-sequence· comparison or
// keyref resolution left undecided, once that element's subtree is exhausted.
// So a cvc-id record can precede a record at a later location, and an
// attribute's can precede another record at its own; a cvc-identity-constraint
// record of either of the first two kinds can precede both.
//
// The slice is copied: mutating the result does not affect r. No such check
// yields nil. [Result.Standing] says where they leave the document, and
// [Result] how a report reads them beside [Result.Violations].
func (r *Result) Unevaluated() []Unevaluated {
	if len(r.unevaluated) == 0 {
		return nil
	}
	return append([]Unevaluated(nil), r.unevaluated...)
}

// Err reports the fault in the source that stopped the walk, or nil when
// the walk reached the end of the document. A non-nil Err means the
// assessment is INCOMPLETE, not that the document is invalid: an invalid
// document is reported through [Result.Violations]. Beside no violation, a
// non-nil Err is [Undecided].
func (r *Result) Err() error { return r.err }

// FacetAssertions returns the [value.AssertionEvaluator] r's assessment
// episode handed every [value.ValidateLexical], [value.ValidatingType] and
// [value.ConstraintMatches] call it made: [xpath.FacetAssertions], on whose
// terms each {test} is evaluated, at the one current dateTime the package
// doc's "Assessment semantics designed in from the start" section says
// [Validator.Assess] reads for the episode. Its consumers are codec.Decode,
// whose second read of the document identifies a union's ·active basic
// member· under it ([value.ValidatingType]), so the member it decodes into
// is the one this assessment's identification selected, and codec.Append,
// whose second write of the document it assessed decides each {test} under
// it, as this assessment decided them. Call it when your
// code re-reads a validated value through [value.ValidatingType],
// [value.ValidateLexical] or [value.ConstraintMatches] and must decide each
// {test} as this assessment did.
//
// It returns a non-nil evaluator for a Result Assess returned, whatever its
// [Result.Standing]. A Result that no Assess call returned, such as the zero
// Result, gives nil.
func (r *Result) FacetAssertions() value.AssertionEvaluator {
	if r.now.IsZero() {
		return nil
	}
	return xpath.FacetAssertions(r.now)
}

// Standing is where one returned [Result] leaves its document: [Charged],
// [Undecided] or [NotProvenInvalid], each constant's doc stating its
// condition. They rank by meaning, most severe first in that order, and not
// by numeric value: compare two Standings with a switch over the three
// constants, never with <. The zero value is no arm.
//
// It answers a Result that was returned. An error a source adapter
// (validate/xmlsrc, validate/jsonsrc) returns in its place means no Result
// stands, and so no Standing. A consumer that ranks a source fault above
// Undecided, as the goxsd8 CLI's exit code does, reads [Result.Err] beside
// Standing, and the adapter's returned error before either;
// validate/xmlsrc.Validate's doc gives the test.
type Standing int

const (
	// Charged is a Result whose [Result.Violations] is non-empty, whatever its
	// [Result.Unevaluated] and [Result.Err] hold.
	Charged Standing = iota + 1
	// Undecided is a Result with no violation whose [Result.Unevaluated] is
	// non-empty or whose [Result.Err] is non-nil. It is not a pass, as the
	// package's Contract section details.
	Undecided
	// NotProvenInvalid is a Result with no violation, no unevaluated check and
	// no source fault. It means NOT PROVEN INVALID, not valid: the assessment
	// evaluates neither clause 1.1.2 nor clause 2 of the [validity] property
	// (§3.3.5.1), as the package's Contract section details.
	NotProvenInvalid
)

// String returns the constant's name, such as "Undecided", or "Standing(N)"
// for a value that is no arm, the zero value included.
func (s Standing) String() string {
	switch s {
	case Charged:
		return "Charged"
	case Undecided:
		return "Undecided"
	case NotProvenInvalid:
		return "NotProvenInvalid"
	default:
		return "Standing(" + strconv.Itoa(int(s)) + ")"
	}
}

// Standing returns where r leaves its document, computed from its
// violations, its unevaluated checks and its source fault on every call.
func (r *Result) Standing() Standing {
	if len(r.violations) > 0 {
		return Charged
	}
	if len(r.unevaluated) > 0 || r.err != nil {
		return Undecided
	}
	return NotProvenInvalid
}

// resultMark is a position in a [Result]: how many violations and how many
// [Unevaluated] it held when [Result.mark] took it. [walk.element] reads what
// was recorded since its caller's mark to know whether its element is ·valid·
// in the partial ·PSVI· (cvc-assertion clauses 1.2 and 2.3.1.1), and every
// caller takes that mark BEFORE the element's governance is decided, so a
// cvc-elt clause 4 charge or decline [walk.instanceOverride] records counts as
// the element's own.
type resultMark struct{ violations, unevaluated int }

// mark is r's present position.
func (r *Result) mark() resultMark {
	return resultMark{violations: len(r.violations), unevaluated: len(r.unevaluated)}
}

// violatedSince reports whether r charged a violation after m.
func (r *Result) violatedSince(m resultMark) bool { return len(r.violations) > m.violations }

// recordedSince reports whether r charged a violation or recorded an
// [Unevaluated] after m.
func (r *Result) recordedSince(m resultMark) bool {
	return r.violatedSince(m) || len(r.unevaluated) > m.unevaluated
}

// skipping is m with the records between from and to, two later marks, no
// longer counted as recorded since it: a span about another item that falls
// between m and the reader of m.
func (m resultMark) skipping(from, to resultMark) resultMark {
	return resultMark{
		violations:  m.violations + to.violations - from.violations,
		unevaluated: m.unevaluated + to.unevaluated - from.unevaluated,
	}
}

// causedBy builds the [xsderr.Error] for one violation, carrying cause — the
// verdict of the rule this one DELEGATES to — in both places a consumer looks
// for it, from ONE argument (STYLE D3): appended to the formatted Msg after
// ": ", and set as the wrapped cause so errors.Unwrap, errors.Is and errors.As
// reach the inner *xsderr.Error and the rule ID it carries. A reader holding
// only the rendered string has no chain to walk; a reader holding the error
// should not have to scrape a message for a rule ID; and taking one argument
// is what stops the two from naming different errors.
//
// format therefore stops at the delegating rule's own sentence, which leads
// with its own fact and closes on its own citation (STYLE E5) — the ": " and
// the cause's own rendering are this function's to append. The cause renders
// as [xsderr.CauseText] renders it. A nil cause yields the plain [xsderr.New] result,
// Msg unadorned and Unwrap nil, and reaches here only through [contentCheck.charge]:
// every other non-delegating charge site in the package calls [xsderr.New] itself.
func causedBy(rule xsderr.Rule, loc xsderr.Loc, cause error, format string, args ...any) *xsderr.Error {
	if cause == nil {
		return xsderr.New(rule, loc, format, args...)
	}
	v := xsderr.New(rule, loc, format+": %s", append(slices.Clone(args), xsderr.CauseText(cause))...)
	v.Err = cause
	return v
}
