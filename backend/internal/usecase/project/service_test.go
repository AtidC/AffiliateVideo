package project

import (
	"context"
	"errors"
	"strings"
	"testing"


	"github.com/AtidC/AffiliateVideo/backend/internal/domain"
)

func TestCreateValidatesInput(t *testing.T) {
	s := NewService(nil)
	if _, err := s.Create(context.Background(), "", CreateInput{ProductTitle: "x"}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("err = %v, want ErrInvalidInput", err)
	}
	if _, err := s.Create(context.Background(), "u1", CreateInput{}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("err = %v, want ErrInvalidInput", err)
	}
	for _, bad := range []string{
		"http://shopee.co.th/x",
		"https://evil.example.com/x",
		"not a url",
	} {
		if _, err := s.Create(context.Background(), "u1", CreateInput{ProductTitle: "x", ProductURL: bad}); !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("url %q: err = %v, want ErrInvalidInput", bad, err)
		}
	}
	for _, good := range []string{
		"https://shopee.co.th/x",
		"https://www.shopee.co.th/x",
		"https://s.shopee.co.th/x",
		"",
	} {
		if _, err := s.Create(context.Background(), "u1", CreateInput{ProductTitle: "x", ProductURL: good}); err != nil {
			t.Fatalf("url %q: err = %v", good, err)
		}
	}
}

