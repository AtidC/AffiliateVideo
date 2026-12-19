package domain

import "testing"

func TestSatangArithmetic(t *testing.T) {
	a := Satang(10000)
	b := Satang(2500)
	sum, err := a.Add(b)
	if err != nil || sum != 12500 {
		t.Fatalf("add: got %d, %v", sum, err)
	}
	diff, err := a.Sub(b)
	if err != nil || diff != 7500 {
		t.Fatalf("sub: got %d, %v", diff, err)
	}
	if _, err := b.Sub(a); err == nil {
		t.Fatal("expected error subtracting larger amount")
	}
	if _, err := a.Add(-1); err == nil {
		t.Fatal("expected error adding negative amount")
	}
}

func TestMinTopup(t *testing.T) {
	if MinTopupSatang != 10000 {
		t.Fatalf("min topup = %d", MinTopupSatang)
	}
}
