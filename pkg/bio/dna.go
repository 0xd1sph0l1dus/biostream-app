// Package bio implements the compute core of BioStream: FASTQ parsing,
// reference indexing and a pedagogical seed-and-extend aligner.
//
// It depends only on the standard library so it can be studied, tested and
// reused in isolation (no I/O, no cloud, no Kubernetes).
package bio

const (
	baseA       byte = 0
	baseC       byte = 1
	baseG       byte = 2
	baseT       byte = 3
	baseInvalid byte = 0xFF
)

// encodeBase maps a nucleotide to its 2-bit code, or baseInvalid for anything
// that is not A/C/G/T (e.g. the ambiguity code N).
func encodeBase(b byte) byte {
	switch b {
	case 'A', 'a':
		return baseA
	case 'C', 'c':
		return baseC
	case 'G', 'g':
		return baseG
	case 'T', 't':
		return baseT
	default:
		return baseInvalid
	}
}

// complementBase returns the Watson-Crick complement of a nucleotide.
func complementBase(b byte) byte {
	switch b {
	case 'A', 'a':
		return 'T'
	case 'C', 'c':
		return 'G'
	case 'G', 'g':
		return 'C'
	case 'T', 't':
		return 'A'
	default:
		return 'N'
	}
}

// equalBase reports whether two nucleotides match (case-insensitive).
// N (or any ambiguity code) never matches.
func equalBase(a, b byte) bool {
	ca, cb := encodeBase(a), encodeBase(b)
	if ca == baseInvalid || cb == baseInvalid {
		return false
	}
	return ca == cb
}

// ReverseComplement returns the reverse complement of a DNA sequence.
func ReverseComplement(seq []byte) []byte {
	out := make([]byte, len(seq))
	for i, b := range seq {
		out[len(seq)-1-i] = complementBase(b)
	}
	return out
}

// kmerCode packs a k-mer (k <= 31) into a uint64 using 2 bits per base.
// ok is false when the k-mer contains a non-ACGT base.
func kmerCode(seq []byte) (code uint64, ok bool) {
	for _, b := range seq {
		c := encodeBase(b)
		if c == baseInvalid {
			return 0, false
		}
		code = code<<2 | uint64(c)
	}
	return code, true
}
