package statestore

import (
	"context"
	"encoding/json"
	"strings"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/AtidC/AffiliateVideo/backend/internal/domain"
	"github.com/AtidC/AffiliateVideo/backend/internal/usecase/character"
	"github.com/AtidC/AffiliateVideo/backend/internal/usecase/prompt"
	"github.com/AtidC/AffiliateVideo/backend/internal/usecase/generation"
	"github.com/AtidC/AffiliateVideo/backend/internal/usecase/project"
)

// fakeStateServer emulates the Worker state API for the D1 store adapters.
type fakeStateServer struct {
	plans      map[string]map[int]json.RawMessage // projectID -> revision -> plan JSON
	runs       map[string]json.RawMessage
	runByKey   map[string]string
	projects   map[string]json.RawMessage
	characters map[string]json.RawMessage
}

func newFakeStateServer() (*fakeStateServer, *httptest.Server) {
	fake := &fakeStateServer{
		plans:      map[string]map[int]json.RawMessage{},
		runs:       map[string]json.RawMessage{},
		runByKey:   map[string]string{},
		projects:   map[string]json.RawMessage{},
		characters: map[string]json.RawMessage{},
	}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /state/plan", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Plan       json.RawMessage   `json:"plan"`
			Components []json.RawMessage `json:"components"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		var plan struct {
			ProjectID string `json:"projectId"`
			Revision  int    `json:"revision"`
		}
		_ = json.Unmarshal(body.Plan, &plan)
		if fake.plans[plan.ProjectID] == nil {
			fake.plans[plan.ProjectID] = map[int]json.RawMessage{}
		}
		fake.plans[plan.ProjectID][plan.Revision] = body.Plan
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true})
	})
	mux.HandleFunc("GET /state/plan", func(w http.ResponseWriter, r *http.Request) {
		projectID := r.URL.Query().Get("projectId")
		revision := r.URL.Query().Get("revision")
		revs, ok := fake.plans[projectID]
		if !ok || len(revs) == 0 {
			writeFakeError(w, http.StatusNotFound, "not_found", "plan not found")
			return
		}
		if revision == "0" {
			maxRev := 0
			for rev := range revs {
				if rev > maxRev {
					maxRev = rev
				}
			}
			_ = json.NewEncoder(w).Encode(json.RawMessage(revs[maxRev]))
			return
		}
		var rev int
		_, _ = fmtSscanf(revision, "%d", &rev)
		plan, ok := revs[rev]
		if !ok {
			writeFakeError(w, http.StatusNotFound, "not_found", "plan not found")
			return
		}
		_ = json.NewEncoder(w).Encode(json.RawMessage(plan))
	})
	mux.HandleFunc("POST /state/plan/approve", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			ProjectID string `json:"projectId"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		revs, ok := fake.plans[body.ProjectID]
		if !ok || len(revs) == 0 {
			writeFakeError(w, http.StatusNotFound, "not_found", "plan not found")
			return
		}
		maxRev := 0
		for rev := range revs {
			if rev > maxRev {
				maxRev = rev
			}
		}
		var plan map[string]any
		_ = json.Unmarshal(revs[maxRev], &plan)
		plan["status"] = "approved"
		updated, _ := json.Marshal(plan)
		fake.plans[body.ProjectID][maxRev] = updated
		_, _ = w.Write(updated)
	})
	mux.HandleFunc("GET /state/components", func(w http.ResponseWriter, r *http.Request) {
		projectID := r.URL.Query().Get("projectId")
		if _, ok := fake.plans[projectID]; !ok {
			writeFakeError(w, http.StatusNotFound, "not_found", "component not found")
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"components": []any{}})
	})
	mux.HandleFunc("GET /state/component-history", func(w http.ResponseWriter, r *http.Request) {
		projectID := r.URL.Query().Get("projectId")
		if _, ok := fake.plans[projectID]; !ok {
			writeFakeError(w, http.StatusNotFound, "not_found", "component not found")
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"components": []any{}})
	})
	mux.HandleFunc("POST /state/run", func(w http.ResponseWriter, r *http.Request) {
		raw, _ := readAll(r)
		var body map[string]any
		_ = json.Unmarshal(raw, &body)
		runJSON, _ := json.Marshal(body["run"])
		var run struct {
			ID             string `json:"id"`
			IdempotencyKey string `json:"idempotencyKey"`
		}
		_ = json.Unmarshal(runJSON, &run)
		if _, exists := fake.runs[run.ID]; exists {
			writeFakeError(w, http.StatusConflict, "duplicate_key", "duplicate idempotency key")
			return
		}
		fake.runs[run.ID] = raw
		if run.IdempotencyKey != "" {
			fake.runByKey[run.IdempotencyKey] = run.ID
		}
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true})
	})
	mux.HandleFunc("POST /state/run/update", func(w http.ResponseWriter, r *http.Request) {
		raw, _ := readAll(r)
		var body map[string]any
		_ = json.Unmarshal(raw, &body)
		runJSON, _ := json.Marshal(body["run"])
		var run struct {
			ID string `json:"id"`
		}
		_ = json.Unmarshal(runJSON, &run)
		if _, exists := fake.runs[run.ID]; !exists {
			writeFakeError(w, http.StatusNotFound, "not_found", "run not found")
			return
		}
		fake.runs[run.ID] = raw
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true})
	})
	mux.HandleFunc("GET /state/run", func(w http.ResponseWriter, r *http.Request) {
		id := r.URL.Query().Get("id")
		raw, ok := fake.runs[id]
		if !ok {
			writeFakeError(w, http.StatusNotFound, "not_found", "run not found")
			return
		}
		var body map[string]any
		_ = json.Unmarshal(raw, &body)
		_ = json.NewEncoder(w).Encode(body)
	})
	mux.HandleFunc("GET /state/run/by-key", func(w http.ResponseWriter, r *http.Request) {
		key := r.URL.Query().Get("key")
		id, ok := fake.runByKey[key]
		if !ok {
			writeFakeError(w, http.StatusNotFound, "not_found", "run not found")
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"id": id})
	})
	mux.HandleFunc("GET /state/runs", func(w http.ResponseWriter, r *http.Request) {
		projectID := r.URL.Query().Get("projectId")
		runs := make([]map[string]any, 0)
		for _, raw := range fake.runs {
			var body map[string]any
			_ = json.Unmarshal(raw, &body)
			if rm, ok := body["run"].(map[string]any); ok && rm["projectId"] == projectID {
				runs = append(runs, body)
			}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"runs": runs})
	})
	mux.HandleFunc("POST /state/project", func(w http.ResponseWriter, r *http.Request) {
		raw, _ := readAll(r)
		var project map[string]any
		_ = json.Unmarshal(raw, &project)
		id, _ := project["id"].(string)
		if id == "" {
			writeFakeError(w, http.StatusBadRequest, "invalid_request", "id is required")
			return
		}
		fake.projects[id] = raw
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true})
	})
	mux.HandleFunc("GET /state/project", func(w http.ResponseWriter, r *http.Request) {
		id := r.URL.Query().Get("id")
		raw, ok := fake.projects[id]
		if !ok {
			writeFakeError(w, http.StatusNotFound, "not_found", "project not found")
			return
		}
		_, _ = w.Write(raw)
	})
	mux.HandleFunc("GET /state/projects", func(w http.ResponseWriter, r *http.Request) {
		ownerID := r.URL.Query().Get("ownerId")
		status := r.URL.Query().Get("status")
		q := r.URL.Query().Get("q")
		matches := []json.RawMessage{}
		for _, raw := range fake.projects {
			var project map[string]any
			_ = json.Unmarshal(raw, &project)
			if project["ownerId"] != ownerID {
				continue
			}
			if status != "" && project["status"] != status {
				continue
			}
			if q != "" {
				title, _ := project["productTitle"].(string)
				if !strings.Contains(title, q) {
					continue
				}
			}
			matches = append(matches, raw)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"projects": matches})
	})
	mux.HandleFunc("POST /state/character", func(w http.ResponseWriter, r *http.Request) {
		raw, _ := readAll(r)
		var character map[string]any
		_ = json.Unmarshal(raw, &character)
		id, _ := character["id"].(string)
		if id == "" {
			writeFakeError(w, http.StatusBadRequest, "invalid_request", "id is required")
			return
		}
		fake.characters[id] = raw
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true})
	})
	mux.HandleFunc("GET /state/character", func(w http.ResponseWriter, r *http.Request) {
		id := r.URL.Query().Get("id")
		raw, ok := fake.characters[id]
		if !ok {
			writeFakeError(w, http.StatusNotFound, "not_found", "character not found")
			return
		}
		_, _ = w.Write(raw)
	})
	mux.HandleFunc("GET /state/characters", func(w http.ResponseWriter, r *http.Request) {
		ownerID := r.URL.Query().Get("ownerId")
		matches := []json.RawMessage{}
		for _, raw := range fake.characters {
			var character map[string]any
			_ = json.Unmarshal(raw, &character)
			if character["ownerId"] != ownerID {
				continue
			}
			if deletedAt, ok := character["deletedAt"].(string); ok && deletedAt != "" {
				continue
			}
			if status, _ := character["status"].(string); status == "deleted" {
				continue
			}
			matches = append(matches, raw)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"characters": matches})
	})
	return fake, httptest.NewServer(mux)
}

