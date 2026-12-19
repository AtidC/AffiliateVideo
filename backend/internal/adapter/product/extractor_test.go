package product

import "testing"

func TestValidateURL(t *testing.T) {
	ok := []string{
		"https://shopee.co.th/product/123",
		"https://www.shopee.co.th/product/123",
	}
	for _, u := range ok {
		if _, err := ValidateURL(u); err != nil {
			t.Errorf("expected valid: %s (%v)", u, err)
		}
	}
	bad := []string{
		"http://shopee.co.th/product/123",
		"https://lazada.co.th/item",
		"https://evil.com/shopee.co.th",
		"https://thaimart.com/item/abc",
		"https://www.thaimart.com/item/abc",
		"https://app.thaimart.com/p/JjnMAXkf",
		"ftp://shopee.co.th/x",
		"",
	}
	for _, u := range bad {
		if _, err := ValidateURL(u); err == nil {
			t.Errorf("expected invalid: %s", u)
		}
	}
}

func TestValidateURLShortLinkRejectedByValidate(t *testing.T) {
	// Short links are resolved by ShopeeExtractor.ResolveShortLink before
	// ValidateURL is called on the resolved product URL.
	if _, err := ValidateURL("https://s.shopee.co.th/LpdK5fTW7"); err == nil {
		t.Fatal("expected short-link host to be rejected by ValidateURL")
	}
}
