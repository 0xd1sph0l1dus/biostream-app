package bio

import (
	"bufio"
	"fmt"
	"io"
)

const alignmentTSVHeader = "read_id\tref\tpos\tstrand\tscore\tmatches\tlength\tmapq\tmapped"

// Summary aggregates alignment statistics for a shard or a whole sample.
type Summary struct {
	Total    int64 `json:"total"`
	Mapped   int64 `json:"mapped"`
	Unmapped int64 `json:"unmapped"`
}

// Add merges another summary into the receiver.
func (s *Summary) Add(o Summary) {
	s.Total += o.Total
	s.Mapped += o.Mapped
	s.Unmapped += o.Unmapped
}

// MappedFraction returns the fraction of reads that mapped (0 when empty).
func (s Summary) MappedFraction() float64 {
	if s.Total == 0 {
		return 0
	}
	return float64(s.Mapped) / float64(s.Total)
}

// WriteAlignmentsTSV writes alignments as a tab-separated table with a header
// and returns the corresponding summary.
func WriteAlignmentsTSV(w io.Writer, als []Alignment) (Summary, error) {
	bw := bufio.NewWriter(w)
	var sum Summary
	if _, err := fmt.Fprintln(bw, alignmentTSVHeader); err != nil {
		return sum, err
	}
	for _, a := range als {
		mapped := 0
		if a.Mapped {
			mapped = 1
			sum.Mapped++
		} else {
			sum.Unmapped++
		}
		sum.Total++
		if _, err := fmt.Fprintf(bw, "%s\t%s\t%d\t%c\t%d\t%d\t%d\t%d\t%d\n",
			a.ReadID, a.RefName, a.Pos, a.Strand, a.Score, a.Matches, a.Length, a.MapQ, mapped); err != nil {
			return sum, err
		}
	}
	return sum, bw.Flush()
}
