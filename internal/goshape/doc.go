// Package goshape holds the one code answering the decisions that map an XSD
// component to the shape of the Go declaration codegen emits for it, for
// every library package that must reach the same answer: codegen, which
// renders its declarations from it; codec, which binds and checks a caller's
// T against it; and value/backendtest, which certifies a backend's Emitter
// over every Go type an Atomic's Scalar or Struct gives.
//
// # Contract
//
//	func SubstitutionSum(schema *xsd.Schema, decl xsd.ElementDeclaration) (members []xsd.ElementDeclaration, sum bool)
//	type GoverningType struct{ … }
//	func (g GoverningType) Type() xsd.TypeDefinition
//	func (g GoverningType) Slot() Slot
//	func (g GoverningType) Local() string
//	type Slot interface{ Name() string; Anonymous() string; … }
//	type AlternativeSlot int
//	type DefaultSlot struct{}
//	type DeclaredSlot struct{}
//	func TableSlot(table xsd.TypeTable, index int) (slot Slot, ref xsd.TypeDefinitionOrRef, ok bool)
//	func GoverningTypes(schema *xsd.Schema, decl xsd.ElementDeclaration) (types []GoverningType, errorSlot bool, err error)
//	func MatchedType(types []GoverningType, slot Slot, td xsd.TypeDefinition) (index int, ok bool)
//	func BasicMembers(r xsd.TypeResolver, st *xsd.SimpleType) ([]*xsd.SimpleType, error)
//	func AnyTypeItself(td xsd.TypeDefinition) bool
//	type Hold uint8
//	const Spliced, Flattened, OnceChoice, Occurrence Hold
//	func ParticleHold(schema *xsd.Schema, group xsd.ModelGroup, occurs xsd.Occurs) (Hold, error)
//	func ChoiceRoot(schema *xsd.Schema, t xsd.ComplexType) (bool, error)
//	func Reach(schema *xsd.Schema, group xsd.ModelGroup, visit func(p xsd.Particle, position []int) error) error
//	func ExactlyOnce() xsd.Occurs
//	func BranchOccurs(occurs xsd.Occurs) xsd.Occurs
//	func ModelGroupTerm(schema *xsd.Schema, term xsd.TermOrRef) (xsd.ModelGroup, bool, error)
//	func Nillable(decl xsd.ElementDeclaration) bool
//	func FieldAttributeUses(t xsd.ComplexType) []xsd.AttributeUse
//	func HasAttributeFields(t xsd.ComplexType) bool
//	func Mixed(t xsd.ComplexType) bool
//	type Shape uint8
//	const Bare, Pointer, Slice Shape
//	func ParticleShape(occurs xsd.Occurs, sealed bool) (s Shape, ok bool)
//	func AttributeShape(schema *xsd.Schema, u xsd.AttributeUse, sealed bool) Shape
//	func SuppliedValueConstraint(schema *xsd.Schema, u xsd.AttributeUse) (vc xsd.ValueConstraint, ok bool)
//	const ValueLocal = "value"
//	const ValueShape = Bare
//	type Atomic uint8
//	const AtomicString, AtomicBool, …, AtomicPrecisionDecimal Atomic
//	func (a Atomic) Datatype() (xsd.QName, bool)
//	func (a Atomic) Scalar() (reflect.Type, bool)
//	type DatatypeField struct{ Name string; Type reflect.Type }
//	func (a Atomic) Fields() []DatatypeField
//	func (a Atomic) Struct() (reflect.Type, bool)
//	func NumericalFields() []DatatypeField
//	func PrecisionDecimalTarget() reflect.Type
//	func AtomicType(r xsd.TypeResolver, st *xsd.SimpleType) (a Atomic, ok bool, err error)
//
// The rules are those codegen's package doc states, each in its own section
// ("# Simple types", "# Complex types", "# Substitution groups",
// "# Particles", "# Attributes", "# Element declarations"): those sections
// own them, and this package is their one implementation. ExactlyOnce,
// ModelGroupTerm, TableSlot and MatchedType are the reads those rules are made
// from, exported for the packages that make the same reads around them, codegen
// and codec.
//
// It imports xsd, xsderr and the standard library.
package goshape
