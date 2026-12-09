package parser

import (
	"fmt"
	"slices"

	"github.com/kud360/goxsd8/icpath"
	"github.com/kud360/goxsd8/internal/nearname"
	"github.com/kud360/goxsd8/xsd"
	"github.com/kud360/goxsd8/xsderr"
)

// This file maps the XPath Expression property record (§3.13.1, id="x") and the
// two component families built on top of it: Identity-Constraint Definitions
// (§3.11.2, whose <selector>/<field> xpath attributes reuse the record verbatim)
// and Assertions (§3.13.2's <assert> on a complex type, Datatypes §4.3.13.2's
// <assertion> facet on a simple-type restriction — two different host elements,
// two different component targets, one construction algorithm).

// buildXPathExpression maps an XPath-bearing host element — <selector>, <field>,
// <assert>, or <assertion> — and the name of its expression attribute ("xpath"
// or "test") to an XPath Expression property record (§3.13.2):
//
//   - {expression} is the attribute's actual value, held verbatim.
//   - {namespace bindings} is one Namespace Binding per PREFIXED in-scope
//     namespace of the host element (§3.13.1 id="nb": {prefix} is a Required
//     xs:NCName, so the default-namespace entry cannot be one of them; it feeds
//     {default namespace} instead).
//   - {default namespace} follows the two-level xpathDefaultNamespace chain,
//     see xpathDefaultNamespace.
//   - {base URI} is the host element's [[base URI]] — genuinely served here,
//     xml:base and all, by the base URI ReadDocument composed for that element.
//
// An absent expression attribute yields an empty {expression}, the same record
// a present exprAttr="" yields. There is no rejectable state at this layer
// (xsd.NewXPathExpression's own doc), so there is no error to return. The
// <selector>/<field> caller, constructIdentityConstraint, rejects an absent
// xpath BEFORE calling this (requiredXPath), so the empty record it charges
// under c-selector-xpath or c-fields-xpaths clause 1 is always one a present
// xpath="" wrote. An absent test on <assert> or <assertion> is read as "" and
// not validated.
func (p *producer) buildXPathExpression(hostElem *Element, exprAttr string) xsd.XPathExpression {
	expr, _ := hostElem.Attr(exprAttr)
	baseURI := hostElem.baseURI
	return xsd.NewXPathExpression(expr, inScopeBindings(hostElem), p.xpathDefaultNamespace(hostElem), &baseURI)
}

// xpathDefaultNamespace computes an XPath Expression's {default namespace}
// (§3.13.2): let D be the xpathDefaultNamespace of the host element if present,
// else that of the <schema> ancestor, else ##local (<schema>'s own default,
// §3.17.2). Then ##local is absent (nil), ##defaultNamespace is the default
// namespace in scope at the host element, ##targetNamespace is the document's
// EFFECTIVE target namespace, p.target, and any other value is a literal
// xs:anyURI taken as-is. A chameleon-<include>d document therefore reads the
// includer's namespace (§F.1 adds it to the coerced <schema>), and ·absent· holds
// only where p.target is "" — the sentinel for no target namespace, which a
// literal targetNamespace="" also arrives as (checkNoSelfImport).
//
// The ##defaultNamespace case follows clause 1 exactly: the [[namespace name]]
// of the host element's in-scope-namespaces entry whose [[prefix]] is absent
// (clause 1.1), and ·absent· when there is no such entry (clause 1.2). A
// declared default namespace always has a non-empty namespace name, and
// xmlns="" undeclares one (Namespaces in XML 1.1), so an empty lookupPrefix("")
// result means exactly "no absent-prefix entry in scope" — both clause 1.2
// shapes — and yields nil, never a present "".
func (p *producer) xpathDefaultNamespace(hostElem *Element) *string {
	d, ok := hostElem.Attr("xpathDefaultNamespace")
	if !ok {
		d, ok = p.schemaElem.Attr("xpathDefaultNamespace")
	}
	if !ok {
		d = "##local"
	}
	switch d {
	case "##local":
		return nil
	case "##defaultNamespace":
		// ok is no signal here: the empty prefix always resolves (scope.lookup).
		// An empty URI is clause 1.2 — no default namespace bound, so ·absent·.
		uri, _ := hostElem.lookupPrefix("")
		if uri == "" {
			return nil
		}
		return &uri
	case "##targetNamespace":
		if p.target == "" {
			return nil
		}
		target := p.target
		return &target
	default:
		return &d
	}
}

