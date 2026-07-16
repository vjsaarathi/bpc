package bpc

// FieldType describes the kind of data a field holds.
type FieldType int

const (
	// FieldTypePrimitive is a raw integer field.
	FieldTypePrimitive FieldType = iota
	// FieldTypeNested is a field that embeds another Layout.
	FieldTypeNested
	// FieldTypeEnum is a field whose value maps to a named constant.
	FieldTypeEnum
)

// WidthKind distinguishes a statically known width from one that depends on
// a preceding field's runtime value.
type WidthKind int

const (
	// WidthFixed means the width is a constant number of bits.
	WidthFixed WidthKind = iota
	// WidthVariable means the width is derived from another field's value.
	WidthVariable
	// WidthNested means the width is determined by resolving a nested layout.
	WidthNested
)

// Unit is the multiplier applied to a source field's value when computing the
// final bit width of a variable-width field.
type Unit int

const (
	// UnitBits multiplies the source value by 1 (value is already in bits).
	UnitBits Unit = iota
	// UnitBytes multiplies the source value by 8.
	UnitBytes
)

// Width describes how wide a field is.
type Width struct {
	// Kind is either WidthFixed, WidthVariable, or WidthNested.
	Kind WidthKind

	// FixedBits is the number of bits when Kind == WidthFixed.
	FixedBits int

	// SourceField is the name of the preceding field whose runtime value
	// determines this field's width. Only meaningful when Kind == WidthVariable.
	SourceField string

	// Unit is the multiplier applied to the source field's value to obtain
	// the final width in bits. Only meaningful when Kind == WidthVariable.
	Unit Unit
}

// FixedWidth is a convenience constructor for a fixed-width Width.
func FixedWidth(bits int) Width {
	return Width{Kind: WidthFixed, FixedBits: bits}
}

// VariableWidth is a convenience constructor for a variable-width Width.
func VariableWidth(sourceField string, unit Unit) Width {
	return Width{Kind: WidthVariable, SourceField: sourceField, Unit: unit}
}

// Field is a named, typed region within a Layout.
type Field struct {
	// Name is the unique identifier of this field within its parent layout.
	Name string

	// Type is the semantic category of the field's value.
	Type FieldType

	// Width describes this field's size.
	Width Width

	// BitOffset is the starting bit position of this field within the layout.
	// This is always populated for fields returned from a resolved layout.
	// For unresolved layouts it reflects either an explicit override or the
	// sequential accumulation up to that field.
	BitOffset int

	// Nested holds an embedded layout for fields of FieldTypeNested.
	Nested *Layout

	// EnumValues maps integer values to symbolic names for FieldTypeEnum fields.
	EnumValues map[uint64]string
}

// BitWidth returns the concrete bit width of the field.
// For fixed-width fields this is Width.FixedBits.
// For variable-width fields in a resolved layout this is the resolved value
// that was stored back in Width.FixedBits during resolution.
// Callers should only rely on this for resolved layouts or fixed fields.
func (f *Field) BitWidth() int {
	return f.Width.FixedBits
}

// Layout is an ordered collection of Fields together with metadata about the
// total bit span they cover.
type Layout struct {
	fields []Field

	// totalBitLength is the number of bits occupied by the entire layout.
	totalBitLength int

	// hasVariableFields records whether any field has WidthVariable kind,
	// meaning the layout needs Resolve before use.
	hasVariableFields bool
}

// Fields returns a read-only copy of the field slice so callers cannot mutate
// the layout's internal state.
func (l *Layout) Fields() []Field {
	cp := make([]Field, len(l.fields))
	copy(cp, l.fields)
	return cp
}

// TotalBitLength returns the total number of bits occupied by this layout.
func (l *Layout) TotalBitLength() int {
	return l.totalBitLength
}

// IsResolved reports whether the layout is fully resolved (no variable fields).
func (l *Layout) IsResolved() bool {
	return !l.hasVariableFields
}

// GetFieldByName returns the first field with the given name, or an error if
// no such field exists.
func (l *Layout) GetFieldByName(name string) (*Field, error) {
	for i := range l.fields {
		if l.fields[i].Name == name {
			return &l.fields[i], nil
		}
	}
	return nil, &ErrFieldNotFound{Name: name}
}

// GetFieldByIndex returns the field at the given zero-based index.
func (l *Layout) GetFieldByIndex(idx int) (*Field, error) {
	if idx < 0 || idx >= len(l.fields) {
		return nil, &ErrIndexOutOfRange{Index: idx, Len: len(l.fields)}
	}
	return &l.fields[idx], nil
}

// GetFieldByBitOffset returns the field whose bit range contains the given bit
// offset, i.e., field.BitOffset <= offset < field.BitOffset + field.BitWidth().
func (l *Layout) GetFieldByBitOffset(offset int) (*Field, error) {
	for i := range l.fields {
		f := &l.fields[i]
		if f.Width.Kind == WidthVariable || f.Width.Kind == WidthNested {
			continue // unresolved; skip
		}
		if offset >= f.BitOffset && offset < f.BitOffset+f.BitWidth() {
			return f, nil
		}
	}
	return nil, &ErrFieldNotFound{Name: "<bit-offset>"}
}
