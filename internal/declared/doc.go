// Package declared names a schema's top-level element declarations in a
// message refusing a name none of them has, once for every library package
// that refuses one: validate's cvc-assess-elt charge for an undeclared
// validation root, and codec's refusal of a name no top-level element
// declaration has.
//
// # Contract
//
//	func Clause(name xsd.QName, decls []xsd.ElementDeclaration) string
//
// Clause is the parenthesis such a message carries after the name, naming
// the declarations a reader who wrote name could have meant. decls is the
// schema's top-level element declarations in [xsd.Schema.Elements] order,
// abstract ones included, and none of them has name. Every one whose local
// name is name's comes first, in that order among themselves, then the
// rest in that order. At most three are named, by [xsd.QName.Display]:
// "(the schema declares A)", "(the schema declares A and B)", "(the schema
// declares A, B and C)", and past three "(the schema declares A, B, C and
// N more)", N counting the rest. An empty decls reads "(and the schema
// declares none)".
//
// It imports xsd and the standard library only.
package declared
