package luabpc

import lua "github.com/yuin/gopher-lua"

// Metatable type names — must be unique within a Lua state.
const (
	mtEnumBuilder    = "bpc.EnumBuilder"
	mtEnumDef        = "bpc.EnumDef"
	mtLayoutBuilder  = "bpc.LayoutBuilder"
	mtCompiledLayout = "bpc.CompiledLayout"
)

// Loader is the gopher-lua module loader for "bpc".
// Register it before executing schema scripts:
//
//	L.PreloadModule("bpc", luabpc.Loader)
func Loader(L *lua.LState) int {
	registerMetatables(L)

	mod := L.NewTable()
	L.SetField(mod, "enum",   L.NewFunction(newEnumBuilder))
	L.SetField(mod, "layout", L.NewFunction(newLayoutBuilder))

	// Unit constants for field_var calls.
	// Using bpc.BITS / bpc.BYTES prevents arbitrary string typos; a misspelled
	// constant (e.g. bpc.BYTS) evaluates to nil in Lua and immediately raises
	// a clear type error at the call site.
	L.SetField(mod, "BITS",  lua.LNumber(0)) // → bpc.UnitBits
	L.SetField(mod, "BYTES", lua.LNumber(1)) // → bpc.UnitBytes

	L.Push(mod)
	return 1
}

func registerMetatables(L *lua.LState) {
	// bpc.EnumBuilder — supports :variant() and :build()
	mt := L.NewTypeMetatable(mtEnumBuilder)
	L.SetField(mt, "__index", mt)
	L.SetField(mt, "variant", L.NewFunction(enumBuilderVariant))
	L.SetField(mt, "build",   L.NewFunction(enumBuilderBuild))

	// bpc.EnumDef — opaque compiled enum; passed into :field_enum()
	L.NewTypeMetatable(mtEnumDef)

	// bpc.LayoutBuilder — supports :field(), :field_enum(), :field_var(),
	// :field_layout(), and :build()
	mt = L.NewTypeMetatable(mtLayoutBuilder)
	L.SetField(mt, "__index", mt)
	L.SetField(mt, "field",        L.NewFunction(layoutBuilderField))
	L.SetField(mt, "field_enum",   L.NewFunction(layoutBuilderFieldEnum))
	L.SetField(mt, "field_var",    L.NewFunction(layoutBuilderFieldVar))
	L.SetField(mt, "field_layout", L.NewFunction(layoutBuilderFieldLayout))
	L.SetField(mt, "build",        L.NewFunction(layoutBuilderBuild))

	// bpc.CompiledLayout — opaque compiled layout; passed into :field_layout()
	// or returned as the script's top-level return value.
	L.NewTypeMetatable(mtCompiledLayout)
}
