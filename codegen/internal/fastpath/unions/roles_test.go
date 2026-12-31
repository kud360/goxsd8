package unions

import (
	"testing"

	"github.com/kud360/goxsd8/codec"
)

// roleDocument is useDocument's of local and rest, behind a DTD that declares
// one unparsed entity, q.
func roleDocument(local, rest string) []byte {
	return append([]byte(`<!DOCTYPE `+local+` [<!NOTATION n SYSTEM "n"><!ENTITY q SYSTEM "q" NDATA n>]>`), useDocument(local, rest)...)
}

// decided is the want of a row whose document DecodeN decides: heldTo compares
// the value with codec.Decode's.
const decided = "decided"

// roleEntryOf is the entry of decode, the DecodeN of a document element
// holding a union of an identity role, whose rows want decided or "".
func roleEntryOf[N any](local string, decode func([]byte) (N, error), rows []row, opts ...codec.Option) entry {
	return heldTo(local, decode, opts, func(any) string { return decided }, rows)
}

// The branches of each union of an identity role, in basic-member order.
var (
	integerIDBranches = codec.WithBranches[IntegerId](IntegerIdInteger{}, IntegerIdBoolean(false), IntegerIdID(""))
	nameIDBranches    = codec.WithBranches[NameId](NameIdNCName(""), NameIdID(""))
	notZBranches      = codec.WithBranches[NotZString](NotZStringNotZ(""), NotZStringString(""))
	intIDBranches     = codec.WithBranches[IntId](IntIdInt(0), IntIdID(""))
	intRefBranches    = codec.WithBranches[IntRef](IntRefInt(0), IntRefIDREF(""))
	idRefBranches     = codec.WithBranches[IdRef](IdRefAId(""), IdRefIDREF(""))
	intEntityBranches = codec.WithBranches[IntEntity](IntEntityInt(0), IntEntityENTITY(""))
)

// The outcomes rows hold for an xs:ENTITY value naming no unparsed entity
// (cvc-simple-type clause 3), of an element and of an attribute.
const (
	entityDeclared    = "cvc-type: cvc-simple-type"
	useEntityDeclared = "cvc-attribute: cvc-simple-type"
)

// The mutations of codegen's fast.go the rows below name, each by its word:
// "lexical" has unionLeaf's roleTests test the lexical in every variant's role,
// with no type assertion; "first" has unionLeaf's plays read the first variant
// of a role alone; "itemless" has listValue's roleTests render none of a union's;
// "selfish" records simple content on its own element and not on its parent; and
// "use", "content", "read" and "child" each drop the roleTests of a union's
// value at one site: useStore, simpleContent.store, contentRead and
// elementCases, each decode function's self then marked as used. A comment names
// some of the mutations the one row after it fails under, not every one. With
// holdsRole's unionChild arm dropped this package does not compile.

