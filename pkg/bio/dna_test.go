package bio

import "testing"

func TestReverseComplement(t *testing.T) {
	cases := map[string]string{
		"ACGT":  "ACGT",
		"AAAA":  "TTTT",
		"GGGG":  "CCCC",
		"ACGTN": "NACGT",
		"":      "",
	}
	for in, want := range cases {
		if got := string(ReverseComplement([]byte(in))); got != want {
			t.Errorf("ReverseComplement(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestKmerCode(t *testing.T) {
	if _, ok := kmerCode([]byte("ACGN")); ok {
		t.Error("kmerCode should reject N")
	}
	c1, ok1 := kmerCode([]byte("AAAA"))
	c2, ok2 := kmerCode([]byte("AAAC"))
	if !ok1 || !ok2 {
		t.Fatal("valid kmers should encode")
	}
	if c1 != 0 {
		t.Errorf("AAAA should encode to 0, got %d", c1)
	}
	if c1 == c2 {
		t.Errorf("distinct kmers collided: %d == %d", c1, c2)
	}
}

func TestEqualBase(t *testing.T) {
	if !equalBase('a', 'A') {
		t.Error("a should equal A")
	}
	if equalBase('N', 'N') {
		t.Error("N must never match")
	}
}