func writeFakeError(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"error": map[string]string{"code": code, "message": message},
	})
}

func readAll(r *http.Request) ([]byte, error) {
	buf := make([]byte, 0, 4096)
	tmp := make([]byte, 4096)
	for {
		n, err := r.Body.Read(tmp)
		buf = append(buf, tmp[:n]...)
		if err != nil {
			if err.Error() == "EOF" {
				break
			}
			return buf, nil
		}
	}
	return buf, nil
}

func fmtSscanf(s, format string, args ...any) (int, error) {
	return fmtSscan(s, format, args...)
}

func fmtSscan(s, format string, args ...any) (int, error) {
	// minimal integer parse for the fake server
	var n int
	_, err := fmtSscanInt(s, &n)
	if err != nil {
		return 0, err
	}
	if len(args) > 0 {
		if p, ok := args[0].(*int); ok {
			*p = n
		}
	}
	return 1, nil
}

func fmtSscanInt(s string, out *int) (int, error) {
	n := 0
	for _, c := range s {
		if c < '0' || c > '9' {
			break
		}
		n = n*10 + int(c-'0')
	}
	*out = n
	return 1, nil
}

func TestD1PromptStoreRoundTrip(t *testing.T) {
	_, srv := newFakeStateServer()
	defer srv.Close()
	store := NewD1PromptStore(srv.URL+"/state", "token")

	plan := domain.VideoPromptPlan{
		SchemaVersion: domain.PromptPlanSchemaVersion,
		ProjectID:     "p1",
		Revision:      1,
		Status:        "draft",
		ProductTitle:  "Serum",
		Concept:       "morning routine",
		CreatedAt:     time.Now().UTC(),
	}
	if err := store.SavePlan(plan, []domain.PromptComponent{{
		ID: "p1:concept", ProjectID: "p1", Kind: "concept", Version: 1, Content: "morning routine",
	}}); err != nil {
		t.Fatal(err)
	}

	got, err := store.Plan("p1", 1)
	if err != nil {
		t.Fatal(err)
	}
	if got.ProjectID != "p1" || got.Revision != 1 || got.Concept != "morning routine" {
		t.Fatalf("plan = %+v", got)
	}

	latest, err := store.Plan("p1", 0)
	if err != nil {
		t.Fatal(err)
	}
	if latest.Revision != 1 {
		t.Fatalf("latest revision = %d", latest.Revision)
	}

	if _, err := store.Plan("p2", 0); err != prompt.ErrNotFound {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}

	approved, err := store.ApprovePlan("p1")
	if err != nil {
		t.Fatal(err)
	}
	if approved.Status != "approved" {
		t.Fatalf("status = %q", approved.Status)
	}

	if _, err := store.Components("p1"); err != nil {
		t.Fatal(err)
	}
	if _, err := store.ComponentHistory("p1", "concept"); err != nil {
		t.Fatal(err)
	}
}

