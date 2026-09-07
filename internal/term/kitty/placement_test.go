package kitty

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func TestHeightLimitedCoverPreservesCellAspectRatio(t *testing.T) {
	w, h := ComputeCoverPlacementSize(200, 40, 10, 600, 600)
	if w != 20 || h != 10 {
		t.Fatalf("expected 20x10, got %dx%d", w, h)
	}
}

func TestInlineImageOccupiesItsPlaceholderGrid(t *testing.T) {
	got := Inline("aGVsbG8=", CoverImageID, 3, 2, true)
	lines := strings.Split(got, "\n")
	if len(lines) != 2 || ansi.StringWidth(lines[0]) != 3 || ansi.StringWidth(lines[1]) != 3 {
		t.Fatalf("inline image dimensions = %d lines, widths %d/%d", len(lines), ansi.StringWidth(lines[0]), ansi.StringWidth(lines[1]))
	}
	if !strings.Contains(got, "U=1") || !strings.Contains(got, "q=2") {
		t.Fatal("inline image is not a quiet virtual placement")
	}
}

func TestInlineImageCanReuseAnExistingTransfer(t *testing.T) {
	got := Inline("aGVsbG8=", CoverImageID, 3, 2, false)
	if strings.Contains(got, "a=T") || strings.Contains(got, "aGVsbG8=") {
		t.Fatal("reused inline image retransmitted its PNG")
	}
	lines := strings.Split(got, "\n")
	if len(lines) != 2 || ansi.StringWidth(lines[0]) != 3 {
		t.Fatal("reused image lost its placeholder grid")
	}
}
