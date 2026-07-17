package luabpc

import (
	"fmt"

	"github.com/vjsaarathi/bpc"
	lua "github.com/yuin/gopher-lua"
)

// luaLayoutBuilder accumulates field definitions before :build() is called.
type luaLayoutBuilder struct {
	name      string
	builder   *bpc.Builder
	fieldMeta []FieldMeta
}

// newLayoutBuilder: bpc.layout("Name") → LayoutBuilder userdata
func newLayoutBuilder(L *lua.LState) int {
	name := L.CheckString(1)
	lb := &luaLayoutBuilder{
		name:    name,
		builder: bpc.NewBuilder(),
	}
	ud := L.NewUserData()
	ud.Value = lb
	L.SetMetatable(ud, L.GetTypeMetatable(mtLayoutBuilder))
	L.Push(ud)
	return 1
}

// checkLayoutBuilder extracts the *luaLayoutBuilder from argument 1 and
// returns both the raw LUserData (needed to push self) and the Go struct.
func checkLayoutBuilder(L *lua.LState) (*lua.LUserData, *luaLayoutBuilder) {
	ud := L.CheckUserData(1)
	lb, ok := ud.Value.(*luaLayoutBuilder)
	if !ok {
		L.ArgError(1, "expected a LayoutBuilder")
		return nil, nil
	}
	return ud, lb
}

// layoutBuilderField: builder:field("name", bits) → self
func layoutBuilderField(L *lua.LState) int {
	ud, lb := checkLayoutBuilder(L)
	if lb == nil {
		return 0
	}
	name := L.CheckString(2)
	bits := L.CheckInt(3)
	lb.builder.AddFixedField(name, bits)
	lb.fieldMeta = append(lb.fieldMeta, FieldMeta{FieldName: name})
	L.Push(ud)
	return 1
}

// layoutBuilderFieldEnum: builder:field_enum("name", enumDef) → self
func layoutBuilderFieldEnum(L *lua.LState) int {
	ud, lb := checkLayoutBuilder(L)
	if lb == nil {
		return 0
	}
	name   := L.CheckString(2)
	enumUD := L.CheckUserData(3)
	def, ok := enumUD.Value.(*EnumDef)
	if !ok {
		L.ArgError(3, "expected an EnumDef (result of enum:build())")
		return 0
	}
	lb.builder.AddEnumField(name, def.Bits, def.ValueMap())
	lb.fieldMeta = append(lb.fieldMeta, FieldMeta{FieldName: name, EnumDef: def})
	L.Push(ud)
	return 1
}

// layoutBuilderFieldVar: builder:field_var("name", "source", bpc.BITS|bpc.BYTES) → self
func layoutBuilderFieldVar(L *lua.LState) int {
	ud, lb := checkLayoutBuilder(L)
	if lb == nil {
		return 0
	}
	name   := L.CheckString(2)
	source := L.CheckString(3)
	unitN  := L.CheckInt(4) // nil from a typo → Lua type error before this line
	unit, err := unitFromInt(unitN)
	if err != nil {
		L.ArgError(4, "unit must be bpc.BITS or bpc.BYTES")
		return 0
	}
	lb.builder.AddVariableField(name, source, unit)
	lb.fieldMeta = append(lb.fieldMeta, FieldMeta{FieldName: name})
	L.Push(ud)
	return 1
}

// layoutBuilderFieldLayout: builder:field_layout("name", compiledLayout) → self
func layoutBuilderFieldLayout(L *lua.LState) int {
	ud, lb := checkLayoutBuilder(L)
	if lb == nil {
		return 0
	}
	name   := L.CheckString(2)
	nestUD := L.CheckUserData(3)
	nested, ok := nestUD.Value.(*CompiledLayout)
	if !ok {
		L.ArgError(3, "expected a CompiledLayout (result of layout:build())")
		return 0
	}
	lb.builder.AddNestedLayout(name, nested.Layout)
	lb.fieldMeta = append(lb.fieldMeta, FieldMeta{FieldName: name, NestedMeta: nested})
	L.Push(ud)
	return 1
}

// layoutBuilderBuild: builder:build() → CompiledLayout userdata
func layoutBuilderBuild(L *lua.LState) int {
	_, lb := checkLayoutBuilder(L)
	if lb == nil {
		return 0
	}
	layout, err := lb.builder.Build()
	if err != nil {
		L.RaiseError("bpc.layout(%q): %s", lb.name, err.Error())
		return 0
	}
	cl := &CompiledLayout{
		Name:      lb.name,
		Layout:    layout,
		FieldMeta: append([]FieldMeta(nil), lb.fieldMeta...),
	}
	out := L.NewUserData()
	out.Value = cl
	L.SetMetatable(out, L.GetTypeMetatable(mtCompiledLayout))
	L.Push(out)
	return 1
}

// unitFromInt maps the bpc.BITS (0) / bpc.BYTES (1) integer constants to the
// corresponding bpc.Unit value.
func unitFromInt(n int) (bpc.Unit, error) {
	switch n {
	case 0:
		return bpc.UnitBits, nil  // bpc.BITS
	case 1:
		return bpc.UnitBytes, nil // bpc.BYTES
	default:
		return 0, fmt.Errorf("unknown unit constant %d", n)
	}
}
