package bpc

import (
	"errors"
	"testing"
)

// --- Happy path ---

func TestBuilder_EmptyLayout(t *testing.T) {
	layout, err := NewBuilder().Build()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if layout.TotalBitLength() != 0 {
		t.Errorf("expected 0 total bits, got %d", layout.TotalBitLength())
	}
	if len(layout.Fields()) != 0 {
		t.Errorf("expected 0 fields")
	}
}

func TestBuilder_SequentialFixed(t *testing.T) {
	layout, err := NewBuilder().
		AddFixedField("a", 8).
		AddFixedField("b", 16).
		Build()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if layout.TotalBitLength() != 24 {
		t.Errorf("expected 24 total bits, got %d", layout.TotalBitLength())
	}
	fa, _ := layout.GetFieldByName("a")
	fb, _ := layout.GetFieldByName("b")
	if fa.BitOffset != 0 || fa.BitWidth() != 8 {
		t.Errorf("field a: want offset=0 width=8, got offset=%d width=%d", fa.BitOffset, fa.BitWidth())
	}
	if fb.BitOffset != 8 || fb.BitWidth() != 16 {
		t.Errorf("field b: want offset=8 width=16, got offset=%d width=%d", fb.BitOffset, fb.BitWidth())
	}
}

func TestBuilder_VariableField(t *testing.T) {
	layout, err := NewBuilder().
		AddFixedField("len", 8).
		AddVariableField("payload", "len", UnitBytes).
		Build()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if layout.IsResolved() {
		t.Error("layout with variable fields should not be resolved")
	}
	if len(layout.Fields()) != 2 {
		t.Errorf("expected 2 fields, got %d", len(layout.Fields()))
	}
}

func TestBuilder_ExplicitOffset(t *testing.T) {
	layout, err := NewBuilder().
		AddFixedField("a", 4, WithExplicitOffset(4)).
		Build()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	fa, _ := layout.GetFieldByName("a")
	if fa.BitOffset != 4 {
		t.Errorf("expected offset 4, got %d", fa.BitOffset)
	}
	// Total length should be 4+4=8
	if layout.TotalBitLength() != 8 {
		t.Errorf("expected total 8 bits, got %d", layout.TotalBitLength())
	}
}

func TestBuilder_OnlyFixedIsResolved(t *testing.T) {
	layout, _ := NewBuilder().AddFixedField("x", 1).Build()
	if !layout.IsResolved() {
		t.Error("all-fixed layout should be considered resolved")
	}
}

// --- Error cases ---

func TestBuilder_EmptyName(t *testing.T) {
	_, err := NewBuilder().AddFixedField("", 8).Build()
	var e *ErrEmptyName
	if !errors.As(err, &e) {
		t.Errorf("expected ErrEmptyName, got %v", err)
	}
}

func TestBuilder_DotInName(t *testing.T) {
	_, err := NewBuilder().AddFixedField("foo.bar", 8).Build()
	var e *ErrDotInName
	if !errors.As(err, &e) {
		t.Errorf("expected ErrDotInName, got %v", err)
	}
}

func TestBuilder_DuplicateName(t *testing.T) {
	_, err := NewBuilder().
		AddFixedField("x", 8).
		AddFixedField("x", 16).
		Build()
	var e *ErrDuplicateName
	if !errors.As(err, &e) {
		t.Errorf("expected ErrDuplicateName, got %v", err)
	}
}

func TestBuilder_ZeroWidth(t *testing.T) {
	_, err := NewBuilder().AddFixedField("a", 0).Build()
	var e *ErrZeroWidth
	if !errors.As(err, &e) {
		t.Errorf("expected ErrZeroWidth, got %v", err)
	}
}

func TestBuilder_ForwardReference(t *testing.T) {
	// "data" references "len" which hasn't been added yet.
	_, err := NewBuilder().
		AddVariableField("data", "len", UnitBytes).
		AddFixedField("len", 8).
		Build()
	var e *ErrUnknownSourceField
	if !errors.As(err, &e) {
		t.Errorf("expected ErrUnknownSourceField, got %v", err)
	}
}

