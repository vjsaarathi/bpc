package bpc

import (
	"errors"
	"testing"
)

// --- Happy path ---

func TestResolve_AllFixed_ReturnsSelf(t *testing.T) {
	layout, _ := NewBuilder().AddFixedField("a", 8).Build()
	resolved, err := layout.Resolve([]byte{0xFF})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// Fast path: same pointer is returned.
	if resolved != layout {
		t.Error("expected same layout pointer for all-fixed layout")
	}
}

func TestResolve_PayloadLength_Bytes(t *testing.T) {
	// Spec Scenario 1:
	// Layout: length (8 bits), data (variable, derived from length in Bytes)
	// Payload: [0x03, 0xAA, 0xBB, 0xCC]
	// Expected: length=8bits@0, data=24bits@8, total=32bits
	layout, _ := NewBuilder().
		AddFixedField("length", 8).
		AddVariableField("data", "length", UnitBytes).
		Build()

	resolved, err := layout.Resolve([]byte{0x03, 0xAA, 0xBB, 0xCC})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resolved == layout {
		t.Error("Resolve should return a new layout instance")
	}

	fl, _ := resolved.GetFieldByName("length")
	fd, _ := resolved.GetFieldByName("data")

	if fl.BitOffset != 0 || fl.BitWidth() != 8 {
		t.Errorf("length: want offset=0 width=8, got offset=%d width=%d", fl.BitOffset, fl.BitWidth())
	}
	if fd.BitOffset != 8 || fd.BitWidth() != 24 {
		t.Errorf("data: want offset=8 width=24, got offset=%d width=%d", fd.BitOffset, fd.BitWidth())
	}
	if resolved.TotalBitLength() != 32 {
		t.Errorf("expected total 32 bits, got %d", resolved.TotalBitLength())
	}
	if !resolved.IsResolved() {
		t.Error("resolved layout should report IsResolved() == true")
	}
}

func TestResolve_PayloadLength_Bits(t *testing.T) {
	// len=2 bits in data field (UnitBits), payload=2 bits wide.
	// data = [0x80] = 0b10000000 → len reads top 2 bits = 0b10 = 2
	// payload width = 2 bits
	layout, _ := NewBuilder().
		AddFixedField("len", 2).
		AddVariableField("payload", "len", UnitBits).
		Build()

	resolved, err := layout.Resolve([]byte{0b10100000})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	fp, _ := resolved.GetFieldByName("payload")
	if fp.BitWidth() != 2 {
		t.Errorf("expected payload width 2, got %d", fp.BitWidth())
	}
}

func TestResolve_MatrixSuccess(t *testing.T) {
	// From behavioral matrix: len=2, payload depends on len in bytes.
	// Data = [0x02, 0xFF, 0xFF] → payload width = 16 bits.
	layout, _ := NewBuilder().
		AddFixedField("len", 8).
		AddVariableField("payload", "len", UnitBytes).
		Build()

	resolved, err := layout.Resolve([]byte{0x02, 0xFF, 0xFF})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	fp, _ := resolved.GetFieldByName("payload")
	if fp.BitWidth() != 16 {
		t.Errorf("expected 16 bits, got %d", fp.BitWidth())
	}
}

func TestResolve_DoesNotMutateOriginal(t *testing.T) {
	layout, _ := NewBuilder().
		AddFixedField("len", 8).
		AddVariableField("payload", "len", UnitBytes).
		Build()

	before := layout.Fields()
	layout.Resolve([]byte{0x02, 0xAA, 0xBB})
	after := layout.Fields()

	if before[1].Width.Kind != after[1].Width.Kind {
		t.Error("Resolve mutated the original layout's variable field")
	}
}

func TestResolve_MultipleTimesOnSameLayout(t *testing.T) {
	// Layouts are templates; the same layout should be resolvable with different
	// payloads.
	layout, _ := NewBuilder().
		AddFixedField("len", 8).
		AddVariableField("data", "len", UnitBytes).
		Build()

	r1, _ := layout.Resolve([]byte{0x01, 0xFF})
	r2, _ := layout.Resolve([]byte{0x03, 0xFF, 0xFF, 0xFF})

	d1, _ := r1.GetFieldByName("data")
	d2, _ := r2.GetFieldByName("data")

	if d1.BitWidth() != 8 {
		t.Errorf("r1: expected 8 bits, got %d", d1.BitWidth())
	}
	if d2.BitWidth() != 24 {
		t.Errorf("r2: expected 24 bits, got %d", d2.BitWidth())
	}
}

// --- Error cases ---

func TestResolve_InsufficientData(t *testing.T) {
	// Matrix: len=5 bits, payload depends on len. Data=[0x05, 0x00]
	// Source field 'len' is at offset=0 width=8; data has only 2 bytes (16 bits).
	// The source field itself is readable, but the *resolved payload* would need
	// 5*8=40 bits beyond offset 8, and we only have 8 remaining bits.
	// However, the spec error is that data is too short to *read the source field*.
	// Let's construct a case where source field itself is cut off.

	// len is 16 bits but data only has 1 byte.
	layout, _ := NewBuilder().
		AddFixedField("len", 16).
		AddVariableField("payload", "len", UnitBytes).
		Build()

	_, err := layout.Resolve([]byte{0x01}) // only 8 bits; len needs 16
	var e *ErrInsufficientData
	if !errors.As(err, &e) {
		t.Errorf("expected ErrInsufficientData, got %v", err)
	}
}

func TestResolve_ZeroWidth(t *testing.T) {
	// Matrix: len=0, payload depends on len. Data=[0x00]
	layout, _ := NewBuilder().
		AddFixedField("len", 8).
		AddVariableField("payload", "len", UnitBytes).
		Build()

	_, err := layout.Resolve([]byte{0x00})
	var e *ErrResolvedZeroWidth
	if !errors.As(err, &e) {
		t.Errorf("expected ErrResolvedZeroWidth, got %v", err)
	}
}

func TestResolve_MultipleVariableFields(t *testing.T) {
	// hdr_len (8) → hdr (variable in bytes)
	// body_len (8) → body (variable in bytes)
	// Payload: [0x01, 0xAA, 0x02, 0xBB, 0xCC]
	layout, _ := NewBuilder().
		AddFixedField("hdr_len", 8).
		AddVariableField("hdr", "hdr_len", UnitBytes).
		AddFixedField("body_len", 8).
		AddVariableField("body", "body_len", UnitBytes).
		Build()

	data := []byte{0x01, 0xAA, 0x02, 0xBB, 0xCC}
	resolved, err := layout.Resolve(data)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	hdr, _ := resolved.GetFieldByName("hdr")
	bodyLen, _ := resolved.GetFieldByName("body_len")
	body, _ := resolved.GetFieldByName("body")

	// hdr_len @0 w8, hdr @8 w8(1byte), body_len @16 w8, body @24 w16(2bytes)
	if hdr.BitWidth() != 8 || hdr.BitOffset != 8 {
		t.Errorf("hdr: want width=8@8, got width=%d@%d", hdr.BitWidth(), hdr.BitOffset)
	}
	if bodyLen.BitOffset != 16 {
		t.Errorf("body_len: want offset=16, got %d", bodyLen.BitOffset)
	}
	if body.BitWidth() != 16 || body.BitOffset != 24 {
		t.Errorf("body: want width=16@24, got width=%d@%d", body.BitWidth(), body.BitOffset)
	}
	if resolved.TotalBitLength() != 40 {
		t.Errorf("expected total 40 bits, got %d", resolved.TotalBitLength())
	}
}