// identityConstraintsOf maps the <unique>/<key>/<keyref> children of an
// <element> to its {identity-constraint definitions} in document order
// (§3.3.2.1, dcl.elt.common — the mapping is shared by global and local element
// declarations). An <element> with no such child yields nil.
func (p *producer) identityConstraintsOf(hostElem *Element) ([]xsd.IdentityConstraint, error) {
	var constraints []xsd.IdentityConstraint
	for _, child := range hostElem.Children() {
		el, ok := child.(*Element)
		if !ok || el.Name().Space() != xsd.XMLSchemaNS {
			continue
		}
		category, ok := identityConstraintCategoryOf(el.Name().Local())
		if !ok {
			continue
		}
		ic, err := p.produceIdentityConstraint(el, category)
		if err != nil {
			return nil, err
		}
		constraints = append(constraints, ic)
	}
	return constraints, nil
}

// produceIdentityConstraint maps one <unique>/<key>/<keyref> element to the
// Identity-Constraint Definition it contributes to its host <element>'s
// {identity-constraint definitions}, over the two forms §3.11.2's XML Mapping
// Summary distinguishes. category comes from the element's local name.
//
// It enforces src-identity-constraint clause 1 (§3.11.3, "one of ref or name is
// present, but not both") here, at the fork, since it is what decides the form;
// the form-specific clauses live with their form (2 and 3 in
// constructIdentityConstraint, 4 and 5 in referencedIdentityConstraint).
//
// The element's OWN children, and its <selector>'s and <field>s', are ordered
// against xs:keybase ahead of the fork (checkIdentityConstraintChildOrder,
// #1786), so every src-identity-constraint clause over either form stands behind
// that walk — the run order checkS4SChildOrder's doc records for every src-*
// charge (#1246).
//
//   - The name= form DEFINES a component. It is built (once per expanded name)
//     and registered as one of the schema's {identity-constraint definitions}
//     (§3.17.1) HERE, at the definition's own document-order position — never at
//     a demand-driven build site, so the registered order stays document order
//     (STYLE D2), exactly as buildComplexType leaves AddType to run.
//   - The ref= form defines NOTHING: "the corresponding schema component is the
//     identity-constraint definition ·resolved· to by the ·actual value· of the
//     ref [[attribute]]". It contributes that existing component and is
//     deliberately NOT registered — a second registration under the same name
//     would fabricate a sch-props-correct (§3.17.6.1) clause 2 collision against
//     the very definition it reuses.
//
// The name's LEXICAL rejection — a value that is not an xs:NCName, which §3.11.2
// types it as on all three elements — is declarationName's, charged
// cvc-datatype-valid and shared with every other declaration-name path. It runs
// AFTER clause 1's fork, which decides the form from the attribute's PRESENCE
// and not its value, and so leaves the ref= arm untouched. The EMPTY name is
// xsd.NewIdentityConstraint's, charged c-props-correct clause 1 (§3.11.6.1)
// against §3.11.1's Required {name} — the same split topLevelName draws (#675).
func (p *producer) produceIdentityConstraint(el *Element, category xsd.IdentityConstraintCategory) (xsd.IdentityConstraint, error) {
	if err := checkIdentityConstraintChildOrder(el); err != nil {
		return xsd.IdentityConstraint{}, err
	}
	_, hasName := el.Attr("name")
	if _, hasRef := el.Attr("ref"); hasRef == hasName {
		return xsd.IdentityConstraint{}, xsderr.New(ruleSrcIdentityConstraint, el.Loc(),
			"<%s> must carry exactly one of name or ref, but src-identity-constraint clause 1 permits one and not both", el.Name().Local())
	}
	if !hasName {
		return p.referencedIdentityConstraint(el, category)
	}
	qname, err := declarationName(el, p.target)
	if err != nil {
		return xsd.IdentityConstraint{}, err
	}
	ic, err := p.buildIdentityConstraint(qname, el, category)
	if err != nil {
		return xsd.IdentityConstraint{}, err
	}
	p.builder.AddIdentityConstraint(ic)
	return ic, nil
}