func TestBuilder_UnknownSource(t *testing.T) {
	_, err := NewBuilder().
		AddVariableField("data", "nonexistent", UnitBytes).
		Build()
	var e *ErrUnknownSourceField
	if !errors.As(err, &e) {
		t.Errorf("expected ErrUnknownSourceField, got %v", err)
	}
}

func TestBuilder_VariableSource(t *testing.T) {
	// len1 is variable; len2 must not reference it.
	_, err := NewBuilder().
		AddFixedField("root", 8).
		AddVariableField("len1", "root", UnitBits).
		AddVariableField("len2", "len1", UnitBits).
		Build()
	var e *ErrVariableSource
	if !errors.As(err, &e) {
		t.Errorf("expected ErrVariableSource, got %v", err)
	}
}

func TestBuilder_OverlappingExplicit(t *testing.T) {
	_, err := NewBuilder().
		AddFixedField("a", 8, WithExplicitOffset(0)).
		AddFixedField("b", 8, WithExplicitOffset(4)). // overlaps [0,8) and [4,12)
		Build()
	var e *ErrOverlap
	if !errors.As(err, &e) {
		t.Errorf("expected ErrOverlap, got %v", err)
	}
}

func TestBuilder_SourceTooWide(t *testing.T) {
	_, err := NewBuilder().
		AddFixedField("src", 65).
		AddVariableField("data", "src", UnitBits).
		Build()
	var e *ErrSourceTooWide
	if !errors.As(err, &e) {
		t.Errorf("expected ErrSourceTooWide, got %v", err)
	}
}

// --- Lookup ---

func TestLayout_GetFieldByIndex(t *testing.T) {
	layout, _ := NewBuilder().
		AddFixedField("a", 8).
		AddFixedField("b", 4).
		Build()
	f, err := layout.GetFieldByIndex(1)
	if err != nil || f.Name != "b" {
		t.Errorf("expected field 'b', got %v err=%v", f, err)
	}
}

func TestLayout_GetFieldByIndex_OutOfRange(t *testing.T) {
	layout, _ := NewBuilder().AddFixedField("a", 8).Build()
	_, err := layout.GetFieldByIndex(5)
	var e *ErrIndexOutOfRange
	if !errors.As(err, &e) {
		t.Errorf("expected ErrIndexOutOfRange, got %v", err)
	}
}

func TestLayout_GetFieldByBitOffset(t *testing.T) {
	layout, _ := NewBuilder().
		AddFixedField("a", 8).
		AddFixedField("b", 8).
		Build()
	f, err := layout.GetFieldByBitOffset(12) // inside field b [8,16)
	if err != nil || f.Name != "b" {
		t.Errorf("expected field 'b', got %v err=%v", f, err)
	}
}

func TestLayout_GetFieldByName_NotFound(t *testing.T) {
	layout, _ := NewBuilder().Build()
	_, err := layout.GetFieldByName("missing")
	var e *ErrFieldNotFound
	if !errors.As(err, &e) {
		t.Errorf("expected ErrFieldNotFound, got %v", err)
	}
}

func TestBuilder_Chaining_StickyError(t *testing.T) {
	// Once an error is recorded, subsequent calls are no-ops.
	_, err := NewBuilder().
		AddFixedField("", 8). // error: empty name
		AddFixedField("b", 8).
		Build()
	var e *ErrEmptyName
	if !errors.As(err, &e) {
		t.Errorf("expected sticky ErrEmptyName, got %v", err)
	}
}

func TestBuilder_NestedLayout(t *testing.T) {
	inner, _ := NewBuilder().AddFixedField("x", 16).Build()
	outer, err := NewBuilder().
		AddFixedField("hdr", 8).
		AddNestedLayout("body", inner).
		Build()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if outer.TotalBitLength() != 24 {
		t.Errorf("expected 24 total bits, got %d", outer.TotalBitLength())
	}
	f, _ := outer.GetFieldByName("body")
	if f.Nested != inner {
		t.Error("nested layout pointer not preserved")
	}
}
