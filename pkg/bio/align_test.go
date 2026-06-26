package bio

import "testing"

func newTestIndex(t *testing.T) *Index {
	t.Helper()
	ref := GenerateReference("chrT", 5000, 42)
	return BuildIndex(ref, 14)
}

func TestAlignPerfectForward(t *testing.T) {
	idx := newTestIndex(t)
	ref := idx.Reference()
	const pos = 1234
	read := make([]byte, 120)
	copy(read, ref.Seq[pos:pos+120])

	al := NewAligner(idx, 0.8).Align("r1", read)
	if !al.Mapped {
		t.Fatal("expected read to map")
	}
	if al.Pos != pos {
		t.Errorf("pos = %d, want %d", al.Pos, pos)
	}
	if al.Strand != '+' {
		t.Errorf("strand = %c, want +", al.Strand)
	}
	if al.Matches != 120 {
		t.Errorf("matches = %d, want 120", al.Matches)
	}
	if al.MapQ != 60 {
		t.Errorf("mapq = %d, want 60 for a perfect match", al.MapQ)
	}
}

func TestAlignReverseStrand(t *testing.T) {
	idx := newTestIndex(t)
	ref := idx.Reference()
	const pos = 2000
	seg := make([]byte, 100)
	copy(seg, ref.Seq[pos:pos+100])
	read := ReverseComplement(seg)

	al := NewAligner(idx, 0.8).Align("r2", read)
	if !al.Mapped || al.Strand != '-' {
		t.Fatalf("expected mapped on - strand, got mapped=%v strand=%c", al.Mapped, al.Strand)
	}
	if al.Pos != pos {
		t.Errorf("pos = %d, want %d", al.Pos, pos)
	}
}

func TestAlignUnmapped(t *testing.T) {
	idx := newTestIndex(t)
	// A low-complexity read extremely unlikely to occur in a random reference.
	read := []byte("TTTTTTTTTTTTTTTTTTTTGGGGGGGGGGGGGGGGGGGGCCCCCCCCCCCCCCCCCCCCAAAAAAAAAAAAAAAAAAAA")
	al := NewAligner(idx, 0.9).Align("r3", read)
	if al.Mapped {
		t.Errorf("expected unmapped, got pos=%d score=%d matches=%d", al.Pos, al.Score, al.Matches)
	}
}
