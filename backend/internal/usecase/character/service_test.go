package character

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/AtidC/AffiliateVideo/backend/internal/domain"
)

func TestCreateConsentGate(t *testing.T) {
	s := NewService(nil)
	if _, err := s.Create(context.Background(), "u1", CreateInput{Name: "A", SourceURI: "https://img/1.jpg"}); !errors.Is(err, ErrConsentRequired) {
		t.Fatalf("err = %v, want ErrConsentRequired", err)
	}
	if _, err := s.Create(context.Background(), "u1", CreateInput{Name: "A", SourceURI: "https://img/1.jpg", ConsentAccepted: true}); !errors.Is(err, ErrConsentRequired) {
		t.Fatalf("err = %v, want ErrConsentRequired (missing version)", err)
	}
	if _, err := s.Create(context.Background(), "u1", CreateInput{Name: "A", SourceURI: "https://img/1.jpg", ConsentVersion: "v1"}); !errors.Is(err, ErrConsentRequired) {
		t.Fatalf("err = %v, want ErrConsentRequired (missing acceptance)", err)
	}
}

func TestCreateValidatesInput(t *testing.T) {
	s := NewService(nil)
	base := CreateInput{ConsentAccepted: true, ConsentVersion: "v1"}
	if _, err := s.Create(context.Background(), "", base); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("err = %v, want ErrInvalidInput", err)
	}
	if _, err := s.Create(context.Background(), "u1", CreateInput{ConsentAccepted: true, ConsentVersion: "v1", SourceURI: "https://img/1.jpg"}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("err = %v, want ErrInvalidInput (missing name)", err)
	}
	if _, err := s.Create(context.Background(), "u1", CreateInput{ConsentAccepted: true, ConsentVersion: "v1", Name: "A"}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("err = %v, want ErrInvalidInput (missing sourceUri)", err)
	}
}

func TestCreateListGetRenameDelete(t *testing.T) {
	s := NewService(nil)
	first, err := s.Create(context.Background(), "u1", CreateInput{
		Name: "เสื้อผ้า & ของใช้", SourceURI: "https://img/1.jpg",
		ConsentAccepted: true, ConsentVersion: "v1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(first.ID, "char-") || first.Status != "active" || first.Version != 1 {
		t.Fatalf("created = %+v", first)
	}
	second, err := s.Create(context.Background(), "u1", CreateInput{
		Name: "Second", SourceURI: "https://img/2.jpg",
		ConsentAccepted: true, ConsentVersion: "v1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if first.ID == second.ID {
		t.Fatalf("ids collide: %s", first.ID)
	}

	list, err := s.ListByOwner(context.Background(), "u1")
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 || list[0].ID != second.ID {
		t.Fatalf("list = %+v", list)
	}

	got, err := s.Get(context.Background(), "u1", first.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "เสื้อผ้า & ของใช้" {
		t.Fatalf("got = %+v", got)
	}

	renamed, err := s.Rename(context.Background(), "u1", first.ID, "Renamed")
	if err != nil {
		t.Fatal(err)
	}
	if renamed.Name != "Renamed" || renamed.Version != 2 {
		t.Fatalf("renamed = %+v", renamed)
	}

	if err := s.Delete(context.Background(), "u1", first.ID); err != nil {
		t.Fatal(err)
	}
	list, err = s.ListByOwner(context.Background(), "u1")
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].ID != second.ID {
		t.Fatalf("list after delete = %+v", list)
	}
	if _, err := s.Get(context.Background(), "u1", first.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound after delete", err)
	}
}

func TestOwnershipGuard(t *testing.T) {
	s := NewService(nil)
	c, err := s.Create(context.Background(), "u1", CreateInput{
		Name: "A", SourceURI: "https://img/1.jpg",
		ConsentAccepted: true, ConsentVersion: "v1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Get(context.Background(), "u2", c.ID); !errors.Is(err, ErrForbidden) {
		t.Fatalf("err = %v, want ErrForbidden", err)
	}
	if _, err := s.Rename(context.Background(), "u2", c.ID, "x"); !errors.Is(err, ErrForbidden) {
		t.Fatalf("err = %v, want ErrForbidden", err)
	}
	if err := s.Delete(context.Background(), "u2", c.ID); !errors.Is(err, ErrForbidden) {
		t.Fatalf("err = %v, want ErrForbidden", err)
	}
	otherList, err := s.ListByOwner(context.Background(), "u2")
	if err != nil {
		t.Fatal(err)
	}
	if len(otherList) != 0 {
		t.Fatal("unexpected list for other owner")
	}
}

func TestServiceSurvivesRestartWithSharedStore(t *testing.T) {
	store := NewMemoryStore()
	first := NewService(store)
	c, err := first.Create(context.Background(), "u1", CreateInput{
		Name: "A", SourceURI: "https://img/1.jpg",
		ConsentAccepted: true, ConsentVersion: "v1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := first.Rename(context.Background(), "u1", c.ID, "Renamed"); err != nil {
		t.Fatal(err)
	}

	second := NewService(store)
	got, err := second.Get(context.Background(), "u1", c.ID)
	if err != nil {
		t.Fatalf("Get after restart: %v", err)
	}
	if got.Name != "Renamed" || got.Version != 2 || got.ConsentVersion != "v1" {
		t.Fatalf("character after restart = %+v", got)
	}
	list, err := second.ListByOwner(context.Background(), "u1")
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].ID != c.ID {
		t.Fatalf("list after restart = %+v", list)
	}
}

type failingCharacterStore struct {
	MemoryStore
	getErr error
}

func (f *failingCharacterStore) Get(ctx context.Context, id string) (domain.CharacterAsset, error) {
	if f.getErr != nil {
		return domain.CharacterAsset{}, f.getErr
	}
	return f.MemoryStore.Get(ctx, id)
}

func TestGetPropagatesStoreErrors(t *testing.T) {
	storeErr := errors.New("d1 unavailable")
	s := NewService(&failingCharacterStore{getErr: storeErr})
	if _, err := s.Get(context.Background(), "u1", "c1"); !errors.Is(err, storeErr) {
		t.Fatalf("err = %v, want the store error", err)
	}
	// A missing character still surfaces as ErrNotFound from the Store.
	s2 := NewService(nil)
	if _, err := s2.Get(context.Background(), "u1", "missing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}
