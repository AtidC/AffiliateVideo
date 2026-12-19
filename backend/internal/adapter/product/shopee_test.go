package product

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestResolveShortLinkPassthrough(t *testing.T) {
	e := NewShopeeExtractor()
	got, err := e.ResolveShortLink(context.Background(), "https://example.com/x")
	if err != nil {
		t.Fatal(err)
	}
	if got != "https://example.com/x" {
		t.Fatalf("got %s", got)
	}
}

func TestExtractRejectsUnsupportedDomain(t *testing.T) {
	e := NewShopeeExtractor()
	if _, err := e.Extract(context.Background(), "https://lazada.co.th/item/1"); err == nil {
		t.Fatal("expected unsupported domain error")
	}
}

func TestParseShopeeIDs(t *testing.T) {
	shop, item, err := ParseShopeeIDs("https://shopee.co.th/Serum-i.123456.789012")
	if err != nil {
		t.Fatal(err)
	}
	if shop != "123456" || item != "789012" {
		t.Fatalf("shop=%s item=%s", shop, item)
	}
	if _, _, err := ParseShopeeIDs("https://shopee.co.th/no-ids"); err == nil {
		t.Fatal("expected error")
	}
}

func TestExtractLooksUpFeed(t *testing.T) {
	var gotShop, gotItem, gotToken string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotShop = r.URL.Query().Get("shopid")
		gotItem = r.URL.Query().Get("itemid")
		gotToken = r.Header.Get("X-Lookup-Token")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"source": "shopee_product_feed",
			"shopid": 123456,
			"itemid": 789012,
			"payload": map[string]any{
				"title":      "Serum Vitamin C",
				"sale_price": 199.5,
				"brand":      "BrandX",
				"images":     []string{"https://img.example.com/1.jpg"},
				"models":     map[string]any{"names": []string{"30ml", "50ml"}},
			},
		})
	}))
	defer srv.Close()

	e := NewShopeeExtractor()
	e.LookupURL = srv.URL + "/lookup"
	e.LookupToken = "tok"
	p, err := e.Extract(context.Background(), "https://shopee.co.th/Serum-i.123456.789012")
	if err != nil {
		t.Fatal(err)
	}
	if gotShop != "123456" || gotItem != "789012" || gotToken != "tok" {
		t.Fatalf("query shop=%s item=%s token=%s", gotShop, gotItem, gotToken)
	}
	if p.Title != "Serum Vitamin C" || p.Price != "199.50" {
		t.Fatalf("product = %+v", p)
	}
	if len(p.Images) != 1 || len(p.Facts) == 0 {
		t.Fatalf("product = %+v", p)
	}
}

func TestExtractNotFoundDoesNotFabricate(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"error":{"code":"not_found","message":"product not found in feed snapshot"}}`))
	}))
	defer srv.Close()
	e := NewShopeeExtractor()
	e.LookupURL = srv.URL + "/lookup"
	_, err := e.Extract(context.Background(), "https://shopee.co.th/Serum-i.123456.789012")
	if !errors.Is(err, ErrExtractionFailed) {
		t.Fatalf("err = %v, want ErrExtractionFailed", err)
	}
}

func TestExtractNotConfigured(t *testing.T) {
	e := NewShopeeExtractor()
	_, err := e.Extract(context.Background(), "https://shopee.co.th/Serum-i.123456.789012")
	if !errors.Is(err, ErrExtractionFailed) {
		t.Fatalf("err = %v, want ErrExtractionFailed", err)
	}
}
