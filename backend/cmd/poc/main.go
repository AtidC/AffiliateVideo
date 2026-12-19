package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"time"

	"github.com/AtidC/AffiliateVideo/backend/internal/adapter/product"
)

// POC: extract product data from a Shopee short link.
// Usage: go run ./cmd/poc https://s.shopee.co.th/LpdK5fTW7
func main() {
	link := "https://s.shopee.co.th/LpdK5fTW7"
	if len(os.Args) > 1 {
		link = os.Args[1]
	}
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()

	e := product.NewShopeeExtractor()
	p, err := e.Extract(ctx, link)
	if err != nil {
		fmt.Fprintln(os.Stderr, "extract failed:", err)
		os.Exit(1)
	}
	out, _ := json.MarshalIndent(p, "", "  ")
	fmt.Println(string(out))
}
