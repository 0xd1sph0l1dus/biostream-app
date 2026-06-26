package bio

import (
	"bufio"
	"fmt"
	"io"
	"strings"
)

// Reference is a single named DNA sequence (one FASTA record).
type Reference struct {
	Name string
	Seq  []byte
}

// Index is a k-mer seed index over a Reference: it maps every k-mer found in
// the reference to the list of positions where it occurs.
type Index struct {
	K     int
	ref   *Reference
	seeds map[uint64][]int32
}

// BuildIndex builds a k-mer index for the given reference.
func BuildIndex(ref *Reference, k int) *Index {
	idx := &Index{K: k, ref: ref, seeds: make(map[uint64][]int32)}
	seq := ref.Seq
	for i := 0; i+k <= len(seq); i++ {
		code, ok := kmerCode(seq[i : i+k])
		if !ok {
			continue
		}
		idx.seeds[code] = append(idx.seeds[code], int32(i))
	}
	return idx
}

// Reference returns the indexed reference.
func (idx *Index) Reference() *Reference { return idx.ref }

// ReadFASTA reads the first record of a FASTA stream into a Reference
// (BioStream uses single-sequence references for simplicity).
func ReadFASTA(r io.Reader) (*Reference, error) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 1024*1024), 64*1024*1024)
	var name string
	var seq []byte
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		if line[0] == '>' {
			if name != "" {
				break // stop at the second record
			}
			if fields := strings.Fields(line[1:]); len(fields) > 0 {
				name = fields[0]
			} else {
				name = "reference"
			}
			continue
		}
		seq = append(seq, []byte(line)...)
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("read fasta: %w", err)
	}
	if name == "" || len(seq) == 0 {
		return nil, fmt.Errorf("read fasta: no record found")
	}
	return &Reference{Name: name, Seq: seq}, nil
}

// WriteFASTA writes a reference as FASTA with 70-column line wrapping.
func WriteFASTA(w io.Writer, ref *Reference) error {
	bw := bufio.NewWriter(w)
	if _, err := fmt.Fprintf(bw, ">%s\n", ref.Name); err != nil {
		return err
	}
	const width = 70
	for i := 0; i < len(ref.Seq); i += width {
		end := i + width
		if end > len(ref.Seq) {
			end = len(ref.Seq)
		}
		if _, err := fmt.Fprintf(bw, "%s\n", ref.Seq[i:end]); err != nil {
			return err
		}
	}
	return bw.Flush()
}