// referencedIdentityConstraint maps the ref= form of <unique>/<key>/<keyref> to
// the definition it names (§3.11.2's "reuse it directly via the ref attribute"),
// enforcing the two src-identity-constraint (§3.11.3) clauses that govern the
// form:
//
//   - clause 4, "if ref is present, then only id and <annotation> are allowed to
//     appear together with ref": every other schema-vocabulary attribute (refer
//     above all; name is already gone via clause 1) and every child element other
//     than <annotation> is rejected. Attributes from foreign namespaces are left
//     alone — the schema for schema documents admits them on every element, so
//     they are not "appearing together with ref" in the sense clause 4 restricts.
//   - clause 5, "the {identity-constraint category} of the identity-constraint
//     definition ·resolved· to by the ·actual value· of the ref attribute matches
//     the name of the element information item": EXACT category equality, since
//     category is a bijection with the element's local name. This is emphatically
//     not refer='s cross-category link (§3.11.1: a keyref's {referenced key} is a
//     key or unique) — a <keyref ref="…"> demands a keyref.
//
// A ref that names no definition of the assembly is charged src-resolve clause
// 1.7 (§3.17.6.2), positioned at the referring element's ref attribute and
// naming the nearest definition of the referring element's own category, the
// one clause 5 would admit (identityConstraintHint). Clause 5 is decided
// against the pre-scan index BEFORE the target is built, so a reference that is
// both miscategorized and names a malformed definition reports its own local
// violation rather than the target's (one deterministic first failure, STYLE D1).
func (p *producer) referencedIdentityConstraint(el *Element, category xsd.IdentityConstraintCategory) (xsd.IdentityConstraint, error) {
	local := el.Name().Local()
	if err := checkIdentityConstraintRefBare(el, local); err != nil {
		return xsd.IdentityConstraint{}, err
	}
	ref, _ := el.attr("ref") // present: the caller took this arm on !hasName
	qn, err := p.resolveQName(el, ref.Value(), ref)
	if err != nil {
		return xsd.IdentityConstraint{}, err
	}
	src, ok := p.symbols.identityConstraints[qn]
	if !ok {
		return xsd.IdentityConstraint{}, xsderr.New(ruleSrcResolve, ref.Loc(),
			"<%s ref=%q> resolves to no identity-constraint definition in the schema, but src-resolve clause 1.7 requires one%s", local, qn.Display(), p.symbols.identityConstraintHint(qn, category))
	}
	if src.category != category {
		return xsd.IdentityConstraint{}, xsderr.New(ruleSrcIdentityConstraint, el.Loc(),
			"<%s ref=%q> names a definition whose {identity-constraint category} is %s, but src-identity-constraint clause 5 requires it to match the referring element's name", local, qn.Display(), src.category)
	}
	return src.owner.buildIdentityConstraint(qn, src.elem, src.category)
}

// identityConstraintHint is the clause referencedIdentityConstraint's src-resolve
// charge appends for missing: the nearest definition in identityConstraintOrder
// whose category is the referring element's, quoted as the charge quotes missing
// (internal/nearname owns the rule).
func (s *symbols) identityConstraintHint(missing xsd.QName, category xsd.IdentityConstraintCategory) string {
	var names []nearname.Name
	for _, n := range s.identityConstraintOrder {
		if s.identityConstraints[n].category == category {
			names = append(names, nearname.Name(n))
		}
	}
	return nearname.Hint(nearname.Name(missing), names, func(n nearname.Name) string { return fmt.Sprintf("%q", xsd.QName(n).Display()) })
}