func TestCreateDefaultsAndCollisionResistantIDs(t *testing.T) {
	s := NewService(nil)
	first, err := s.Create(context.Background(), "u1", CreateInput{
		ProductTitle:    "Serum",
		ReferenceImages: []string{"https://img/1.jpg", "https://img/2.jpg"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if first.Format != "9:16" || first.Status != domain.ProjectDraft {
		t.Fatalf("project = %+v", first)
	}
	if first.ThumbnailURL != "https://img/1.jpg" {
		t.Fatalf("thumbnail = %q", first.ThumbnailURL)
	}
	if !strings.HasPrefix(first.ID, "proj-") {
		t.Fatalf("id = %q", first.ID)
	}
	second, err := s.Create(context.Background(), "u1", CreateInput{ProductTitle: "Cream"})
	if err != nil {
		t.Fatal(err)
	}
	if first.ID == second.ID {
		t.Fatalf("ids collide: %s", first.ID)
	}
}

func TestGetOwnershipGuard(t *testing.T) {
	s := NewService(nil)
	p, err := s.Create(context.Background(), "u1", CreateInput{ProductTitle: "Serum"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Get(context.Background(), "u1", p.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Get(context.Background(), "u2", p.ID); !errors.Is(err, ErrForbidden) {
		t.Fatalf("err = %v, want ErrForbidden", err)
	}
	if _, err := s.Get(context.Background(), "u1", "missing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}

func TestListByOwnerFilters(t *testing.T) {
	s := NewService(nil)
	a, err := s.Create(context.Background(), "u1", CreateInput{ProductTitle: "Serum A"})
	if err != nil {
		t.Fatal(err)
	}
	b, err := s.Create(context.Background(), "u1", CreateInput{ProductTitle: "Cream B"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Create(context.Background(), "u2", CreateInput{ProductTitle: "Other Owner"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.UpdateLatest(context.Background(), "u1", a.ID, 1, "run-1", domain.ProjectCompleted); err != nil {
		t.Fatal(err)
	}

	all, err := s.ListByOwner(context.Background(), "u1", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 2 {
		t.Fatalf("all = %d", len(all))
	}
	// Newest updated first: b was created after a, and a was updated after.
	// a has the latest UpdatedAt, so it must come first.
	if all[0].ID != a.ID {
		t.Fatalf("order = %s, %s", all[0].ID, all[1].ID)
	}

	completed, err := s.ListByOwner(context.Background(), "u1", "completed", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(completed) != 1 || completed[0].ID != a.ID {
		t.Fatalf("completed = %+v", completed)
	}

	searched, err := s.ListByOwner(context.Background(), "u1", "", "cream")
	if err != nil {
		t.Fatal(err)
	}
	if len(searched) != 1 || searched[0].ID != b.ID {
		t.Fatalf("searched = %+v", searched)
	}
}

func TestUpdateLatestOnlyTouchesProvidedFields(t *testing.T) {
	s := NewService(nil)
	p, err := s.Create(context.Background(), "u1", CreateInput{ProductTitle: "Serum", Brief: "brief"})
	if err != nil {
		t.Fatal(err)
	}
	updated, err := s.UpdateLatest(context.Background(), "u1", p.ID, 3, "run-9", domain.ProjectGenerating)
	if err != nil {
		t.Fatal(err)
	}
	if updated.LatestPlanRevision != 3 || updated.LatestRunID != "run-9" || updated.Status != domain.ProjectGenerating {
		t.Fatalf("updated = %+v", updated)
	}
	if updated.Brief != "brief" || updated.ProductTitle != "Serum" {
		t.Fatalf("unrelated fields changed: %+v", updated)
	}
	if _, err := s.UpdateLatest(context.Background(), "u2", p.ID, 1, "run-x", ""); !errors.Is(err, ErrForbidden) {
		t.Fatalf("err = %v, want ErrForbidden", err)
	}
}

func TestServiceSurvivesRestartWithSharedStore(t *testing.T) {
	store := NewMemoryStore()
	first := NewService(store)
	p, err := first.Create(context.Background(), "u1", CreateInput{ProductTitle: "Serum"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := first.UpdateLatest(context.Background(), "u1", p.ID, 2, "run-2", domain.ProjectGenerating); err != nil {
		t.Fatal(err)
	}

	second := NewService(store)
	got, err := second.Get(context.Background(), "u1", p.ID)
	if err != nil {
		t.Fatalf("Get after restart: %v", err)
	}
	if got.LatestPlanRevision != 2 || got.LatestRunID != "run-2" || got.Status != domain.ProjectGenerating {
		t.Fatalf("project after restart = %+v", got)
	}
	list, err := second.ListByOwner(context.Background(), "u1", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].ID != p.ID {
		t.Fatalf("list after restart = %+v", list)
	}
}

func TestReferenceImagesAreCopiedNotAliased(t *testing.T) {
	s := NewService(nil)
	refs := []string{"https://img/1.jpg"}
	p, err := s.Create(context.Background(), "u1", CreateInput{ProductTitle: "Serum", ReferenceImages: refs})
	if err != nil {
		t.Fatal(err)
	}
	refs[0] = "mutated"
	got, err := s.Get(context.Background(), "u1", p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.ReferenceImages[0] != "https://img/1.jpg" {
		t.Fatalf("reference images aliased: %+v", got.ReferenceImages)
	}
}



type failingProjectStore struct {
	MemoryStore
	getErr error
}

func (f *failingProjectStore) Get(ctx context.Context, id string) (domain.Project, error) {
	if f.getErr != nil {
		return domain.Project{}, f.getErr
	}
	return f.MemoryStore.Get(ctx, id)
}

func TestGetPropagatesStoreErrors(t *testing.T) {
	storeErr := errors.New("d1 unavailable")
	s := NewService(&failingProjectStore{getErr: storeErr})
	if _, err := s.Get(context.Background(), "u1", "p1"); !errors.Is(err, storeErr) {
		t.Fatalf("err = %v, want the store error", err)
	}
	// A missing project still surfaces as ErrNotFound from the Store.
	s2 := NewService(nil)
	if _, err := s2.Get(context.Background(), "u1", "missing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}

func TestUpdateReferencesValidatesQuotaAndOwnership(t *testing.T) {
	s := NewService(nil)
	p, err := s.Create(context.Background(), "u1", CreateInput{
		ProductTitle:    "Suitcase",
		ReferenceImages: []string{"https://img/1.jpg"},
	})
	if err != nil {
		t.Fatal(err)
	}

	// Valid update replaces list and refreshes thumbnail when old one is removed.
	updated, err := s.UpdateReferences(context.Background(), "u1", p.ID, []string{" https://img/2.jpg ", "https://img/3.jpg"})
	if err != nil {
		t.Fatal(err)
	}
	if len(updated.ReferenceImages) != 2 || updated.ReferenceImages[0] != "https://img/2.jpg" || updated.ThumbnailURL != "https://img/2.jpg" {
		t.Fatalf("updated = %+v", updated)
	}

	// Rejects empty list, >49 items, non-https URL, and wrong owner.
	if _, err := s.UpdateReferences(context.Background(), "u1", p.ID, nil); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("empty err = %v, want ErrInvalidInput", err)
	}
	tooMany := make([]string, 50)
	for i := range tooMany {
		tooMany[i] = "https://img/x.jpg"
	}
	if _, err := s.UpdateReferences(context.Background(), "u1", p.ID, tooMany); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("50 images err = %v, want ErrInvalidInput", err)
	}
	if _, err := s.UpdateReferences(context.Background(), "u1", p.ID, []string{"http://insecure/1.jpg"}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("http url err = %v, want ErrInvalidInput", err)
	}
	if _, err := s.UpdateReferences(context.Background(), "u2", p.ID, []string{"https://img/2.jpg"}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("wrong owner err = %v, want ErrForbidden", err)
	}
}
