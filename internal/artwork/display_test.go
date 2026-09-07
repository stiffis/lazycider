package artwork

import (
	"image"
	"image/color"
	"strings"
	"testing"
	"time"
)

func TestBlockArtworkUsesRequestedCellSize(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	img.Set(0, 0, color.RGBA{R: 255, A: 255})
	display := &Display{Image: img}
	got := display.Blocks(3, 2)
	if len(strings.Split(got, "\n")) != 2 || strings.Count(got, "▀") != 6 {
		t.Fatalf("unexpected block image: %q", got)
	}
	if cached := display.Blocks(3, 2); cached != got {
		t.Fatal("cached block image changed")
	}
}

func TestInlineTransferExpiresAfterPaintGracePeriod(t *testing.T) {
	display := &Display{}
	now := time.Unix(10, 0)
	if !display.InlineTransferNeeded("cover", "10x5", now) {
		t.Fatal("first frame did not request an image transfer")
	}
	if !display.InlineTransferNeeded("cover", "10x5", now.Add(100*time.Millisecond)) {
		t.Fatal("transfer grace period ended before the renderer could paint")
	}
	if display.InlineTransferNeeded("cover", "10x5", now.Add(time.Second)) {
		t.Fatal("settled frame requested the same image transfer")
	}
	if !display.InlineTransferNeeded("cover", "20x10", now.Add(time.Second)) {
		t.Fatal("resized placement did not request a fresh transfer")
	}
	if !display.InlineTransferNeeded("cover", "10x5", now.Add(2*time.Second)) {
		t.Fatal("returning to a previous size did not restore its placement")
	}
	if !display.InlineTransferNeeded("playlist", "10x5", now.Add(2*time.Second)) {
		t.Fatal("a second image slot reused another slot's placement state")
	}
}

func TestTerminalRenderIsCached(t *testing.T) {
	display := &Display{}
	calls := 0
	build := func() string {
		calls++
		return "rendered"
	}
	if display.CachedRender("20x10", build) != "rendered" || display.CachedRender("20x10", build) != "rendered" || calls != 1 {
		t.Fatalf("render builder ran %d times", calls)
	}
}
