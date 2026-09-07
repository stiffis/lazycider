package kitty

import (
	"fmt"
	"os"
)

// Delete only lazycider's two image IDs after leaving the alternate screen.
func Clear() error {
	if !IsKitty() {
		return nil
	}
	_, err := fmt.Fprintf(os.Stdout, "\x1b_Ga=d,d=I,i=%d,q=2;\x1b\\\x1b_Ga=d,d=I,i=%d,q=2;\x1b\\", CoverImageID, PlaylistImageID)
	return err
}
