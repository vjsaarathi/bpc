package bpc

import "fmt"

// --- Field Not Found ---

// ErrFieldNotFound is returned when a named field cannot be located in a layout.
type ErrFieldNotFound struct {
	Name string
}

func (e *ErrFieldNotFound) Error() string {
	return fmt.Sprintf("bpc: field %q not found", e.Name)
}

// --- Index Out of Range ---

// ErrIndexOutOfRange is returned when a field index is outside the valid range.
type ErrIndexOutOfRange struct {
	Index int
	Len   int
}

func (e *ErrIndexOutOfRange) Error() string {
	return fmt.Sprintf("bpc: field index %d out of range [0, %d)", e.Index, e.Len)
}

// --- Build Errors ---

// ErrDuplicateName is returned when two fields in the same layout share a name.
type ErrDuplicateName struct {
	Name string
}

func (e *ErrDuplicateName) Error() string {
	return fmt.Sprintf("bpc: duplicate field name %q", e.Name)
}

// ErrEmptyName is returned when a field name is the empty string.
type ErrEmptyName struct{}

func (e *ErrEmptyName) Error() string {
	return "bpc: field name must not be empty"
}

// ErrDotInName is returned when a field name contains the reserved '.' character.
type ErrDotInName struct {
	Name string
}

func (e *ErrDotInName) Error() string {
	return fmt.Sprintf("bpc: field name %q must not contain '.'", e.Name)
}

// ErrZeroWidth is returned when a field is given a fixed width of zero bits.
type ErrZeroWidth struct {
	Name string
}

func (e *ErrZeroWidth) Error() string {
	return fmt.Sprintf("bpc: field %q has zero width", e.Name)
}

// ErrUnknownSourceField is returned when a variable field references a source
// field that has not been defined.
type ErrUnknownSourceField struct {
	Field  string
	Source string
}

func (e *ErrUnknownSourceField) Error() string {
	return fmt.Sprintf("bpc: field %q references unknown source field %q", e.Field, e.Source)
}

// ErrForwardReference is returned when a variable field references a source
// field that is defined *after* it (forward reference), which is prohibited.
type ErrForwardReference struct {
	Field  string
	Source string
}

func (e *ErrForwardReference) Error() string {
	return fmt.Sprintf("bpc: field %q has a forward reference to source field %q", e.Field, e.Source)
}

// ErrVariableSource is returned when a variable field's source is itself
// variable-width, which is not allowed.
type ErrVariableSource struct {
	Field  string
	Source string
}

func (e *ErrVariableSource) Error() string {
	return fmt.Sprintf("bpc: field %q source field %q must be fixed-width", e.Field, e.Source)
}

// ErrSourceTooWide is returned when the source field for a variable-width field
// is wider than 64 bits, making it impossible to read into a uint64.
type ErrSourceTooWide struct {
	Source string
	Bits   int
}

func (e *ErrSourceTooWide) Error() string {
	return fmt.Sprintf("bpc: source field %q is %d bits wide (max 64)", e.Source, e.Bits)
}

// ErrOverlap is returned when two fixed-width fields with explicit offsets
// overlap each other.
type ErrOverlap struct {
	A string
	B string
}

func (e *ErrOverlap) Error() string {
	return fmt.Sprintf("bpc: fields %q and %q have overlapping bit ranges", e.A, e.B)
}

// ErrArithmeticOverflow is returned when the cumulative bit offset would
// overflow an int.
type ErrArithmeticOverflow struct {
	Field string
}

func (e *ErrArithmeticOverflow) Error() string {
	return fmt.Sprintf("bpc: adding field %q would overflow total bit length", e.Field)
}

// --- Resolution Errors ---

// ErrInsufficientData is returned when the binary payload does not contain
// enough bits to read a source field's value during resolution.
type ErrInsufficientData struct {
	SourceField string
	Need        int
	Have        int
}

func (e *ErrInsufficientData) Error() string {
	return fmt.Sprintf(
		"bpc: insufficient data to resolve source field %q: need %d bits, have %d",
		e.SourceField, e.Need, e.Have,
	)
}

// ErrResolvedZeroWidth is returned when a variable field resolves to a width of
// zero bits, which is disallowed.
type ErrResolvedZeroWidth struct {
	Field string
}

func (e *ErrResolvedZeroWidth) Error() string {
	return fmt.Sprintf("bpc: variable field %q resolved to zero width", e.Field)
}

// --- Bit Reader Errors ---

// ErrReadTooLarge is returned when the caller requests more than 64 bits in a
// single BitReader.ReadBits call.
type ErrReadTooLarge struct {
	N int
}

func (e *ErrReadTooLarge) Error() string {
	return fmt.Sprintf("bpc: cannot read %d bits in a single call (max 64)", e.N)
}

// ErrUnexpectedEOF is returned when the bit reader runs out of data before
// satisfying the requested read.
type ErrUnexpectedEOF struct {
	Requested int
	Remaining int
}

func (e *ErrUnexpectedEOF) Error() string {
	return fmt.Sprintf("bpc: unexpected EOF: requested %d bits but only %d remain", e.Requested, e.Remaining)
}
