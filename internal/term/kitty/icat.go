package kitty

import (
	"os"
)

func Clear() error {
	if !IsKitty() {
		return nil
	}
	_, err := os.Stdout.WriteString(Delete(CoverImageID) + Delete(PlaylistImageID))
	return err
}
