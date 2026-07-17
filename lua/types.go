package luabpc

import "github.com/vjsaarathi/bpc"

// EnumVariant is one value-to-name entry in an enum, with an optional
// human-readable description shown in the TUI inspector.
type EnumVariant struct {
	Key         uint64
	ShortName   string
	Description string
}

// EnumDef is the compiled result of bpc.enum():variant()...:build(bits).
// It carries rich display metadata for the TUI in addition to the value map
// used by the core library.
type EnumDef struct {
	Name     string
	Bits     int
	Variants []EnumVariant
}

// ValueMap returns the map[uint64]string form expected by the core library's
// AddEnumField — short names only, no descriptions.
func (e *EnumDef) ValueMap() map[uint64]string {
	m := make(map[uint64]string, len(e.Variants))
	for _, v := range e.Variants {
		m[v.Key] = v.ShortName
	}
	return m
}

// FieldMeta carries display-only metadata for a single field that is not
// expressible in the core library's Field struct.
type FieldMeta struct {
	// FieldName is the key into the parent layout's field list.
	FieldName string
	// EnumDef is non-nil for field_enum fields; drives TUI value display.
	EnumDef *EnumDef
	// NestedMeta is non-nil for field_layout fields.
	NestedMeta *CompiledLayout
}

// CompiledLayout is the result of bpc.layout():...:build().
// It wraps the core *bpc.Layout and adds display-only metadata for the TUI.
// FieldMeta is parallel to Layout.Fields() — same order, same count.
type CompiledLayout struct {
	Name      string
	Layout    *bpc.Layout
	FieldMeta []FieldMeta
}
