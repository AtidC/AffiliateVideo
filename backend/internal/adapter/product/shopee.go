package product

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// ShopeeExtractor resolves Shopee short links and looks up product data from
// the Product Feed stored in Cloudflare D1 via the lookup Worker.
// Direct PDP scraping is not used: Shopee blocks server-side scraping with
// anti-bot error 90309999 (see SPECIFICATION.md §10).
type ShopeeExtractor struct {
	Client      *http.Client
	LookupURL   string // e.g. https://affiliate-video-shopee-lookup.<account>.workers.dev/lookup
	LookupToken string
}

func NewShopeeExtractor() *ShopeeExtractor {
	return &ShopeeExtractor{Client: &http.Client{Timeout: 20 * time.Second}}
}

var shortLinkHosts = map[string]bool{
	"s.shopee.co.th": true,
}

var httpURLRe = regexp.MustCompile(`\{httpUrl:"(.*?)"`)

// ResolveShortLink follows a Shopee short link and returns the product URL.
func (e *ShopeeExtractor) ResolveShortLink(ctx context.Context, raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return "", ErrExtractionFailed
	}
	if !shortLinkHosts[strings.ToLower(u.Host)] {
		return raw, nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (iPhone; CPU iPhone OS 17_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.0 Mobile/15E148 Safari/604.1")
	resp, err := e.Client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", err
	}
	m := httpURLRe.FindSubmatch(body)
	if m == nil {
		return "", ErrExtractionFailed
	}
	resolved := strings.NewReplacer(`\/`, "/", `\u0026`, "&").Replace(string(m[1]))
	return resolved, nil
}

var (
	// https://shopee.co.th/Product-Name-i.123456.789012
	itemShopDotRe = regexp.MustCompile(`-i\.(\d+)\.(\d+)`)
	// https://shopee.co.th/product/123456/789012
	itemShopPathRe = regexp.MustCompile(`/(\d+)/(\d+)`)
)

// ParseShopeeIDs extracts shopid and itemid from a resolved Shopee product URL.
func ParseShopeeIDs(resolved string) (shopID, itemID string, err error) {
	if ids := itemShopDotRe.FindStringSubmatch(resolved); ids != nil {
		return ids[1], ids[2], nil
	}
	if ids := itemShopPathRe.FindStringSubmatch(resolved); ids != nil {
		return ids[1], ids[2], nil
	}
	return "", "", fmt.Errorf("%w: cannot find item/shop id in %s", ErrExtractionFailed, resolved)
}

type feedPayload struct {
	Title              string `json:"title"`
	Description        string `json:"description"`
	SalePrice          any    `json:"sale_price"`
	Price              any    `json:"price"`
	DiscountPercentage any    `json:"discount_percentage"`
	ItemRating         any    `json:"item_rating"`
	Brand              string `json:"brand"`
	Category           string `json:"category"`
	Models             struct {
		Names  []string `json:"names"`
		Prices []string `json:"prices"`
	} `json:"models"`
	Images               []string `json:"images"`
	ProductLink          string   `json:"product_link"`
	DescriptionTruncated bool     `json:"description_truncated"`
	ImagesTruncated      bool     `json:"images_truncated"`
}

type lookupResponse struct {
	Source  string      `json:"source"`
	ShopID  int64       `json:"shopid"`
	ItemID  int64       `json:"itemid"`
	Payload feedPayload `json:"payload"`
	Error   *struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

// Extract resolves the URL, extracts shopid/itemid, and looks up the product
// in the D1-backed lookup Worker. It never fabricates product facts: a missing
// row returns ErrExtractionFailed.
func (e *ShopeeExtractor) Extract(ctx context.Context, raw string) (*Product, error) {
	resolved, err := e.ResolveShortLink(ctx, raw)
	if err != nil {
		return nil, err
	}
	if _, err := ValidateURL(resolved); err != nil {
		return nil, fmt.Errorf("%w: invalid resolved url %s: %v", ErrExtractionFailed, resolved, err)
	}
	shopID, itemID, err := ParseShopeeIDs(resolved)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(e.LookupURL) == "" {
		return nil, fmt.Errorf("%w: product lookup is not configured", ErrExtractionFailed)
	}
	lookup, err := url.Parse(e.LookupURL)
	if err != nil {
		return nil, fmt.Errorf("%w: invalid lookup url: %v", ErrExtractionFailed, err)
	}
	q := lookup.Query()
	q.Set("shopid", shopID)
	q.Set("itemid", itemID)
	lookup.RawQuery = q.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, lookup.String(), nil)
	if err != nil {
		return nil, err
	}
	if e.LookupToken != "" {
		req.Header.Set("X-Lookup-Token", e.LookupToken)
	}
	resp, err := e.Client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: lookup request: %v", ErrExtractionFailed, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, fmt.Errorf("%w: lookup read: %v", ErrExtractionFailed, err)
	}
	if resp.StatusCode == http.StatusNotFound {
		return nil, fmt.Errorf("%w: product not found in feed snapshot", ErrExtractionFailed)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%w: lookup http %d: %.200s", ErrExtractionFailed, resp.StatusCode, string(body))
	}
	var parsed lookupResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, fmt.Errorf("%w: lookup decode: %v", ErrExtractionFailed, err)
	}
	if parsed.Error != nil {
		return nil, fmt.Errorf("%w: lookup error %s: %s", ErrExtractionFailed, parsed.Error.Code, parsed.Error.Message)
	}
	return productFromFeed(resolved, parsed.Payload), nil
}

func productFromFeed(resolved string, p feedPayload) *Product {
	out := &Product{
		URL:         resolved,
		Title:       p.Title,
		Description: p.Description,
		Images:      p.Images,
	}
	if out.Images == nil {
		out.Images = []string{}
	}
	if price := formatPrice(p.SalePrice); price != "" {
		out.Price = price
	} else if price := formatPrice(p.Price); price != "" {
		out.Price = price
	}
	out.Facts = []string{"title: " + p.Title}
	if out.Price != "" {
		out.Facts = append(out.Facts, "price_thb: "+out.Price)
	}
	if p.Brand != "" {
		out.Facts = append(out.Facts, "brand: "+p.Brand)
	}
	if p.Category != "" {
		out.Facts = append(out.Facts, "category: "+p.Category)
	}
	if rating := formatPrice(p.ItemRating); rating != "" {
		out.Facts = append(out.Facts, "rating: "+rating)
	}
	if len(p.Models.Names) > 0 {
		out.Facts = append(out.Facts, "variations: "+strings.Join(p.Models.Names, ", "))
	}
	out.Unknowns = []string{}
	if p.Brand == "" {
		out.Unknowns = append(out.Unknowns, "brand")
	}
	if p.ItemRating == nil {
		out.Unknowns = append(out.Unknowns, "rating")
	}
	out.Unknowns = append(out.Unknowns, "warranty", "shipping", "live_stock")
	return out
}

func formatPrice(v any) string {
	switch n := v.(type) {
	case nil:
		return ""
	case float64:
		return fmt.Sprintf("%.2f", n)
	case string:
		return n
	default:
		return fmt.Sprintf("%v", n)
	}
}
