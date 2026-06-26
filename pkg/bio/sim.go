package bio

import (
	"fmt"
	"math/rand"
)

// GenerateReference builds a deterministic pseudo-random reference sequence.
func GenerateReference(name string, length int, seed int64) *Reference {
	rng := rand.New(rand.NewSource(seed))
	const bases = "ACGT"
	seq := make([]byte, length)
	for i := range seq {
		seq[i] = bases[rng.Intn(4)]
	}
	return &Reference{Name: name, Seq: seq}
}

// SampleReads draws n reads of readLen bases from ref, applying a per-base
// mutation rate and placing roughly half of them on the reverse strand. The
// read ID encodes the true origin (position and strand) so results can be
// checked. The process is deterministic for a given seed.
func SampleReads(ref *Reference, n, readLen int, mutationRate float64, seed int64) []Record {
	rng := rand.New(rand.NewSource(seed))
	const bases = "ACGT"
	if readLen > len(ref.Seq) {
		readLen = len(ref.Seq)
	}
	recs := make([]Record, 0, n)
	for i := 0; i < n; i++ {
		pos := 0
		if len(ref.Seq) > readLen {
			pos = rng.Intn(len(ref.Seq) - readLen + 1)
		}
		seg := make([]byte, readLen)
		copy(seg, ref.Seq[pos:pos+readLen])
		for j := range seg {
			if rng.Float64() < mutationRate {
				seg[j] = bases[rng.Intn(4)]
			}
		}
		strand := byte('+')
		if rng.Intn(2) == 0 {
			seg = ReverseComplement(seg)
			strand = '-'
		}
		qual := make([]byte, readLen)
		for j := range qual {
			qual[j] = 'I' // Phred 40
		}
		recs = append(recs, Record{
			ID:   fmt.Sprintf("read%06d_%s_%d_%c", i, ref.Name, pos, strand),
			Seq:  seg,
			Qual: qual,
		})
	}
	return recs
}
