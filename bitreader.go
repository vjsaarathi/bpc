package bpc

// BitReader is a cursor-based view over a byte slice that can extract
// arbitrary-width unsigned integers using MSB-first (big-endian) bit ordering.
//
// A single BitReader instance is not thread-safe; create one reader per
// goroutine. Multiple readers sharing the same underlying []byte are safe
// because readers never mutate the data.
type BitReader struct {
	data      []byte
	bitOffset int // current read position in bits
}

// NewBitReader constructs a BitReader positioned at the start of data.
func NewBitReader(data []byte) *BitReader {
	return &BitReader{data: data}
}

// NewBitReaderAt constructs a BitReader positioned at startBit.
// This is useful when resolving nested layouts so the reader starts at the
// correct absolute offset within the global payload.
func NewBitReaderAt(data []byte, startBit int) *BitReader {
	return &BitReader{data: data, bitOffset: startBit}
}

// Offset returns the current bit offset of the reader.
func (r *BitReader) Offset() int {
	return r.bitOffset
}

// Remaining returns the number of bits left to read.
func (r *BitReader) Remaining() int {
	total := len(r.data) * 8
	if r.bitOffset >= total {
		return 0
	}
	return total - r.bitOffset
}

// ReadBits extracts the next n bits from the stream and advances the cursor by
// n bits.
//
// Bits are read MSB-first within each byte (big-endian).
// Returns ErrReadTooLarge if n > 64.
// Returns ErrUnexpectedEOF if fewer than n bits remain.
func (r *BitReader) ReadBits(n int) (uint64, error) {
	if n > 64 {
		return 0, &ErrReadTooLarge{N: n}
	}
	if n == 0 {
		return 0, nil
	}
	remaining := r.Remaining()
	if n > remaining {
		return 0, &ErrUnexpectedEOF{Requested: n, Remaining: remaining}
	}

	var result uint64
	bitsLeft := n
	pos := r.bitOffset

	for bitsLeft > 0 {
		byteIdx := pos / 8
		bitIdxInByte := pos % 8 // 0 = MSB of the byte

		// How many bits can we take from this byte starting at bitIdxInByte?
		avail := 8 - bitIdxInByte
		take := avail
		if take > bitsLeft {
			take = bitsLeft
		}

		// Extract 'take' bits from the current byte starting at bitIdxInByte.
		// Shift the byte right so the bits we want are at the LSB, then mask.
		shift := avail - take
		mask := byte((1 << take) - 1)
		bits := (r.data[byteIdx] >> shift) & mask

		result = (result << uint(take)) | uint64(bits)
		pos += take
		bitsLeft -= take
	}

	r.bitOffset = pos
	return result, nil
}

// ReadBitsAt extracts n bits starting at the given absolute bit offset without
// moving the reader's cursor. It is equivalent to creating a temporary reader
// at that offset.
func ReadBitsAt(data []byte, bitOffset, n int) (uint64, error) {
	r := NewBitReaderAt(data, bitOffset)
	return r.ReadBits(n)
}
