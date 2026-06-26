package bio

import (
	"bufio"
	"fmt"
	"io"
	"strings"
)

// Record is a single FASTQ entry.
type Record struct {
	ID   string
	Seq  []byte
	Qual []byte
}

// Reader streams FASTQ records from an io.Reader with bounded memory.
type Reader struct {
	r    *bufio.Reader
	line int
}

// NewReader returns a FASTQ reader.
func NewReader(r io.Reader) *Reader {
	return &Reader{r: bufio.NewReaderSize(r, 64*1024)}
}

// Next returns the next record, or io.EOF at a clean end of stream.
func (fr *Reader) Next() (Record, error) {
	header, err := fr.readLine()
	if err != nil {
		return Record{}, err // io.EOF propagated at a record boundary
	}
	if len(header) == 0 || header[0] != '@' {
		return Record{}, fmt.Errorf("fastq: line %d: expected '@' header", fr.line)
	}
	seq, err := fr.readRequired("sequence")
	if err != nil {
		return Record{}, err
	}
	plus, err := fr.readRequired("separator")
	if err != nil {
		return Record{}, err
	}
	if len(plus) == 0 || plus[0] != '+' {
		return Record{}, fmt.Errorf("fastq: line %d: expected '+' separator", fr.line)
	}
	qual, err := fr.readRequired("quality")
	if err != nil {
		return Record{}, err
	}
	if len(qual) != len(seq) {
		return Record{}, fmt.Errorf("fastq: line %d: quality length %d != sequence length %d", fr.line, len(qual), len(seq))
	}
	id := header[1:]
	if sp := strings.IndexAny(id, " \t"); sp >= 0 {
		id = id[:sp]
	}
	return Record{ID: id, Seq: []byte(seq), Qual: []byte(qual)}, nil
}

func (fr *Reader) readLine() (string, error) {
	s, err := fr.r.ReadString('\n')
	if err != nil {
		if err == io.EOF && len(s) > 0 {
			fr.line++
			return trimEOL(s), nil
		}
		return "", err
	}
	fr.line++
	return trimEOL(s), nil
}

func (fr *Reader) readRequired(what string) (string, error) {
	s, err := fr.readLine()
	if err == io.EOF {
		return "", fmt.Errorf("fastq: line %d: truncated record, missing %s", fr.line, what)
	}
	if err != nil {
		return "", err
	}
	return s, nil
}

func trimEOL(s string) string {
	s = strings.TrimSuffix(s, "\n")
	s = strings.TrimSuffix(s, "\r")
	return s
}

// WriteFASTQ writes records in FASTQ format.
func WriteFASTQ(w io.Writer, recs []Record) error {
	bw := bufio.NewWriter(w)
	for _, r := range recs {
		if _, err := fmt.Fprintf(bw, "@%s\n%s\n+\n%s\n", r.ID, r.Seq, r.Qual); err != nil {
			return err
		}
	}
	return bw.Flush()
}

// ShardRange describes a contiguous slice of a FASTQ object, aligned on record
// boundaries, that a single worker will process via a ranged object read.
type ShardRange struct {
	Index     int   `json:"index"`
	ByteStart int64 `json:"byte_start"` // inclusive
	ByteEnd   int64 `json:"byte_end"`   // exclusive
	ReadStart int64 `json:"read_start"` // inclusive, 0-based
	ReadEnd   int64 `json:"read_end"`   // exclusive
	Reads     int64 `json:"reads"`
}

// ShardPlan is the full sharding of a FASTQ object into byte ranges.
type ShardPlan struct {
	TotalReads    int64        `json:"total_reads"`
	TotalBytes    int64        `json:"total_bytes"`
	ReadsPerShard int          `json:"reads_per_shard"`
	Shards        []ShardRange `json:"shards"`
}

// PlanShards scans a plain (uncompressed) FASTQ stream and splits it into byte
// ranges of readsPerShard records each. Because boundaries fall on record
// starts, each range can later be fetched independently with a ranged GET and
// parsed as a standalone FASTQ slice.
func PlanShards(r io.Reader, readsPerShard int) (ShardPlan, error) {
	if readsPerShard <= 0 {
		return ShardPlan{}, fmt.Errorf("plan shards: readsPerShard must be > 0")
	}
	br := bufio.NewReaderSize(r, 256*1024)
	plan := ShardPlan{ReadsPerShard: readsPerShard}
	var offset int64
	cur := ShardRange{Index: 0}
	for {
		n1, header, err := readRaw(br)
		if n1 == 0 && err == io.EOF {
			break // clean end of stream
		}
		if err != nil && err != io.EOF {
			return ShardPlan{}, fmt.Errorf("plan shards: %w", err)
		}
		if len(header) == 0 || header[0] != '@' {
			return ShardPlan{}, fmt.Errorf("plan shards: read %d: expected '@' header", plan.TotalReads)
		}
		n2, _, err2 := readRaw(br)
		n3, _, err3 := readRaw(br)
		n4, _, err4 := readRaw(br)
		if n2 == 0 || n3 == 0 || n4 == 0 ||
			badErr(err2) || badErr(err3) || badErr(err4) {
			return ShardPlan{}, fmt.Errorf("plan shards: read %d: truncated record", plan.TotalReads)
		}
		offset += int64(n1 + n2 + n3 + n4)
		plan.TotalReads++
		cur.Reads++
		cur.ReadEnd = plan.TotalReads
		cur.ByteEnd = offset
		if cur.Reads == int64(readsPerShard) {
			plan.Shards = append(plan.Shards, cur)
			cur = ShardRange{Index: len(plan.Shards), ByteStart: offset, ReadStart: plan.TotalReads}
		}
	}
	if cur.Reads > 0 {
		plan.Shards = append(plan.Shards, cur)
	}
	plan.TotalBytes = offset
	return plan, nil
}

func badErr(err error) bool { return err != nil && err != io.EOF }

// readRaw reads one line including its terminator and returns the number of
// bytes consumed and the line content without the trailing CR/LF.
func readRaw(br *bufio.Reader) (n int, line []byte, err error) {
	b, err := br.ReadBytes('\n')
	n = len(b)
	if len(b) > 0 && b[len(b)-1] == '\n' {
		b = b[:len(b)-1]
	}
	if len(b) > 0 && b[len(b)-1] == '\r' {
		b = b[:len(b)-1]
	}
	return n, b, err
}