// checkIdentityConstraintChildOrder orders the children of one
// <unique>/<key>/<keyref> against s4sKeybase, then the children of each
// <selector> and <field> among them against s4sSelector and s4sField, in
// document order (checkS4SChildOrder, #1786). The model is the same for the
// name= and the ref= form.
func checkIdentityConstraintChildOrder(el *Element) error {
	if err := checkS4SChildOrder(el, s4sKeybase); err != nil {
		return err
	}
	for _, child := range el.Children() {
		c, ok := child.(*Element)
		if !ok || c.Name().Space() != xsd.XMLSchemaNS {
			continue
		}
		var m s4sModel
		switch c.Name().Local() {
		case "selector":
			m = s4sSelector
		case "field":
			m = s4sField
		default:
			continue // <annotation>, the one other name s4sKeybase admits
		}
		if err := checkS4SChildOrder(c, m); err != nil {
			return err
		}
	}
	return nil
}

// checkIdentityConstraintRefBare enforces src-identity-constraint clause 4
// (§3.11.3) on the ref= form of local: only id may accompany the ref attribute,
// and only <annotation> may appear among the children. Attributes are checked
// before children, each in source order, so the first reported violation is
// deterministic (STYLE D1).
func checkIdentityConstraintRefBare(el *Element, local string) error {
	for _, a := range el.attrs {
		if a.Name().Space() != "" {
			continue // a foreign-namespace attribute is outside clause 4's vocabulary
		}
		switch a.Name().Local() {
		case "ref", "id":
		default:
			return xsderr.New(ruleSrcIdentityConstraint, el.Loc(),
				"<%s ref=…> also carries %s, but src-identity-constraint clause 4 allows only id and <annotation> together with ref", local, a.Name().Local())
		}
	}
	for _, child := range el.Children() {
		c, ok := child.(*Element)
		if !ok || isXSD(c, "annotation") {
			continue
		}
		return xsderr.New(ruleSrcIdentityConstraint, c.Loc(),
			"<%s ref=…> has a <%s> child, but src-identity-constraint clause 4 allows only id and <annotation> together with ref", local, c.Name().Local())
	}
	return nil
}

// buildIdentityConstraint returns the component the name= form declared by el
// maps to, building it at most once per expanded name. The memo is what makes a
// <key ref="…"> contribute the VERY component its definition contributed rather
// than a rebuilt twin, as §3.11.2's mapping summary requires; it needs no
// on-stack sentinel, since constructing a definition never reaches another one
// (see symbols.builtIC).
//
// It registers nothing with the builder: the schema's {identity-constraint
// definitions} is populated at the definition's own document-order position by
// produceIdentityConstraint, not here, where a forward reference may have pulled
// the build early.
//
// A SECOND definition of an already-built name takes the memo hit rather than
// being mapped itself, exactly as buildComplexType's does. That is a deliberate
// consequence, not an oversight: such a document is invalid either way, and the
// duplicate registration it still performs is what reports it — as
// sch-props-correct (§3.17.6.1) clause 2 rather than as whatever the second
// declaration's own body would have been charged.
func (p *producer) buildIdentityConstraint(name xsd.QName, el *Element, category xsd.IdentityConstraintCategory) (xsd.IdentityConstraint, error) {
	if ic, done := p.symbols.builtIC[name]; done {
		return ic, nil
	}
	ic, err := p.constructIdentityConstraint(name, el, category)
	if err != nil {
		return xsd.IdentityConstraint{}, err
	}
	p.symbols.builtIC[name] = ic
	return ic, nil
}

