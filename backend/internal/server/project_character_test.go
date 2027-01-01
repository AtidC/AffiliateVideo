package server

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/AtidC/AffiliateVideo/backend/internal/domain"
)

func TestProjectEndpointsAuthAndCRUD(t *testing.T) {
	s := newCreativeServer()
	h := s.Handler()

	// 401 without X-User-ID.
	if rec := doJSON(t, h, http.MethodPost, "/v1/projects", map[string]any{"productTitle": "Serum"}); rec.Code != http.StatusUnauthorized {
		t.Fatalf("create no user status = %d", rec.Code)
	}
	if rec := doJSON(t, h, http.MethodGet, "/v1/projects", nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("list no user status = %d", rec.Code)
	}
	if rec := doJSON(t, h, http.MethodGet, "/v1/projects/p1", nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("get no user status = %d", rec.Code)
	}

	// 400 with an invalid Shopee URL or empty title.
	if rec := doJSONWithUser(t, h, http.MethodPost, "/v1/projects", "u1", map[string]any{
		"productTitle": "Serum", "productUrl": "https://evil.example.com/x",
	}); rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid url status = %d body=%s", rec.Code, rec.Body.String())
	}
	if rec := doJSONWithUser(t, h, http.MethodPost, "/v1/projects", "u1", map[string]any{}); rec.Code != http.StatusBadRequest {
		t.Fatalf("empty title status = %d", rec.Code)
	}

	// Create happy path.
	rec := doJSONWithUser(t, h, http.MethodPost, "/v1/projects", "u1", map[string]any{
		"productTitle":    "Serum",
		"productUrl":      "https://shopee.co.th/x",
		"referenceImages": []string{"https://img/1.jpg"},
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create status = %d body=%s", rec.Code, rec.Body.String())
	}
	var created struct {
		ID        string `json:"id"`
		Status    string `json:"status"`
		Format    string `json:"format"`
		Thumbnail string `json:"thumbnailUrl"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &created)
	if created.Status != "draft" || created.Format != "9:16" || created.Thumbnail != "https://img/1.jpg" {
		t.Fatalf("created = %+v", created)
	}

	// Get by owner works; cross-owner is 403.
	if rec := doJSONWithUser(t, h, http.MethodGet, "/v1/projects/"+created.ID, "u1", nil); rec.Code != http.StatusOK {
		t.Fatalf("get status = %d", rec.Code)
	}
	if rec := doJSONWithUser(t, h, http.MethodGet, "/v1/projects/"+created.ID, "u2", nil); rec.Code != http.StatusForbidden {
		t.Fatalf("cross-owner get status = %d", rec.Code)
	}
	if rec := doJSONWithUser(t, h, http.MethodGet, "/v1/projects/missing", "u1", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("missing get status = %d", rec.Code)
	}

	// List with filters.
	rec = doJSONWithUser(t, h, http.MethodGet, "/v1/projects?status=draft&q=serum", "u1", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("list status = %d", rec.Code)
	}
	var list struct {
		Projects []struct {
			ID string `json:"id"`
		} `json:"projects"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &list)
	if len(list.Projects) != 1 || list.Projects[0].ID != created.ID {
		t.Fatalf("list = %+v", list.Projects)
	}
	rec = doJSONWithUser(t, h, http.MethodGet, "/v1/projects?status=completed", "u1", nil)
	_ = json.Unmarshal(rec.Body.Bytes(), &list)
	if len(list.Projects) != 0 {
		t.Fatalf("completed list = %+v", list.Projects)
	}

	// Update reference images works for owner; rejects cross-owner and empty list.
	if rec := doJSON(t, h, http.MethodPatch, "/v1/projects/"+created.ID, map[string]any{"referenceImages": []string{"https://img/2.jpg"}}); rec.Code != http.StatusUnauthorized {
		t.Fatalf("patch no user status = %d", rec.Code)
	}
	if rec := doJSONWithUser(t, h, http.MethodPatch, "/v1/projects/"+created.ID, "u2", map[string]any{"referenceImages": []string{"https://img/2.jpg"}}); rec.Code != http.StatusForbidden {
		t.Fatalf("patch cross-owner status = %d", rec.Code)
	}
	if rec := doJSONWithUser(t, h, http.MethodPatch, "/v1/projects/"+created.ID, "u1", map[string]any{"referenceImages": []string{}}); rec.Code != http.StatusBadRequest {
		t.Fatalf("patch empty refs status = %d", rec.Code)
	}
	rec = doJSONWithUser(t, h, http.MethodPatch, "/v1/projects/"+created.ID, "u1", map[string]any{"referenceImages": []string{"https://img/2.jpg", "https://img/3.jpg"}})
	if rec.Code != http.StatusOK {
		t.Fatalf("patch refs status = %d body=%s", rec.Code, rec.Body.String())
	}
	var updated struct {
		ReferenceImages []string `json:"referenceImages"`
		Thumbnail       string   `json:"thumbnailUrl"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &updated)
	if len(updated.ReferenceImages) != 2 || updated.Thumbnail != "https://img/2.jpg" {
		t.Fatalf("updated refs = %+v", updated)
	}
}

func TestCharacterEndpointsAuthConsentAndCRUD(t *testing.T) {
	s := newCreativeServer()
	h := s.Handler()

	// 401 without X-User-ID.
	if rec := doJSON(t, h, http.MethodPost, "/v1/characters", map[string]any{"name": "A"}); rec.Code != http.StatusUnauthorized {
		t.Fatalf("create no user status = %d", rec.Code)
	}
	if rec := doJSON(t, h, http.MethodGet, "/v1/characters", nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("list no user status = %d", rec.Code)
	}

	// 422 consent_required when consent is missing.
	if rec := doJSONWithUser(t, h, http.MethodPost, "/v1/characters", "u1", map[string]any{
		"name": "A", "sourceUri": "https://img/1.jpg",
	}); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("missing consent status = %d body=%s", rec.Code, rec.Body.String())
	}
	var consentErr struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	rec := doJSONWithUser(t, h, http.MethodPost, "/v1/characters", "u1", map[string]any{
		"name": "A", "sourceUri": "https://img/1.jpg",
	})
	_ = json.Unmarshal(rec.Body.Bytes(), &consentErr)
	if consentErr.Error.Code != "consent_required" {
		t.Fatalf("error code = %q", consentErr.Error.Code)
	}

	// 400 with empty name.
	if rec := doJSONWithUser(t, h, http.MethodPost, "/v1/characters", "u1", map[string]any{
		"consentAccepted": true, "consentVersion": "v1",
	}); rec.Code != http.StatusBadRequest {
		t.Fatalf("empty name status = %d", rec.Code)
	}

	// Create happy path.
	rec = doJSONWithUser(t, h, http.MethodPost, "/v1/characters", "u1", map[string]any{
		"name": "เสื้อผ้า & ของใช้", "sourceUri": "https://img/1.jpg",
		"consentAccepted": true, "consentVersion": "v1",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create status = %d body=%s", rec.Code, rec.Body.String())
	}
	var created struct {
		ID      string `json:"id"`
		Status  string `json:"status"`
		Version int    `json:"version"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &created)
	if created.Status != "active" || created.Version != 1 {
		t.Fatalf("created = %+v", created)
	}

	// List, get, rename, delete.
	rec = doJSONWithUser(t, h, http.MethodGet, "/v1/characters", "u1", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("list status = %d", rec.Code)
	}
	var list struct {
		Characters []struct {
			ID string `json:"id"`
		} `json:"characters"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &list)
	if len(list.Characters) != 1 || list.Characters[0].ID != created.ID {
		t.Fatalf("list = %+v", list.Characters)
	}

	if rec := doJSONWithUser(t, h, http.MethodGet, "/v1/characters/"+created.ID, "u2", nil); rec.Code != http.StatusForbidden {
		t.Fatalf("cross-owner get status = %d", rec.Code)
	}
	if rec := doJSONWithUser(t, h, http.MethodPatch, "/v1/characters/"+created.ID, "u2", map[string]any{"name": "x"}); rec.Code != http.StatusForbidden {
		t.Fatalf("cross-owner rename status = %d", rec.Code)
	}
	if rec := doJSONWithUser(t, h, http.MethodDelete, "/v1/characters/"+created.ID, "u2", nil); rec.Code != http.StatusForbidden {
		t.Fatalf("cross-owner delete status = %d", rec.Code)
	}

	rec = doJSONWithUser(t, h, http.MethodPatch, "/v1/characters/"+created.ID, "u1", map[string]any{"name": "Renamed"})
	if rec.Code != http.StatusOK {
		t.Fatalf("rename status = %d body=%s", rec.Code, rec.Body.String())
	}
	var renamed struct {
		Name    string `json:"name"`
		Version int    `json:"version"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &renamed)
	if renamed.Name != "Renamed" || renamed.Version != 2 {
		t.Fatalf("renamed = %+v", renamed)
	}

	rec = doJSONWithUser(t, h, http.MethodDelete, "/v1/characters/"+created.ID, "u1", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("delete status = %d", rec.Code)
	}
	var deleted struct {
		OK bool `json:"ok"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &deleted)
	if !deleted.OK {
		t.Fatalf("deleted = %+v", deleted)
	}
	rec = doJSONWithUser(t, h, http.MethodGet, "/v1/characters/"+created.ID, "u1", nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("get after delete status = %d", rec.Code)
	}
	rec = doJSONWithUser(t, h, http.MethodGet, "/v1/characters", "u1", nil)
	_ = json.Unmarshal(rec.Body.Bytes(), &list)
	if len(list.Characters) != 0 {
		t.Fatalf("list after delete = %+v", list.Characters)
	}
}

func TestProjectLatestSyncBestEffort(t *testing.T) {
	s := newCreativeServer()
	h := s.Handler()

	if rec := doJSONWithUser(t, h, http.MethodPost, "/v1/wallet/topups", "u1", map[string]any{"amountSatang": 50000, "idempotencyKey": "k1"}); rec.Code != http.StatusCreated {
		t.Fatalf("topup status = %d", rec.Code)
	}
	// Create a project owned by u1.
	rec := doJSONWithUser(t, h, http.MethodPost, "/v1/projects", "u1", map[string]any{"productTitle": "Serum"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create project status = %d", rec.Code)
	}
	var project struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &project)

	// Creative preview syncs latestPlanRevision (best-effort, async since the
	// 201 response must not wait on the project update).
	if rec := doJSONWithUser(t, h, http.MethodPost, "/v1/projects/"+project.ID+"/prompt", "u1", map[string]any{"productTitle": "Serum"}); rec.Code != http.StatusCreated {
		t.Fatalf("preview status = %d", rec.Code)
	}
	var got struct {
		LatestPlanRevision int    `json:"latestPlanRevision"`
		LatestRunID        string `json:"latestRunId"`
		Status             string `json:"status"`
	}
	deadline := time.Now().Add(1 * time.Second)
	for {
		rec = doJSONWithUser(t, h, http.MethodGet, "/v1/projects/"+project.ID, "u1", nil)
		_ = json.Unmarshal(rec.Body.Bytes(), &got)
		if got.LatestPlanRevision == 1 || time.Now().After(deadline) {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if got.LatestPlanRevision != 1 {
		t.Fatalf("latestPlanRevision = %d, want 1", got.LatestPlanRevision)
	}

	// Confirm-and-generate syncs latestRunId and the status derived from the
	// run status (StubGenerator completes immediately -> completed).
	confirmBody := map[string]any{
		"planRevision":   1,
		"idempotencyKey": "sync-confirm",
		"aspectRatio":    "9:16",
		"resolution":     "720p",
		"references":     []map[string]string{{"type": "product_image", "url": "https://img.example.com/p.jpg"}},
	}
	rec = doJSONWithUser(t, h, http.MethodPost, "/v1/projects/"+project.ID+"/generation-runs", "u1", confirmBody)
	if rec.Code != http.StatusCreated {
		t.Fatalf("confirm status = %d body=%s", rec.Code, rec.Body.String())
	}
	var run struct {
		ID     string `json:"id"`
		Status string `json:"status"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &run)
	rec = doJSONWithUser(t, h, http.MethodGet, "/v1/projects/"+project.ID, "u1", nil)
	_ = json.Unmarshal(rec.Body.Bytes(), &got)
	if got.LatestRunID != run.ID {
		t.Fatalf("project after confirm = %+v", got)
	}
	if got.Status != string(projectStatusForRun(domain.RunStatus(run.Status))) {
		t.Fatalf("project status = %q, want %q for run status %q", got.Status, projectStatusForRun(domain.RunStatus(run.Status)), run.Status)
	}

	// List project generation runs returns only owner's runs.
	if rec := doJSON(t, h, http.MethodGet, "/v1/projects/"+project.ID+"/generation-runs", nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("list runs no user status = %d", rec.Code)
	}
	rec = doJSONWithUser(t, h, http.MethodGet, "/v1/projects/"+project.ID+"/generation-runs", "u1", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("list runs status = %d body=%s", rec.Code, rec.Body.String())
	}
	var runList struct {
		Runs []struct {
			Run struct {
				ID string `json:"id"`
			} `json:"run"`
		} `json:"runs"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &runList)
	if len(runList.Runs) != 1 || runList.Runs[0].Run.ID != run.ID {
		t.Fatalf("runList = %+v", runList.Runs)
	}
	rec = doJSONWithUser(t, h, http.MethodGet, "/v1/projects/"+project.ID+"/generation-runs", "u2", nil)
	_ = json.Unmarshal(rec.Body.Bytes(), &runList)
	if len(runList.Runs) != 0 {
		t.Fatalf("cross-owner runList = %+v", runList.Runs)
	}

	// Poll keeps the status in sync with the run.
	rec = doJSONWithUser(t, h, http.MethodPost, "/v1/generation-runs/"+run.ID+"/sync", "u1", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("poll status = %d", rec.Code)
	}
	rec = doJSONWithUser(t, h, http.MethodGet, "/v1/projects/"+project.ID, "u1", nil)
	_ = json.Unmarshal(rec.Body.Bytes(), &got)
	if got.Status != string(projectStatusForRun(domain.RunStatus(run.Status))) {
		t.Fatalf("project status after poll = %q, want %q for run status %q", got.Status, projectStatusForRun(domain.RunStatus(run.Status)), run.Status)
	}

	// A project owned by another user is never synced.
	if rec := doJSONWithUser(t, h, http.MethodPost, "/v1/projects", "u2", map[string]any{"productTitle": "Other"}); rec.Code != http.StatusCreated {
		t.Fatalf("create other project status = %d", rec.Code)
	}
	if rec := doJSONWithUser(t, h, http.MethodPost, "/v1/projects/other-id/prompt", "u2", map[string]any{"productTitle": "Other"}); rec.Code != http.StatusCreated {
		t.Fatalf("preview other status = %d", rec.Code)
	}
	rec = doJSONWithUser(t, h, http.MethodGet, "/v1/projects/other-id", "u2", nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("unknown project get status = %d", rec.Code)
	}
}
