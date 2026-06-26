package results

import "testing"

func TestStripHeader(t *testing.T) {
	got := string(stripHeader([]byte("header\nrow1\nrow2\n")))
	if got != "row1\nrow2\n" {
		t.Errorf("stripHeader = %q", got)
	}
	if stripHeader([]byte("only-header-no-newline")) != nil {
		t.Error("a single line with no newline should strip to nil")
	}
	if got := string(stripHeader([]byte("h\n"))); got != "" {
		t.Errorf("header-only = %q, want empty", got)
	}
}
