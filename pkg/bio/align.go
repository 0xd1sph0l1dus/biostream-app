package bio

// Alignment is the result of mapping a single read against the reference.
type Alignment struct {
	ReadID  string
	RefName string
	Pos     int  // 0-based reference start (-1 when unmapped)
	Strand  byte // '+' or '-'
	Score   int
	Matches int
	Length  int
	MapQ    int
	Mapped  bool
}

// Aligner maps reads against an indexed reference using seed-and-extend.
//
// Algorithm (ungapped):
//  1. extract every k-mer of the read and look it up in the index;
//  2. each hit votes for a diagonal (refPos - readOffset);
//  3. the best-supported diagonal is scored by ungapped extension
//     (+1 match, -1 mismatch) over the full read length;
//  4. both the forward read and its reverse complement are tried.
type Aligner struct {
	idx         *Index
	minIdentity float64
	seedStride  int
}

// NewAligner builds an aligner. minIdentity is the fraction of matching bases
// required to consider a read mapped (defaults to 0.8 when <= 0).
func NewAligner(idx *Index, minIdentity float64) *Aligner {
	if minIdentity <= 0 {
		minIdentity = 0.8
	}
	return &Aligner{idx: idx, minIdentity: minIdentity, seedStride: 1}
}

// Align maps a single read and returns its best alignment.
func (a *Aligner) Align(readID string, read []byte) Alignment {
	fwd := a.alignStrand(read, '+')
	rev := a.alignStrand(ReverseComplement(read), '-')

	best := fwd
	if rev.Score > best.Score {
		best = rev
	}
	best.ReadID = readID
	best.RefName = a.idx.ref.Name
	best.Length = len(read)

	if best.Length > 0 && best.Matches > 0 {
		identity := float64(best.Matches) / float64(best.Length)
		best.Mapped = identity >= a.minIdentity
		if best.Mapped {
			q := int((2*identity - 1) * 60)
			if q < 0 {
				q = 0
			} else if q > 60 {
				q = 60
			}
			best.MapQ = q
		}
	}
	if !best.Mapped {
		best.Pos = -1
		best.MapQ = 0
	}
	return best
}

func (a *Aligner) alignStrand(read []byte, strand byte) Alignment {
	k := a.idx.K
	al := Alignment{Strand: strand, Pos: -1}
	if len(read) < k {
		return al
	}

	// Vote for candidate diagonals: diag = refPos - readOffset.
	votes := make(map[int]int)
	for i := 0; i+k <= len(read); i += a.seedStride {
		code, ok := kmerCode(read[i : i+k])
		if !ok {
			continue
		}
		for _, p := range a.idx.seeds[code] {
			votes[int(p)-i]++
		}
	}
	if len(votes) == 0 {
		return al
	}

	// Pick the best-supported diagonal, breaking ties on the smaller diagonal
	// so the result is deterministic regardless of map iteration order.
	bestDiag, bestVotes := 0, -1
	for d, v := range votes {
		if v > bestVotes || (v == bestVotes && d < bestDiag) {
			bestVotes, bestDiag = v, d
		}
	}

	score, matches := a.scoreDiagonal(read, bestDiag)
	al.Pos = bestDiag
	al.Score = score
	al.Matches = matches
	return al
}

// scoreDiagonal scores an ungapped alignment of read placed at reference
// offset diag. Out-of-bounds positions are penalised as mismatches.
func (a *Aligner) scoreDiagonal(read []byte, diag int) (score, matches int) {
	ref := a.idx.ref.Seq
	for i := 0; i < len(read); i++ {
		rp := diag + i
		if rp < 0 || rp >= len(ref) {
			score--
			continue
		}
		if equalBase(read[i], ref[rp]) {
			score++
			matches++
		} else {
			score--
		}
	}
	return score, matches
}
