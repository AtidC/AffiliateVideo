package product

import (
	"context"
	"errors"
	"net/url"
	"strings"
)

var (
	ErrUnsupportedDomain = errors.New("unsupported product domain")
	ErrExtractionFailed  = errors.New("product extraction failed")
)

type Product struct {
	URL         string   `json:"url"`
	Title       string   `json:"title"`
	Price       string   `json:"price,omitempty"`
	Images      []string `json:"images"`
	Description string   `json:"description,omitempty"`
	Facts       []string `json:"facts"`
	Unknowns    []string `json:"unknowns"`
}

type Extractor interface {
	Extract(ctx context.Context, rawURL string) (*Product, error)
}

var allowedHosts = map[string]bool{
	"shopee.co.th":     true,
	"www.shopee.co.th": true,
}

func ValidateURL(raw string) (*url.URL, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return nil, ErrUnsupportedDomain
	}
	if !allowedHosts[strings.ToLower(u.Host)] {
		return nil, ErrUnsupportedDomain
	}
	return u, nil
}
