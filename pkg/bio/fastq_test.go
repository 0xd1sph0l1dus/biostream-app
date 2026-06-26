package bio

import (
	"bytes"
	"io"
	"strings"
	"testing"
)

func TestReaderRoundTrip(t *testing.T) {
	recs := []Record{
		{ID: "a", Seq: []byte("ACGT"), Qual: []byte("IIII")},
		{ID: "b", Seq: []byte("TTGGCC"), Qual: []byte("IIIIII")},
	}
	var buf bytes.Buffer
	if err := WriteFASTQ(&buf, recs); err != nil {
		t.Fatal(err)
	}
	fr := NewReader(&buf)
	var got []Record
	for {
		rec, err := fr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, rec)
	}
	if len(got) != 2 || got[0].ID != "a" || string(got[1].Seq) != "TTGGCC" {
		t.Fatalf("round trip mismatch: %+v", got)
	}
}

func TestPlanShardsByteRanges(t *testing.T) {
	ref := GenerateReference("c", 2000, 7)
	recs := SampleReads(ref, 10, 80, 0.0, 9)
	var buf bytes.Buffer
	if err := WriteFASTQ(&buf, recs); err != nil {
		t.Fatal(err)
	}
	data := buf.Bytes()

	plan, err := PlanShards(bytes.NewReader(data), 3)
	if err != nil {
		t.Fatal(err)
	}
	if plan.TotalReads != 10 {
		t.Fatalf("total reads = %d, want 10", plan.TotalReads)
	}
	if int64(len(data)) != plan.TotalBytes {
		t.Fatalf("total bytes = %d, want %d", plan.TotalBytes, len(data))
	}
	if len(plan.Shards) != 4 { // 3+3+3+1
		t.Fatalf("shards = %d, want 4", len(plan.Shards))
	}

	// Each shard's byte slice must parse into exactly Reads records.
	var seen int64
	for _, s := range plan.Shards {
		slice := data[s.ByteStart:s.ByteEnd]
		fr := NewReader(bytes.NewReader(slice))
		var n int64
		for {
			if _, err := fr.Next(); err == io.EOF {
				break
			} else if err != nil {
				t.Fatalf("shard %d parse: %v", s.Index, err)
			}
			n++
		}
		if n != s.Reads {
			t.Fatalf("shard %d parsed %d reads, want %d", s.Index, n, s.Reads)
		}
		seen += n
	}
	if seen != 10 {
		t.Fatalf("parsed %d reads across shards, want 10", seen)
	}
}

func TestReadFASTA(t *testing.T) {
	in := ">chr1 some description\nACGTACGT\nTTTT\n>chr2\nGGGG\n"
	ref, err := ReadFASTA(strings.NewReader(in))
	if err != nil {
		t.Fatal(err)
	}
	if ref.Name != "chr1" {
		t.Errorf("name = %q, want chr1", ref.Name)
	}
	if string(ref.Seq) != "ACGTACGTTTTT" {
		t.Errorf("seq = %q, want ACGTACGTTTTT", string(ref.Seq))
	}
}
