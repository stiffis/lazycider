package cider

import (
	"context"
	"os"
	"strings"
)

func (c *Client) storefront(context.Context) string {
	storefront := strings.TrimSpace(os.Getenv("CIDER_STOREFRONT"))
	if storefront == "" {
		storefront = "us"
	}
	return storefront
}