// constructIdentityConstraint maps the name= form of one <unique>/<key>/<keyref>
// element to an Identity-Constraint Definition (§3.11.2, declare-key). name is
// bundled with the declaring document's effective target namespace (§3.11.2: an
// identity constraint is always named in the target namespace).
//
// It enforces the two src-identity-constraint (§3.11.3) clauses that govern the
// definition form: 2 (a <selector> child is present) and 3 (a <keyref> carries a
// refer attribute). It does NOT memoize — that bookkeeping lives in
// buildIdentityConstraint.
//
// It orders el's children (checkIdentityConstraintChildOrder) ahead of both
// clauses, although produceIdentityConstraint already has on the path through
// el's own position. A ref= written EARLIER in document order builds el through
// referencedIdentityConstraint before that position is reached, and this walk
// is what keeps clauses 2 and 3 and the XPath charges below behind the grammar
// fault on that path too (#1246). The direct path walks el twice; the memo
// bounds the second walk to one per definition.
//
// It also charges c-selector-xpath (§3.11.6.2) and c-fields-xpaths (§3.11.6.3)
// over each XPath Expression record as it is built, which is the one altitude
// holding the offending <selector>/<field> element's own Loc — xsd's constructor
// carries the <unique>/<key>/<keyref>'s (STYLE E3) — and the altitude the twin
// SCC over an XPath Expression record, ta-props-correct, is charged at
// (produce_typetable.go). icpath charges only the shapes that fail clause 1, or
// clause 2 whichever of its two arms the author wrote under, and is nil for
// everything else (icpath.SelectorViolation), so a conforming schema is never
// rejected here for a path icpath cannot read; such a path is declined at
// validate time instead. A <selector>/<field> with no xpath attribute at all
// never reaches icpath: requiredXPath rejects it first, as a grammar fault and
// not under either SCC.
//
// A consumer assembling components directly through xsd.NewIdentityConstraint
// gets no charge, which is this rule family's existing norm — xsd.NewTypeAlternative
// does not charge ta-props-correct clause 2 either — and not a new hole.
func (p *producer) constructIdentityConstraint(name xsd.QName, el *Element, category xsd.IdentityConstraintCategory) (xsd.IdentityConstraint, error) {
	if err := checkIdentityConstraintChildOrder(el); err != nil {
		return xsd.IdentityConstraint{}, err
	}
	local := el.Name().Local()
	selectorEl := childElement(el, xsd.XMLSchemaNS, "selector")
	if selectorEl == nil {
		return xsd.IdentityConstraint{}, xsderr.New(ruleSrcIdentityConstraint, el.Loc(),
			"<%s> has no <selector> child, but src-identity-constraint clause 2 requires one when name is present", local)
	}
	if err := requiredXPath(selectorEl); err != nil {
		return xsd.IdentityConstraint{}, err
	}
	selector := p.buildXPathExpression(selectorEl, "xpath")
	if err := icpath.SelectorViolation(selectorEl.Loc(), selector); err != nil {
		return xsd.IdentityConstraint{}, err
	}

	// {fields} in document order; an empty sequence is rejected by
	// NewIdentityConstraint (c-props-correct clause 1), not pre-checked here.
	// c-fields-xpaths quantifies over the members one at a time ("For each member
	// of the {fields}"), so each is charged as it is mapped and the first
	// violation in document order is the one reported (STYLE D1).
	var fields []xsd.XPathExpression
	for _, child := range el.Children() {
		fieldEl, ok := child.(*Element)
		if !ok || !isXSD(fieldEl, "field") {
			continue
		}
		if err := requiredXPath(fieldEl); err != nil {
			return xsd.IdentityConstraint{}, err
		}
		field := p.buildXPathExpression(fieldEl, "xpath")
		if err := icpath.FieldViolation(fieldEl.Loc(), field); err != nil {
			return xsd.IdentityConstraint{}, err
		}
		fields = append(fields, field)
	}

	var referencedKey *xsd.IdentityConstraintRef
	if category == xsd.IdentityConstraintKeyref {
		refer, ok := el.attr("refer")
		if !ok {
			return xsd.IdentityConstraint{}, xsderr.New(ruleSrcIdentityConstraint, el.Loc(),
				"<keyref> has no refer attribute, but src-identity-constraint clause 3 requires one when name is present")
		}
		// Only the QName and refer='s position are retained: the link to the
		// referenced definition is a finalize-phase resolution (src-resolve clause
		// 1.7), never made here.
		qn, err := p.resolveQName(el, refer.Value(), refer)
		if err != nil {
			return xsd.IdentityConstraint{}, err
		}
		referencedKey = &xsd.IdentityConstraintRef{Name: qn, Loc: refer.Loc()}
	}
	return xsd.NewIdentityConstraint(el.Loc(), name, category, selector, fields, referencedKey)
}

