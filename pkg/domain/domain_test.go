package domain

import "testing"

func TestNewID(t *testing.T) {
	id := NewID()
	if len(id) != 36 {
		t.Fatalf("len = %d, want 36 (%q)", len(id), id)
	}
	for _, i := range []int{8, 13, 18, 23} {
		if id[i] != '-' {
			t.Errorf("expected '-' at index %d in %q", i, id)
		}
	}
	if id[14] != '4' {
		t.Errorf("expected version 4 nibble, got %c", id[14])
	}
	if NewID() == id {
		t.Error("two ids should differ")
	}
}

func TestSampleProgress(t *testing.T) {
	if got := SampleProgress(nil); got != 0 {
		t.Errorf("empty progress = %v, want 0", got)
	}
	shards := []Shard{
		{TotalReads: 100, DoneReads: 100},
		{TotalReads: 100, DoneReads: 50},
	}
	if got := SampleProgress(shards); got != 0.75 {
		t.Errorf("progress = %v, want 0.75", got)
	}
}

func TestAllShardsTerminal(t *testing.T) {
	mixed := []Shard{{Status: ShardCompleted}, {Status: ShardRunning}}
	if done, _, _ := AllShardsTerminal(mixed); done {
		t.Error("mixed shards should not be terminal")
	}

	allOK := []Shard{{Status: ShardCompleted}, {Status: ShardCompleted}}
	done, completed, failed := AllShardsTerminal(allOK)
	if !done || completed != 2 || failed != 0 {
		t.Errorf("got done=%v completed=%d failed=%d", done, completed, failed)
	}

	withFail := []Shard{{Status: ShardCompleted}, {Status: ShardFailed}}
	done, completed, failed = AllShardsTerminal(withFail)
	if !done || completed != 1 || failed != 1 {
		t.Errorf("got done=%v completed=%d failed=%d", done, completed, failed)
	}

	if done, _, _ := AllShardsTerminal(nil); done {
		t.Error("empty shard set should not be terminal")
	}
}
