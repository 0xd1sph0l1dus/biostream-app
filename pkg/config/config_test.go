package config

import (
	"testing"
	"time"
)

func TestString(t *testing.T) {
	if got := String("BIO_TEST_MISSING", "def"); got != "def" {
		t.Errorf("missing => %q, want def", got)
	}
	t.Setenv("BIO_TEST_S", "value")
	if got := String("BIO_TEST_S", "def"); got != "value" {
		t.Errorf("set => %q, want value", got)
	}
}

func TestIntBoolDuration(t *testing.T) {
	if got := Int("BIO_TEST_I", 7); got != 7 {
		t.Errorf("default int = %d, want 7", got)
	}
	t.Setenv("BIO_TEST_I", "42")
	if got := Int("BIO_TEST_I", 7); got != 42 {
		t.Errorf("int = %d, want 42", got)
	}
	t.Setenv("BIO_TEST_I", "notanint")
	if got := Int("BIO_TEST_I", 7); got != 7 {
		t.Errorf("bad int should fall back to default, got %d", got)
	}

	t.Setenv("BIO_TEST_B", "true")
	if !Bool("BIO_TEST_B", false) {
		t.Error("bool = false, want true")
	}

	t.Setenv("BIO_TEST_D", "1500ms")
	if got := Duration("BIO_TEST_D", time.Second); got != 1500*time.Millisecond {
		t.Errorf("duration = %v, want 1.5s", got)
	}
}

func TestRequire(t *testing.T) {
	if _, err := Require("BIO_TEST_REQ_MISSING"); err == nil {
		t.Error("expected error for missing required var")
	}
	t.Setenv("BIO_TEST_REQ", "x")
	if v, err := Require("BIO_TEST_REQ"); err != nil || v != "x" {
		t.Errorf("got %q, %v", v, err)
	}
}
