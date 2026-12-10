package common

import "testing"

func TestPagination_Compiles(t *testing.T) {
	_ = Pagination{}
}

func TestNormalizePage(t *testing.T) {
	if got := NormalizePage(0); got != 1 {
		t.Fatalf("NormalizePage(0)=%d, want 1", got)
	}
	if got := NormalizePage(-10); got != 1 {
		t.Fatalf("NormalizePage(-10)=%d, want 1", got)
	}
	if got := NormalizePage(7); got != 7 {
		t.Fatalf("NormalizePage(7)=%d, want 7", got)
	}
}

func TestNormalizePerPage(t *testing.T) {
	if got := NormalizePerPage(0); got != 20 {
		t.Fatalf("NormalizePerPage(0)=%d, want 20", got)
	}
	if got := NormalizePerPage(-1); got != 20 {
		t.Fatalf("NormalizePerPage(-1)=%d, want 20", got)
	}
	if got := NormalizePerPage(50); got != 50 {
		t.Fatalf("NormalizePerPage(50)=%d, want 50", got)
	}
	if got := NormalizePerPage(200); got != 100 {
		t.Fatalf("NormalizePerPage(200)=%d, want 100", got)
	}
}
