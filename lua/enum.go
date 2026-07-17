package luabpc

import lua "github.com/yuin/gopher-lua"

// luaEnumBuilder accumulates variants before :build(bits) is called.
type luaEnumBuilder struct {
	name     string
	variants []EnumVariant
}

// newEnumBuilder: bpc.enum("Name") → EnumBuilder userdata
func newEnumBuilder(L *lua.LState) int {
	name := L.CheckString(1)
	b := &luaEnumBuilder{name: name}
	ud := L.NewUserData()
	ud.Value = b
	L.SetMetatable(ud, L.GetTypeMetatable(mtEnumBuilder))
	L.Push(ud)
	return 1
}

// enumBuilderVariant: builder:variant(key, shortName, description) → self
func enumBuilderVariant(L *lua.LState) int {
	ud := L.CheckUserData(1)
	b, ok := ud.Value.(*luaEnumBuilder)
	if !ok {
		L.ArgError(1, "expected EnumBuilder")
		return 0
	}
	key  := uint64(L.CheckNumber(2))
	sn   := L.CheckString(3)
	desc := L.CheckString(4)
	b.variants = append(b.variants, EnumVariant{Key: key, ShortName: sn, Description: desc})
	L.Push(ud) // return self for chaining
	return 1
}

// enumBuilderBuild: builder:build(bits) → EnumDef userdata
func enumBuilderBuild(L *lua.LState) int {
	ud := L.CheckUserData(1)
	b, ok := ud.Value.(*luaEnumBuilder)
	if !ok {
		L.ArgError(1, "expected EnumBuilder")
		return 0
	}
	bits := L.CheckInt(2)
	if bits <= 0 || bits > 64 {
		L.ArgError(2, "enum bit width must be between 1 and 64")
		return 0
	}
	def := &EnumDef{Name: b.name, Bits: bits, Variants: append([]EnumVariant(nil), b.variants...)}
	out := L.NewUserData()
	out.Value = def
	L.SetMetatable(out, L.GetTypeMetatable(mtEnumDef))
	L.Push(out)
	return 1
}