// requiredXPath rejects a <selector> or <field> that carries no xpath attribute.
// xs:selector (xmlschema11-1.md:5599) and xs:field (:5624) each declare xpath
// use="required", and c-selector-xpath and c-fields-xpaths govern only an
// {expression} the attribute wrote. A missing required attribute is therefore a
// grammar fault with no dedicated Schema Representation Constraint, reported as
// a plain error, as parse.go reports a directive with no schemaLocation. The
// production name is the element name.
func requiredXPath(el *Element) error {
	if _, ok := el.Attr("xpath"); ok {
		return nil
	}
	return fmt.Errorf("parser: <%s> at %s has no xpath attribute, which the schema for schema documents requires: xs:%s declares it use=\"required\"", el.Name().Local(), el.Loc(), el.Name().Local())
}

// identityConstraintCategoryOf maps an identity-constraint element's local name
// to its {identity-constraint category} (§3.11.2: "one of key, keyref or unique,
// depending on the item"). ok is false for any other name.
func identityConstraintCategoryOf(local string) (xsd.IdentityConstraintCategory, bool) {
	switch local {
	case "unique":
		return xsd.IdentityConstraintUnique, true
	case "key":
		return xsd.IdentityConstraintKey, true
	case "keyref":
		return xsd.IdentityConstraintKeyref, true
	}
	return 0, false
}

// assertionsWithBase is the whole of a complex type's {assertions} (§3.4.2.1,
// dcl.ctd.common): clause 1's members drawn from the {base type definition}'s
// own {assertions}, followed by clause 2's own — the sequence order the spec
// states, and the order derivation-ok-restriction clause 5 / cos-ct-extends
// clause 1.7 read as "B.{assertions} is a prefix of T.{assertions}".
//
// The fold is INDEPENDENT of {derivation method} and of the XML alternant
// chosen: §3.4.2.1's Note says outright that the base's assertions are always
// there "no matter which alternatives are chosen … <simpleContent> or
// <complexContent>, <restriction> or <extension>". Hence one helper for every
// call site, never a branch.
//
// A simple {base type definition} contributes nothing: a Simple Type Definition
// has no {assertions} property at all (its assertions live in the §4.3.13
// assertions FACET, which is not this property and is not inherited by the
// complex type deriving from it). A named complex base whose content model is
// still being built contributes the {assertions} its complexContentPending entry
// holds, which are already final (see pendingBase).
func assertionsWithBase(base resolvedBase, own []xsd.Assertion) []xsd.Assertion {
	switch b := base.(type) {
	case pendingBase:
		return append(slices.Clip(b.assertions), own...) // clipped: never extends the memo's backing array
	case finishedBase:
		ct, ok := b.def.(xsd.ComplexType)
		if !ok {
			return own
		}
		return append(ct.Assertions(), own...) // Assertions() is a fresh copy, safe to extend
	}
	panic("parser: assertionsWithBase: non-exhaustive resolvedBase switch")
}

// assertionsOf maps the <assert> children of a <complexType> or of its
// <complexContent>/<simpleContent> derivation alternant to Assertions in
// document order (§3.4.2.1, dcl.ctd.common clause 2). Clause 1's base-type
// members are prepended by assertionsWithBase, the caller that holds the
// resolved base.
//
// An Assertion has no rejectable state (its {test} is an opaque XPath Expression
// record), so there is nothing to return an error for.
func (p *producer) assertionsOf(parent *Element) []xsd.Assertion {
	var assertions []xsd.Assertion
	for _, child := range parent.Children() {
		el, ok := child.(*Element)
		if !ok || !isXSD(el, "assert") {
			continue
		}
		assertions = append(assertions, xsd.NewAssertion(p.buildXPathExpression(el, "test")))
	}
	return assertions
}
