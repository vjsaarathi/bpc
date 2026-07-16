package bpc

import (
	"errors"
	"testing"
)

func TestBitReader_MSBFirst(t *testing.T) {
	// Spec example: read 4 MSBs of 0xAB (= 0b10101011) → 0x0A (= 0b1010)
	r := NewBitReader([]byte{0xAB})
	got, err := r.ReadBits(4)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != 0x0A {
		t.Errorf("expected 0x0A, got 0x%X", got)
	}
}

func TestBitReader_NextNibble(t *testing.T) {
	// After reading 4 bits of 0xAB, next 4 bits should be 0x0B (= 0b1011)
	r := NewBitReader([]byte{0xAB})
	r.ReadBits(4) // discard first nibble
	got, err := r.ReadBits(4)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != 0x0B {
		t.Errorf("expected 0x0B, got 0x%X", got)
	}
}

func TestBitReader_CrossByteRead(t *testing.T) {
	// Spec: [0x0F, 0xF0], offset 4, read 8 → 0xFF
	// 0x0F = 0b00001111, 0xF0 = 0b11110000
	// bits 4-11: 1111 1111 = 0xFF
	r := NewBitReaderAt([]byte{0x0F, 0xF0}, 4)
	got, err := r.ReadBits(8)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != 0xFF {
		t.Errorf("expected 0xFF, got 0x%X", got)
	}
}

func TestBitReader_FullByte(t *testing.T) {
	r := NewBitReader([]byte{0xCA})
	got, err := r.ReadBits(8)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != 0xCA {
		t.Errorf("expected 0xCA, got 0x%X", got)
	}
}

func TestBitReader_Zero(t *testing.T) {
	r := NewBitReader([]byte{0xFF})
	got, err := r.ReadBits(0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != 0 {
		t.Errorf("expected 0, got %d", got)
	}
}

func TestBitReader_TooLarge(t *testing.T) {
	r := NewBitReader([]byte{0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF})
	_, err := r.ReadBits(65)
	var e *ErrReadTooLarge
	if !errors.As(err, &e) {
		t.Errorf("expected ErrReadTooLarge, got %v", err)
	}
}

func TestBitReader_UnexpectedEOF(t *testing.T) {
	r := NewBitReader([]byte{0xFF}) // 8 bits
	_, err := r.ReadBits(9)
	var e *ErrUnexpectedEOF
	if !errors.As(err, &e) {
		t.Errorf("expected ErrUnexpectedEOF, got %v", err)
	}
}

func TestBitReader_Remaining(t *testing.T) {
	r := NewBitReader([]byte{0xFF, 0x00}) // 16 bits
	if r.Remaining() != 16 {
		t.Errorf("expected 16 remaining, got %d", r.Remaining())
	}
	r.ReadBits(4)
	if r.Remaining() != 12 {
		t.Errorf("expected 12 remaining, got %d", r.Remaining())
	}
}

func TestBitReader_MultiByteSequential(t *testing.T) {
	// Read all 16 bits of two bytes sequentially.
	data := []byte{0xDE, 0xAD}
	r := NewBitReader(data)
	hi, _ := r.ReadBits(8)
	lo, _ := r.ReadBits(8)
	if hi != 0xDE || lo != 0xAD {
		t.Errorf("expected 0xDE, 0xAD; got 0x%X, 0x%X", hi, lo)
	}
}

func TestReadBitsAt_StatelessHelper(t *testing.T) {
	data := []byte{0b10101100, 0b01110000}
	// Read first 4 bits: 0b1010 = 0xA
	v, err := ReadBitsAt(data, 0, 4)
	if err != nil || v != 0xA {
		t.Errorf("expected 0xA, got 0x%X, err=%v", v, err)
	}
	// Read next 4 bits (offset 4): 0b1100 = 0xC
	v, err = ReadBitsAt(data, 4, 4)
	if err != nil || v != 0xC {
		t.Errorf("expected 0xC, got 0x%X, err=%v", v, err)
	}
}
