package manager

import (
	"math/rand/v2"
	"pull/internal/unit"
)

// Chunk is the half-open byte range [Start, End) of the remote file.
// End is -1 when the total size is unknown (single-stream download).
type Chunk struct {
	Start unit.DataSize `json:"start"`
	Done  unit.DataSize `json:"done"`
	End   unit.DataSize `json:"end"`
}

// Len returns the chunk length, or -1 when unknown.
func (c Chunk) Len() unit.DataSize {
	if c.End < 0 {
		return -1
	}
	return c.End - c.Start
}

// planChunks splits a file of the given size into chunks whose sizes are drawn
// uniformly at random from [lo, hi]. Only the last chunk may be smaller than
// lo (it is whatever remains).
//
// Servers without range support, and files of unknown size, get a single
// chunk covering the whole file.
func planChunks(size unit.DataSize, ranges bool, lo, hi unit.DataSize) []Chunk {
	switch {
	case size == 0:
		return nil
	case size < 0 || !ranges:
		return []Chunk{{Start: 0, End: size}}
	}

	effLo, effHi := int64(lo), int64(hi)
	if target := int64(size / 100); target > effHi && effHi > 0 {
		effLo = (effLo * target) / effHi
		if effLo > target {
			effLo = target
		}
		effHi = target
	}
	if effLo < 1 {
		effLo = 1
	}
	if effHi < effLo {
		effHi = effLo
	}

	var chunks []Chunk
	for off := unit.DataSize(0); off < size; {
		n := unit.DataSize(effLo + rand.Int64N(effHi-effLo+1))
		if rem := size - off; n > rem {
			n = rem
		}
		chunks = append(chunks, Chunk{
			Start: off,
			Done:  0,
			End:   off + n,
		})
		off += n
	}
	return chunks
}
