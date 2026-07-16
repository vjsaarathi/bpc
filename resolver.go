package bpc

import "math"

// Resolve converts a (potentially) unresolved Layout into a fully concrete
// Layout by reading variable field widths from the supplied binary data.
//
// If the layout has no variable-width fields, the same layout pointer is
// returned immediately without allocating a new one.
//
// The binary data is strictly read-only; Resolve never mutates it.
// The original layout is never mutated; a new Layout is always returned when
// variable fields are present.
//
// Errors:
//   - ErrInsufficientData if data is too short to read a source field.
//   - ErrResolvedZeroWidth if a variable field resolves to 0 bits.
//   - ErrArithmeticOverflow if the running bit offset overflows int.
func (l *Layout) Resolve(data []byte) (*Layout, error) {
	return l.resolveAt(data, 0)
}

func (l *Layout) resolveAt(data []byte, offset int) (*Layout, error) {
	// Fast path: nothing to resolve.
	if !l.hasVariableFields {
		// Even if no variable fields, we might need to shift bit offsets if
		// offset != 0. But wait, if it's fixed, the offsets were computed
		// relative to 0 during Build. We MUST shift them!
		if offset == 0 {
			return l, nil
		}
		// If offset != 0, we must create a copy with shifted offsets.
		shifted := make([]Field, len(l.fields))
		for i, f := range l.fields {
			shifted[i] = f
			shifted[i].BitOffset += offset
			if f.Type == FieldTypeNested && f.Nested != nil {
				// Recursively shift nested.
				shiftedNested, err := f.Nested.resolveAt(data, shifted[i].BitOffset)
				if err != nil {
					return nil, err
				}
				shifted[i].Nested = shiftedNested
			}
		}
		return &Layout{
			fields:            shifted,
			totalBitLength:    l.totalBitLength,
			hasVariableFields: false,
		}, nil
	}

	resolved := make([]Field, len(l.fields))
	cursor := offset // running bit offset starts at absolute offset

	// resolvedByName lets us quickly find the concrete offset+width of an
	// already-processed field when evaluating a variable field's source.
	resolvedByName := make(map[string]*Field, len(l.fields))

	for i, f := range l.fields {
		resolved[i] = f // shallow copy; we'll overwrite Width and BitOffset

		var bitWidth int

		switch f.Width.Kind {
		case WidthFixed:
			bitWidth = f.Width.FixedBits
			resolved[i].BitOffset = cursor
			if f.Type == FieldTypeNested && f.Nested != nil {
				// Recursively shift even if fixed
				shiftedNested, err := f.Nested.resolveAt(data, cursor)
				if err != nil {
					return nil, err
				}
				resolved[i].Nested = shiftedNested
			}

		case WidthNested:
			// Recursively resolve the nested layout.
			resolvedNested, err := f.Nested.resolveAt(data, cursor)
			if err != nil {
				return nil, err
			}
			bitWidth = resolvedNested.TotalBitLength()
			resolved[i].Width = Width{
				Kind:      WidthFixed,
				FixedBits: bitWidth,
			}
			resolved[i].BitOffset = cursor
			resolved[i].Nested = resolvedNested

		case WidthVariable:
			// Retrieve the already-resolved source field.
			srcField, ok := resolvedByName[f.Width.SourceField]
			if !ok {
				// This should never happen if the builder's invariants held,
				// but guard defensively.
				return nil, &ErrUnknownSourceField{Field: f.Name, Source: f.Width.SourceField}
			}

			// Check that the payload contains enough bits to read srcField.
			srcEnd := srcField.BitOffset + srcField.BitWidth()
			if srcEnd > len(data)*8 {
				return nil, &ErrInsufficientData{
					SourceField: f.Width.SourceField,
					Need:        srcEnd,
					Have:        len(data) * 8,
				}
			}

			// Read the source field's value.
			val, err := ReadBitsAt(data, srcField.BitOffset, srcField.BitWidth())
			if err != nil {
				return nil, err
			}

			// Compute the width in bits.
			switch f.Width.Unit {
			case UnitBytes:
				bitWidth = int(val) * 8
			default: // UnitBits
				bitWidth = int(val)
			}

			if bitWidth == 0 {
				return nil, &ErrResolvedZeroWidth{Field: f.Name}
			}

			// Overflow guard.
			if bitWidth > math.MaxInt-cursor {
				return nil, &ErrArithmeticOverflow{Field: f.Name}
			}

			// Record the concrete width back into the resolved field so it
			// looks like a fixed field from the caller's perspective.
			resolved[i].Width = Width{
				Kind:      WidthFixed,
				FixedBits: bitWidth,
			}
			resolved[i].BitOffset = cursor
		}

		// Overflow guard for cursor advance.
		if bitWidth > math.MaxInt-cursor {
			return nil, &ErrArithmeticOverflow{Field: f.Name}
		}
		cursor += bitWidth

		// Register the resolved copy for future variable lookups.
		rf := &resolved[i]
		resolvedByName[rf.Name] = rf
	}

	return &Layout{
		fields:            resolved,
		totalBitLength:    cursor - offset,
		hasVariableFields: false,
	}, nil
}
