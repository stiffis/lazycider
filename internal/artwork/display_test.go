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

func TestRES10_DisplayCacheBounded(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	display := &Display{Image: img}
	now := time.Unix(10, 0)
	for i := 0; i < 100; i++ {
		w, h := 10+i, 5+i/2
		display.Blocks(w, h)
		display.CachedRender(sizeKey(w, h), func() string { return "plain" })
		display.InlineTransferNeeded("slot"+sizeKey(i, 0), sizeKey(w, h), now)
		b, r, tr := display.cacheSizes()
		if b > 2 || r > 2 || tr > 4 {
			t.Fatalf("after %d resizes: %d block, %d render and %d transfer entries", i+1, b, r, tr)
		}
	}
	first := display.Blocks(109, 54)
	if again := display.Blocks(109, 54); again != first {
		t.Fatal("the current size must stay cached")
	}
}

func TestRES10_TransferRenderIsNeverCached(t *testing.T) {
	display := &Display{}
	calls := 0
	build := func() string {
		calls++
		return "\x1b_Ga=T,t=d,q=2;QUJD\x1b\\x"
	}
	display.CachedRender("transfer", build)
	display.CachedRender("transfer", build)
	if calls != 2 {
		t.Fatalf("a payload render was served from the cache (%d builds)", calls)
	}
	if _, r, _ := display.cacheSizes(); r != 0 {
		t.Fatalf("%d renders cached", r)
	}
}

func TestBlocksMatchTheSGRFormat(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	for y := 0; y < 2; y++ {
		for x := 0; x < 2; x++ {
			img.Set(x, y, color.RGBA{R: 10, G: 20, B: 30, A: 255})
		}
	}
	if got := (&Display{Image: img}).Blocks(1, 1); got != "\x1b[38;2;10;20;30m\x1b[48;2;10;20;30m▀\x1b[0m" {
		t.Fatalf("blocks = %q", got)
	}
}