// roleEntries are the entries of unions.xsd whose document element holds a
// union, or a list of one, with a basic member of role xs:ID, xs:IDREF or
// xs:ENTITY, in its order.
var roleEntries = []entry{
	roleEntryOf("roleUse", DecodeRoleUse, []row{
		{`a="abc" r="abc"/>`, "", decided},
		{`a="123"/>`, "", decided},
		{`a="123" r="q"/>`, "cvc-id", ""},
		// "lexical": true is of xs:boolean, the first member accepting it, though
		// xs:ID accepts it too, so it declares no ID.
		{`a="true" r="true"/>`, "cvc-id", ""},
	}, integerIDBranches),
	roleEntryOf("roleKids", DecodeRoleKids, []row{
		// "child": the reference finds no ID.
		{`r="abc"><c>abc</c><c>1</c></roleKids>`, "", decided},
		// One element, the document element, declares abc twice.
		{`r="abc"><c>abc</c><c>abc</c></roleKids>`, "", decided},
		{`r="q"><c>123</c></roleKids>`, "cvc-id", ""},
		{`r="true"><c>abc</c><c>true</c></roleKids>`, "cvc-id", ""},
	}, integerIDBranches),
	roleEntryOf("roleName", DecodeRoleName, []row{
		// "lexical": xs:NCName, ahead of xs:ID, takes every value.
		{`a="abc" r="abc"/>`, "cvc-id", ""},
		{`a="abc"/>`, "", decided},
	}, nameIDBranches),
	roleEntryOf("roleNotZ", DecodeRoleNotZ, []row{
		{`a="x" r="x"/>`, "", decided},
		// "lexical": the assertion of the xs:ID member refuses z, which xs:string
		// then takes.
		{`a="z" r="z"/>`, "cvc-id", ""},
		{`a="z"/>`, "", decided},
	}, notZBranches),
	roleEntryOf("roleFixed", DecodeRoleFixed, []row{
		// "use": the value an absent a supplies declares the ID.
		{`r="a"/>`, "", decided},
		{`a="a" r="a"/>`, "", decided},
		{`r="b"/>`, "cvc-id", ""},
		{`a="b"/>`, "cvc-au", ""},
	}, intIDBranches),
	roleEntryOf("roleDefault", DecodeRoleDefault, []row{
		{`><c/><r/></roleDefault>`, "", decided},
		{`><c>b</c><r>b</r></roleDefault>`, "", decided},
		{`><c>b</c><r>1</r></roleDefault>`, "", decided},
		// "child".
		{`><c>b</c><r/></roleDefault>`, "cvc-id", ""},
	}, intIDBranches, intRefBranches),
	roleEntryOf("roleRef", DecodeRoleRef, []row{
		{`r="1"/>`, "", decided},
		// "use".
		{`r="q"/>`, "cvc-id", ""},
	}, intRefBranches),
	roleEntryOf("roleBoth", DecodeRoleBoth, []row{
		{`a="a1"/>`, "", decided},
		// "first": the first variant, of xs:ID, alone asks for no idTable.
		{`a="b1"/>`, "cvc-id", ""},
	}, idRefBranches),
	roleEntryOf("roleBothChild", DecodeRoleBothChild, []row{
		{`><c>a1</c></roleBothChild>`, "", decided},
		// "first" and "child".
		{`><c>b1</c></roleBothChild>`, "cvc-id", ""},
	}, idRefBranches),
	roleEntryOf("roleBothItem", DecodeRoleBothItem, []row{
		{`><c>a1 a2</c></roleBothItem>`, "", decided},
		// "first" and "itemless".
		{`><c>a1 b1</c></roleBothItem>`, "cvc-id", ""},
	}, idRefBranches),
	roleEntryOf("roleNestedUse", DecodeRoleNestedUse, []row{
		{`><n a="x"/><n a="y"/></roleNestedUse>`, "", decided},
		{`><n a="1"/><n a="1"/></roleNestedUse>`, "", decided},
		// "use".
		{`><n a="x"/><n a="x"/></roleNestedUse>`, "cvc-id", ""},
		{`><n a="x" l="1 x"/></roleNestedUse>`, "", decided},
		{`><n a="x"/><n l="1 x"/></roleNestedUse>`, "cvc-id", ""},
	}, intIDBranches),
	roleEntryOf("roleNestedItem", DecodeRoleNestedItem, []row{
		{`><n><c>1 a</c></n><n><c>1 b</c></n></roleNestedItem>`, "", decided},
		// One element binds a twice.
		{`><n><c>a a</c></n></roleNestedItem>`, "", decided},
		// "itemless".
		{`><n><c>1 a</c></n><n><c>1 a</c></n></roleNestedItem>`, "cvc-id", ""},
	}, intIDBranches),
	roleEntryOf("roleNestedAlt", DecodeRoleNestedAlt, []row{
		{`><n><c>a</c></n><n><c>b</c></n><n><s>a</s></n></roleNestedAlt>`, "", decided},
		{`><n><c>1</c></n><n><c>1</c></n></roleNestedAlt>`, "", decided},
		// "child".
		{`><n><c>a</c></n><n><c>a</c></n></roleNestedAlt>`, "cvc-id", ""},
	}, intIDBranches, codec.WithBranches[RoleAltType](RoleAltTypeC{}, RoleAltTypeS{})),
	roleEntryOf("roleNestedHead", DecodeRoleNestedHead, []row{
		{`><n><roleHeadId>a</roleHeadId></n><n><roleHeadString>a</roleHeadString></n></roleNestedHead>`, "", decided},
		// "child".
		{`><n><roleHeadId>a</roleHeadId></n><n><roleHeadId>a</roleHeadId></n></roleNestedHead>`, "cvc-id", ""},
	}, intIDBranches, codec.WithBranches[RoleHeadSubstitutionGroup](RoleHeadSubstitutionGroupRoleHeadId{}, RoleHeadSubstitutionGroupRoleHeadString{})),
	roleEntryOf("roleNestedNil", DecodeRoleNestedNil, []row{
		{`xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance"><n><c>a</c></n><n><c xsi:nil="true"/></n><n><c>1</c></n></roleNestedNil>`, "", decided},
		// "read".
		{`><n><c>a</c></n><n><c>a</c></n></roleNestedNil>`, "cvc-id", ""},
	}, intIDBranches, codec.WithBranches[Nillable[IntId, struct{}]](Nilled[IntId, struct{}]{}, Content[IntId, struct{}]{})),
	roleEntryOf("roleNestedTable", DecodeRoleNestedTable, []row{
		{`><n><t>a</t></n><n><t>1</t></n><n><t>1</t></n></roleNestedTable>`, "", decided},
		// "read".
		{`><n><t>a</t></n><n><t>a</t></n></roleNestedTable>`, "cvc-id", ""},
	}, intIDBranches, codec.WithBranches[T](TInt{}, TIntId{})),
	roleEntryOf("roleNestedContent", DecodeRoleNestedContent, []row{
		// Simple content binds the element holding its element (cvc-id, its third
		// example), n here: "selfish".
		{`><n><v>a</v><v>a</v></n></roleNestedContent>`, "", decided},
		{`><n><v>1</v></n><n><v>1</v></n></roleNestedContent>`, "", decided},
		// "content".
		{`><n><v>a</v></n><n><v>a</v></n></roleNestedContent>`, "cvc-id", ""},
	}, intIDBranches),
	roleEntryOf("roleRefs", DecodeRoleRefs, []row{
		{`><c>1 2</c></roleRefs>`, "", decided},
		{`i="b"><c>1 b</c></roleRefs>`, "", decided},
		{`><c>1 b</c></roleRefs>`, "cvc-id", ""},
		{`l="1 2"/>`, "", decided},
		{`i="b" l="1 b"/>`, "", decided},
		{`l="1 b"/>`, "cvc-id", ""},
		{`><v>1</v></roleRefs>`, "", decided},
		{`i="a"><v>a</v></roleRefs>`, "", decided},
		// "content".
		{`><v>a</v></roleRefs>`, "cvc-id", ""},
	}, intRefBranches),
	roleEntryOf("roleEntity", DecodeRoleEntity, []row{
		{`a="q" l="1 q"><c>q</c></roleEntity>`, "", decided},
		{`a="1" l="1"><c>1</c></roleEntity>`, "", decided},
		// "use".
		{`a="p"/>`, useEntityDeclared, ""},
		{`l="1 p"/>`, useEntityDeclared, ""},
		// "child".
		{`><c>p</c></roleEntity>`, entityDeclared, ""},
	}, intEntityBranches),
	roleEntryOf("roleEntities", DecodeRoleEntities, []row{
		{`>1</roleEntities>`, "", decided},
		{`>1 q</roleEntities>`, "", decided},
		{`>1 p</roleEntities>`, entityDeclared, ""},
	}, intEntityBranches),
	roleEntryOf("roleEntityContent", DecodeRoleEntityContent, []row{
		{`>1</roleEntityContent>`, "", decided},
		{`>q</roleEntityContent>`, "", decided},
		// "content".
		{`>p</roleEntityContent>`, "cvc-complex-type", ""},
	}, intEntityBranches),
}

// TestDecodeRoles holds each role entry to codec.Decode on strict's backend
// over its rows, as holdRows states.
func TestDecodeRoles(t *testing.T) {
	holdRows(t, roleEntries, roleDocument)
}