func TestD1GenerationStoreRoundTrip(t *testing.T) {
	_, srv := newFakeStateServer()
	defer srv.Close()
	store := NewD1GenerationStore(srv.URL+"/state", "token")

	rec := generation.RunRecord{
		Run: domain.GenerationRun{
			ID:             "run-1",
			ProjectID:      "p1",
			OwnerID:        "u1",
			PlanRevision:   1,
			Estimate:       10500,
			Reserved:       10500,
			Status:         domain.RunReserved,
			IdempotencyKey: "confirm-1",
		},
		Scenes: []domain.GenerationScene{{
			ID: "run-1-scene-01", RunID: "run-1", SceneID: "scene-01", Status: domain.SceneQueued, DurationSec: 5,
		}},
		Request:     generation.ConfirmRequest{ProjectID: "p1", OwnerID: "u1", Resolution: "720p"},
		Outstanding: 10500,
	}
	if err := store.Save(rec); err != nil {
		t.Fatal(err)
	}

	got, err := store.Get("run-1")
	if err != nil {
		t.Fatal(err)
	}
	if got.Run.ID != "run-1" || got.Run.Estimate != 10500 || len(got.Scenes) != 1 {
		t.Fatalf("record = %+v", got)
	}

	// Update mutates the persisted record.
	rec.Run.Status = domain.RunSucceeded
	rec.Run.Actual = 10500
	rec.Outstanding = 0
	rec.ReconciledActual = 10500
	if err := store.Update(rec); err != nil {
		t.Fatal(err)
	}
	updated, err := store.Get("run-1")
	if err != nil {
		t.Fatal(err)
	}
	if updated.Run.Status != domain.RunSucceeded || updated.Run.Actual != 10500 || updated.Outstanding != 0 {
		t.Fatalf("updated record = %+v", updated)
	}

	byKey, err := store.GetByKey("confirm-1")
	if err != nil {
		t.Fatal(err)
	}
	if byKey.Run.ID != "run-1" {
		t.Fatalf("byKey = %+v", byKey.Run)
	}

	if _, err := store.Get("run-missing"); err != generation.ErrNotFound {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
	if _, err := store.GetByKey("missing-key"); err != generation.ErrNotFound {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}

func TestD1StoresEscapeSpecialCharacters(t *testing.T) {
	_, srv := newFakeStateServer()
	defer srv.Close()
	promptStore := NewD1PromptStore(srv.URL+"/state", "token")
	generationStore := NewD1GenerationStore(srv.URL+"/state", "token")

	// Project and component IDs containing URL-special characters must round
	// trip through the query string without breaking the request.
	projectID := "p:a&b=1 c"
	plan := domain.VideoPromptPlan{
		SchemaVersion: domain.PromptPlanSchemaVersion,
		ProjectID:     projectID,
		Revision:      1,
		Status:        "draft",
		ProductTitle:  "Serum",
		CreatedAt:     time.Now().UTC(),
	}
	if err := promptStore.SavePlan(plan, []domain.PromptComponent{{
		ID: projectID + ":concept", ProjectID: projectID, Kind: "concept", Version: 1, Content: "x",
	}}); err != nil {
		t.Fatal(err)
	}
	got, err := promptStore.Plan(projectID, 1)
	if err != nil {
		t.Fatal(err)
	}
	if got.ProjectID != projectID {
		t.Fatalf("plan projectID = %q, want %q", got.ProjectID, projectID)
	}
	if _, err := promptStore.Components(projectID); err != nil {
		t.Fatal(err)
	}
	if _, err := promptStore.ComponentHistory(projectID, "concept:a&b=1"); err != nil {
		t.Fatal(err)
	}

	// Idempotency keys with special characters must round trip too.
	rec := generation.RunRecord{
		Run: domain.GenerationRun{
			ID:             "run-special",
			ProjectID:      projectID,
			OwnerID:        "u1",
			PlanRevision:   1,
			Estimate:       100,
			Reserved:       100,
			Status:         domain.RunReserved,
			IdempotencyKey: "key:a&b=1",
		},
		Scenes:      []domain.GenerationScene{},
		Request:     generation.ConfirmRequest{ProjectID: projectID},
		Outstanding: 100,
	}
	if err := generationStore.Save(rec); err != nil {
		t.Fatal(err)
	}
	byKey, err := generationStore.GetByKey("key:a&b=1")
	if err != nil {
		t.Fatal(err)
	}
	if byKey.Run.ID != "run-special" {
		t.Fatalf("byKey run id = %q", byKey.Run.ID)
	}
	listed, err := generationStore.ListByProject(projectID)
	if err != nil {
		t.Fatal(err)
	}
	if len(listed) != 1 || listed[0].Run.ID != "run-special" {
		t.Fatalf("listed = %+v", listed)
	}
}

func TestD1ProjectStoreRoundTrip(t *testing.T) {
	_, srv := newFakeStateServer()
	defer srv.Close()
	store := NewD1ProjectStore(srv.URL+"/state", "token")

	p := domain.Project{
		ID:               "proj-1",
		OwnerID:          "u1",
		ProductURL:       "https://shopee.co.th/x",
		ProductTitle:     "Serum",
		ThumbnailURL:     "https://img/1.jpg",
		ReferenceImages:  []string{"https://img/1.jpg"},
		Brief:            "brief",
		Format:           "9:16",
		Status:           domain.ProjectDraft,
		LatestPlanRevision: 2,
		LatestRunID:      "run-1",
		CreatedAt:        time.Now().UTC(),
		UpdatedAt:        time.Now().UTC(),
	}
	if err := store.Save(context.Background(), p); err != nil {
		t.Fatal(err)
	}

	got, err := store.Get(context.Background(), "proj-1")
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != "proj-1" || got.ProductTitle != "Serum" || got.LatestPlanRevision != 2 || got.LatestRunID != "run-1" {
		t.Fatalf("project = %+v", got)
	}
	if len(got.ReferenceImages) != 1 || got.ReferenceImages[0] != "https://img/1.jpg" {
		t.Fatalf("referenceImages = %+v", got.ReferenceImages)
	}

	list, err := store.ListByOwner(context.Background(), "u1", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].ID != "proj-1" {
		t.Fatalf("list = %+v", list)
	}
	filtered, err := store.ListByOwner(context.Background(), "u1", "draft", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(filtered) != 1 {
		t.Fatalf("filtered = %+v", filtered)
	}
	none, err := store.ListByOwner(context.Background(), "u1", "completed", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(none) != 0 {
		t.Fatalf("none = %+v", none)
	}

	if _, err := store.Get(context.Background(), "missing"); err != project.ErrNotFound {
		t.Fatalf("err = %v, want project.ErrNotFound", err)
	}
}

func TestD1CharacterStoreRoundTrip(t *testing.T) {
	_, srv := newFakeStateServer()
	defer srv.Close()
	store := NewD1CharacterStore(srv.URL+"/state", "token")

	c := domain.CharacterAsset{
		ID:                "char-1",
		OwnerID:           "u1",
		Name:              "เสื้อผ้า & ของใช้",
		SourceURI:         "https://img/face.jpg",
		Status:            "active",
		Version:           1,
		ConsentVersion:    "v1",
		ConsentAcceptedAt: time.Now().UTC(),
		CreatedAt:         time.Now().UTC(),
		UpdatedAt:         time.Now().UTC(),
	}
	if err := store.Save(context.Background(), c); err != nil {
		t.Fatal(err)
	}

	got, err := store.Get(context.Background(), "char-1")
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != "char-1" || got.Name != "เสื้อผ้า & ของใช้" || got.ConsentVersion != "v1" {
		t.Fatalf("character = %+v", got)
	}

	list, err := store.ListByOwner(context.Background(), "u1")
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].ID != "char-1" {
		t.Fatalf("list = %+v", list)
	}

	// Soft-delete: the row stays fetchable but disappears from listings.
	deletedAt := time.Now().UTC()
	c.Status = "deleted"
	c.DeletedAt = &deletedAt
	if err := store.Save(context.Background(), c); err != nil {
		t.Fatal(err)
	}
	list, err = store.ListByOwner(context.Background(), "u1")
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 0 {
		t.Fatalf("list after soft-delete = %+v", list)
	}
	if _, err := store.Get(context.Background(), "char-1"); err != nil {
		t.Fatalf("Get after soft-delete: %v", err)
	}

	if _, err := store.Get(context.Background(), "missing"); err != character.ErrNotFound {
		t.Fatalf("err = %v, want character.ErrNotFound", err)
	}
}

func TestD1ProjectAndCharacterStoresEscapeSpecialCharacters(t *testing.T) {
	_, srv := newFakeStateServer()
	defer srv.Close()
	projectStore := NewD1ProjectStore(srv.URL+"/state", "token")
	characterStore := NewD1CharacterStore(srv.URL+"/state", "token")

	ownerID := "u:a&b=1"
	p := domain.Project{
		ID:        "proj-special",
		OwnerID:   ownerID,
		ProductTitle: "เสื้อผ้า & ของใช้",
		Status:    domain.ProjectDraft,
		CreatedAt: time.Now().UTC(),
		UpdatedAt: time.Now().UTC(),
	}
	if err := projectStore.Save(context.Background(), p); err != nil {
		t.Fatal(err)
	}
	got, err := projectStore.Get(context.Background(), "proj-special")
	if err != nil {
		t.Fatal(err)
	}
	if got.OwnerID != ownerID || got.ProductTitle != "เสื้อผ้า & ของใช้" {
		t.Fatalf("project = %+v", got)
	}
	list, err := projectStore.ListByOwner(context.Background(), ownerID, "", "เสื้อผ้า & ของใช้")
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].ID != "proj-special" {
		t.Fatalf("list = %+v", list)
	}

	c := domain.CharacterAsset{
		ID:        "char-special",
		OwnerID:   ownerID,
		Name:      "เสื้อผ้า & ของใช้",
		SourceURI: "https://img/face.jpg",
		Status:    "active",
		Version:   1,
		CreatedAt: time.Now().UTC(),
		UpdatedAt: time.Now().UTC(),
	}
	if err := characterStore.Save(context.Background(), c); err != nil {
		t.Fatal(err)
	}
	gotChar, err := characterStore.Get(context.Background(), "char-special")
	if err != nil {
		t.Fatal(err)
	}
	if gotChar.OwnerID != ownerID {
		t.Fatalf("character = %+v", gotChar)
	}
	charList, err := characterStore.ListByOwner(context.Background(), ownerID)
	if err != nil {
		t.Fatal(err)
	}
	if len(charList) != 1 || charList[0].ID != "char-special" {
		t.Fatalf("charList = %+v", charList)
	}
}

func TestFetchPricingConfig(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/state/pricing" {
			http.NotFound(w, r)
			return
		}
		if r.Header.Get("X-State-Token") != "tok" {
			writeFakeError(w, http.StatusUnauthorized, "unauthorized", "bad token")
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"rates": []map[string]any{
				{
					"id":                 "happy-wan-r2v:720p:v1",
					"provider":           "higgsfield",
					"model":              "alibaba/happy-wan/reference-to-video",
					"resolution":         "720p",
					"userPriceSatangSec": 400,
					"costUsdMicrosSec":   100000,
					"markupBps":          0,
					"version":            "v1",
					"effectiveFrom":      "2026-12-27T00:00:00Z",
				},
				{
					"id":                 "happy-wan-r2v:480p:v1",
					"provider":           "higgsfield",
					"model":              "alibaba/happy-wan/reference-to-video",
					"resolution":         "480p",
					"userPriceSatangSec": 200,
					"costUsdMicrosSec":   50000,
					"markupBps":          0,
					"version":            "v1",
					"effectiveFrom":      "2026-12-27T00:00:00Z",
				},
			},
		})
	}))
	defer srv.Close()

	cfg, err := FetchPricingConfig(context.Background(), srv.URL+"/state", "tok", "higgsfield", "alibaba/happy-wan/reference-to-video")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.THBPerSecond480p != 200 || cfg.THBPerSecond720p != 400 || cfg.THBPerSecond != 400 || cfg.Version != "v1" {
		t.Fatalf("cfg = %+v", cfg)
	}
}
