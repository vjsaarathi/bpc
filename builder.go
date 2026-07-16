package bpc

import (
	"math"
	"strings"
)

// FieldOption carries optional configuration for a field that is not required
// for all field kinds.
type FieldOption func(*Field)

// WithExplicitOffset overrides the sequential bit offset calculation and places
// the field at an explicit starting bit position.
func WithExplicitOffset(bitOffset int) FieldOption {
	return func(f *Field) {
		f.BitOffset = bitOffset
	}
}

// WithEnumValues attaches a value-to-name mapping to an enum field.
func WithEnumValues(values map[uint64]string) FieldOption {
	return func(f *Field) {
		f.EnumValues = values
	}
}

// Builder incrementally constructs a Layout, validating each field as it is
// added. Call Build to obtain an immutable Layout.
type Builder struct {
	fields     []Field
	nameIndex  map[string]int // name -> position in fields slice
	cursor     int            // sequential bit-offset accumulator (max extent)
	err        error          // sticky first error
}

// NewBuilder creates a new, empty Builder.
func NewBuilder() *Builder {
	return &Builder{
		nameIndex: make(map[string]int),
	}
}

// AddField adds a single field to the layout being built.
//
// Validation:
//   - Name must be non-empty and must not contain '.'.
//   - No duplicate names.
//   - Fixed width must be > 0.
//   - Variable field source must exist, be defined before this field, be
//     fixed-width, and be ≤ 64 bits wide.
//   - Explicit-offset fixed fields must not overlap previously added
//     explicit-offset fixed fields.
func (b *Builder) AddField(name string, width Width, fieldType FieldType, opts ...FieldOption) *Builder {
	if b.err != nil {
		return b
	}

	// Name validation.
	if name == "" {
		b.err = &ErrEmptyName{}
		return b
	}
	if strings.Contains(name, ".") {
		b.err = &ErrDotInName{Name: name}
		return b
	}
	if _, dup := b.nameIndex[name]; dup {
		b.err = &ErrDuplicateName{Name: name}
		return b
	}

	// Width validation.
	if width.Kind == WidthFixed {
		if width.FixedBits <= 0 {
			b.err = &ErrZeroWidth{Name: name}
			return b
		}
	} else if width.Kind == WidthVariable {
		// Variable: validate source field reference.
		srcName := width.SourceField
		srcIdx, exists := b.nameIndex[srcName]
		if !exists {
			// Determine if it's a forward reference or completely unknown.
			b.err = &ErrUnknownSourceField{Field: name, Source: srcName}
			return b
		}
		// Source field must be fixed-width (so its value can be read independently).
		if b.fields[srcIdx].Width.Kind != WidthFixed {
			b.err = &ErrVariableSource{Field: name, Source: srcName}
			return b
		}
		// Source field must be primitive or enum (can't be a nested layout).
		if b.fields[srcIdx].Type == FieldTypeNested {
			b.err = &ErrUnknownSourceField{Field: name, Source: srcName}
			return b
		}
		srcField := b.fields[srcIdx]
		if srcField.Width.FixedBits > 64 {
			b.err = &ErrSourceTooWide{Source: srcName, Bits: srcField.Width.FixedBits}
			return b
		}
	}

	// Build the base field.
	f := Field{
		Name:  name,
		Type:  fieldType,
		Width: width,
	}

	// Apply options (may set BitOffset explicitly).
	hasExplicit := false
	explicitOffset := 0
	for _, opt := range opts {
		opt(&f)
	}
	// Detect if an explicit offset was set by checking if it differs from the
	// zero value — we use a small trick: record the cursor before and after.
	// A cleaner approach is a sentinel option flag.
	// We use the sentinel approach below by re-checking opts.
	for _, opt := range opts {
		// Re-apply to a probe field to detect explicit offset.
		probe := Field{}
		opt(&probe)
		if probe.BitOffset != 0 {
			hasExplicit = true
			explicitOffset = probe.BitOffset
			break
		}
	}

	if hasExplicit {
		// Fixed fields with explicit offsets must not overlap existing explicit
		// fixed fields.
		if width.Kind == WidthFixed {
			newStart := explicitOffset
			newEnd := explicitOffset + width.FixedBits
			for _, existing := range b.fields {
				if existing.Width.Kind != WidthFixed {
					continue
				}
				eStart := existing.BitOffset
				eEnd := eStart + existing.Width.FixedBits
				if newStart < eEnd && newEnd > eStart {
					b.err = &ErrOverlap{A: existing.Name, B: name}
					return b
				}
			}
		}
		f.BitOffset = explicitOffset
		extent := explicitOffset + width.FixedBits
		if extent > b.cursor {
			b.cursor = extent
		}
	} else {
		// Sequential placement.
		f.BitOffset = b.cursor
		if width.Kind == WidthFixed {
			// Overflow guard.
			if width.FixedBits > math.MaxInt-b.cursor {
				b.err = &ErrArithmeticOverflow{Field: name}
				return b
			}
			b.cursor += width.FixedBits
		}
		// For variable fields the cursor stays at the current position; it will
		// advance during resolution.
	}

	b.nameIndex[name] = len(b.fields)
	b.fields = append(b.fields, f)
	return b
}

// AddFixedField is a convenience wrapper around AddField for primitive fixed-
// width fields.
func (b *Builder) AddFixedField(name string, bits int, opts ...FieldOption) *Builder {
	return b.AddField(name, FixedWidth(bits), FieldTypePrimitive, opts...)
}

// AddVariableField is a convenience wrapper around AddField for variable-width
// fields whose bit width is derived from a previously-added source field.
func (b *Builder) AddVariableField(name string, sourceField string, unit Unit, opts ...FieldOption) *Builder {
	return b.AddField(name, VariableWidth(sourceField, unit), FieldTypePrimitive, opts...)
}

// AddNestedLayout embeds another Layout as a nested field.
func (b *Builder) AddNestedLayout(name string, nested *Layout, opts ...FieldOption) *Builder {
	if b.err != nil {
		return b
	}
	if nested == nil {
		// Treat a nil nested layout as a zero-width error.
		b.err = &ErrZeroWidth{Name: name}
		return b
	}
	width := Width{Kind: WidthNested}
	if !nested.hasVariableFields {
		// Optimization: if nested is fully resolved, we can just treat it as fixed
		width = FixedWidth(nested.TotalBitLength())
	}
	b.AddField(name, width, FieldTypeNested, opts...)
	if b.err != nil {
		return b
	}
	// Attach the nested layout pointer to the last added field.
	b.fields[len(b.fields)-1].Nested = nested
	return b
}

// AddEnumField adds an enum field with an associated value-to-name map.
func (b *Builder) AddEnumField(name string, bits int, values map[uint64]string, opts ...FieldOption) *Builder {
	opts = append(opts, WithEnumValues(values))
	return b.AddField(name, FixedWidth(bits), FieldTypeEnum, opts...)
}

// Build finalises the layout and returns it. Returns an error if any
// validation failed during field addition.
func (b *Builder) Build() (*Layout, error) {
	if b.err != nil {
		return nil, b.err
	}

	hasVar := false
	for _, f := range b.fields {
		if f.Width.Kind == WidthVariable || f.Width.Kind == WidthNested {
			hasVar = true
			break
		}
	}

	fields := make([]Field, len(b.fields))
	copy(fields, b.fields)

	return &Layout{
		fields:            fields,
		totalBitLength:    b.cursor,
		hasVariableFields: hasVar,
	}, nil
}
