package generation

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/AtidC/AffiliateVideo/backend/internal/adapter/video"
	"github.com/AtidC/AffiliateVideo/backend/internal/domain"
	"github.com/AtidC/AffiliateVideo/backend/internal/pricing"
	"github.com/AtidC/AffiliateVideo/backend/internal/usecase/wallet"
)

type scriptedGenerator struct {
	mu       sync.Mutex
	submitFn func(req video.SceneRequest) (*video.Job, error)
	pollFn   func(id string) (*video.Job, error)
	submits  []video.SceneRequest
}

func (g *scriptedGenerator) Name() string { return "scripted" }
func (g *scriptedGenerator) Submit(ctx context.Context, req video.SceneRequest) (*video.Job, error) {
	g.mu.Lock()
	g.submits = append(g.submits, req)
	g.mu.Unlock()
	return g.submitFn(req)
}
func (g *scriptedGenerator) Poll(ctx context.Context, id string) (*video.Job, error) {
	return g.pollFn(id)
}

func testPricing() pricing.Config {
	return pricing.Config{Version: "test", THBPerSecond: 700}
}

func testScenes() []ScenePlan {
	return []ScenePlan{
		{SceneID: "scene-01", DurationSeconds: 5, R2VPrompt: "hook"},
		{SceneID: "scene-02", DurationSeconds: 5, R2VPrompt: "product"},
		{SceneID: "scene-03", DurationSeconds: 5, R2VPrompt: "cta"},
	}
}

func testRefs() []video.ReferenceInput {
	return []video.ReferenceInput{{Type: "product_image", URL: "https://img.example.com/p.jpg"}}
}

func fundedLedger(t *testing.T) *wallet.Ledger {
	t.Helper()
	l := wallet.NewLedger()
	if err := l.Topup(context.Background(), "u1", 50000, "t1", "topup-1"); err != nil {
		t.Fatal(err)
	}
	return l
}

func mustWallet(t *testing.T, l *wallet.Ledger, userID string) domain.Wallet {
	t.Helper()
	w, err := l.Wallet(context.Background(), userID)
	if err != nil {
		t.Fatal(err)
	}
	return w
}

func TestConfirmAndGenerateSuccess(t *testing.T) {
	ledger := fundedLedger(t)
	gen := &scriptedGenerator{
		submitFn: func(req video.SceneRequest) (*video.Job, error) {
			return &video.Job{ProviderJobID: "job-" + req.Prompt, Status: "succeeded", OutputURL: "https://cdn/" + req.Prompt + ".mp4"}, nil
		},
	}
	svc := NewService(ledger, gen, testPricing())
	run, err := svc.ConfirmAndGenerate(context.Background(), ConfirmRequest{
		ProjectID: "p1", OwnerID: "u1", PlanRevision: 1,
		Scenes: testScenes(), References: testRefs(), AspectRatio: "9:16", Resolution: "720p",
		IdempotencyKey: "confirm-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if run.Status != domain.RunSucceeded {
		t.Fatalf("status = %s", run.Status)
	}
	if run.Estimate != 10500 || run.Actual != 10500 {
		t.Fatalf("estimate=%d actual=%d", run.Estimate, run.Actual)
	}
	w, err := ledger.Wallet(context.Background(), "u1")
	if err != nil {
		t.Fatal(err)
	}
	if w.Available != 39500 || w.Reserved != 0 {
		t.Fatalf("wallet = %+v", w)
	}
	scenes, _ := svc.Scenes(run.ID)
	if len(scenes) != 3 {
		t.Fatalf("scenes = %d", len(scenes))
	}
	for _, sc := range scenes {
		if sc.Status != domain.SceneSucceeded || sc.OutputURI == "" {
			t.Fatalf("scene = %+v", sc)
		}
	}
}

func TestConfirmRequiresReferences(t *testing.T) {
	svc := NewService(fundedLedger(t), &scriptedGenerator{}, testPricing())
	_, err := svc.ConfirmAndGenerate(context.Background(), ConfirmRequest{
		ProjectID: "p1", OwnerID: "u1", Scenes: testScenes(),
	})
	if !errors.Is(err, ErrInvalidState) {
		t.Fatalf("err = %v, want ErrInvalidState", err)
	}

}

func TestEstimateSupports480p720pAnd45Seconds(t *testing.T) {
	svc := NewService(fundedLedger(t), &scriptedGenerator{}, testPricing())
	for _, tc := range []struct {
		resolution string
		want       domain.Satang
	}{
		{resolution: "480p", want: 31500},
		{resolution: "720p", want: 31500},
	} {
		got, err := svc.Estimate(45, tc.resolution)
		if err != nil {
			t.Fatal(err)
		}
		if got != tc.want {
			t.Fatalf("%s estimate = %d want %d", tc.resolution, got, tc.want)
		}
	}
}

func TestConfirmResolutionHandling(t *testing.T) {
	for _, tc := range []struct {
		name       string
		resolution string
		wantErr    error
	}{
		{name: "empty defaults to 720p", resolution: "", wantErr: nil},
		{name: "480p accepted", resolution: "480p", wantErr: nil},
		{name: "720p accepted", resolution: "720p", wantErr: nil},
		{name: "1080p rejected", resolution: "1080p", wantErr: ErrInvalidState},
		{name: "invalid rejected", resolution: "invalid", wantErr: ErrInvalidState},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ledger := fundedLedger(t)
			var submitted video.SceneRequest
			gen := &scriptedGenerator{
				submitFn: func(req video.SceneRequest) (*video.Job, error) {
					submitted = req
					return &video.Job{ProviderJobID: "job", Status: "succeeded", OutputURL: "https://cdn/x.mp4"}, nil
				},
			}
			svc := NewService(ledger, gen, testPricing())
			run, err := svc.ConfirmAndGenerate(context.Background(), ConfirmRequest{
				ProjectID: "p1", OwnerID: "u1", PlanRevision: 1,
				Scenes: testScenes(), References: testRefs(), AspectRatio: "9:16",
				Resolution: tc.resolution, IdempotencyKey: "confirm-resolution",
			})
			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("err = %v, want %v", err, tc.wantErr)
				}
				if w := mustWallet(t, ledger, "u1"); w.Available != 50000 || w.Reserved != 0 {
					t.Fatalf("wallet after rejection = %+v", w)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			wantSubmitted := tc.resolution
			if wantSubmitted == "" {
				wantSubmitted = "720p"
			}
			if submitted.Resolution != wantSubmitted {
				t.Fatalf("submitted resolution = %q, want %q", submitted.Resolution, wantSubmitted)
			}
			// 15s at 700 satang/s = 10500 satang regardless of 480p/720p.
			if run.Estimate != 10500 || run.Actual != 10500 {
				t.Fatalf("estimate=%d actual=%d", run.Estimate, run.Actual)
			}
			if w := mustWallet(t, ledger, "u1"); w.Available != 39500 || w.Reserved != 0 {
				t.Fatalf("wallet = %+v", w)
			}
		})
	}
}

func TestConfirmInsufficientFunds(t *testing.T) {
	ledger := wallet.NewLedger()
	svc := NewService(ledger, &scriptedGenerator{}, testPricing())
	_, err := svc.ConfirmAndGenerate(context.Background(), ConfirmRequest{
		ProjectID: "p1", OwnerID: "u1", Scenes: testScenes(), References: testRefs(),
	})
	if !errors.Is(err, ErrInsufficientFunds) {
		t.Fatalf("err = %v, want ErrInsufficientFunds", err)
	}
	if w := mustWallet(t, ledger, "u1"); w.Available != 0 || w.Reserved != 0 {
		t.Fatalf("wallet = %+v", w)
	}
}

func TestConfirmIdempotent(t *testing.T) {
	ledger := fundedLedger(t)
	gen := &scriptedGenerator{
		submitFn: func(req video.SceneRequest) (*video.Job, error) {
			return &video.Job{ProviderJobID: "job", Status: "succeeded", OutputURL: "https://cdn/x.mp4"}, nil
		},
	}
	svc := NewService(ledger, gen, testPricing())
	req := ConfirmRequest{ProjectID: "p1", OwnerID: "u1", Scenes: testScenes(), References: testRefs(), IdempotencyKey: "same"}
	first, err := svc.ConfirmAndGenerate(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	second, err := svc.ConfirmAndGenerate(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	if first.ID != second.ID {
		t.Fatalf("ids differ: %s vs %s", first.ID, second.ID)
	}
	if len(gen.submits) != 3 {
		t.Fatalf("submits = %d, want 3 (no duplicate submission)", len(gen.submits))
	}
	if w := mustWallet(t, ledger, "u1"); w.Available != 39500 {
		t.Fatalf("wallet = %+v", w)
	}
}

func TestRetryOnlyFailedScene(t *testing.T) {
	ledger := fundedLedger(t)
	failSecond := true
	gen := &scriptedGenerator{
		submitFn: func(req video.SceneRequest) (*video.Job, error) {
			if req.Prompt == "product" && failSecond {
				return nil, errors.New("provider timeout")
			}
			return &video.Job{ProviderJobID: "job-" + req.Prompt, Status: "succeeded", OutputURL: "https://cdn/" + req.Prompt + ".mp4"}, nil
		},
	}
	svc := NewService(ledger, gen, testPricing())
	run, err := svc.ConfirmAndGenerate(context.Background(), ConfirmRequest{
		ProjectID: "p1", OwnerID: "u1", Scenes: testScenes(), References: testRefs(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if run.Status != domain.RunFailed {
		t.Fatalf("status = %s", run.Status)
	}
	// 2 succeeded scenes captured (7000), 1 failed scene released (3500).
	if run.Actual != 7000 {
		t.Fatalf("actual = %d", run.Actual)
	}
	if w := mustWallet(t, ledger, "u1"); w.Available != 43000 || w.Reserved != 0 {
		t.Fatalf("wallet after partial failure = %+v", w)
	}

	// Retry only the failed scene.
	failSecond = false
	gen.submits = nil
	run, err = svc.RetryScene(context.Background(), run.ID, "scene-02")
	if err != nil {
		t.Fatal(err)
	}
	if len(gen.submits) != 1 || gen.submits[0].Prompt != "product" {
		t.Fatalf("retry submits = %+v", gen.submits)
	}
	if run.Status != domain.RunSucceeded {
		t.Fatalf("status after retry = %s", run.Status)
	}
	if run.Actual != 10500 {
		t.Fatalf("actual after retry = %d", run.Actual)
	}
	if w := mustWallet(t, ledger, "u1"); w.Available != 39500 || w.Reserved != 0 {
		t.Fatalf("wallet after retry = %+v", w)
	}
	scenes, _ := svc.Scenes(run.ID)
	if scenes[0].ProviderJobID != "job-hook" || scenes[2].ProviderJobID != "job-cta" {
		t.Fatalf("successful scenes were regenerated: %+v", scenes)
	}
}

func TestRetryRejectsSucceededScene(t *testing.T) {
	ledger := fundedLedger(t)
	gen := &scriptedGenerator{
		submitFn: func(req video.SceneRequest) (*video.Job, error) {
			return &video.Job{ProviderJobID: "job", Status: "succeeded", OutputURL: "https://cdn/x.mp4"}, nil
		},
	}
	svc := NewService(ledger, gen, testPricing())
	run, err := svc.ConfirmAndGenerate(context.Background(), ConfirmRequest{
		ProjectID: "p1", OwnerID: "u1", Scenes: testScenes(), References: testRefs(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RetryScene(context.Background(), run.ID, "scene-01"); !errors.Is(err, ErrInvalidState) {
		t.Fatalf("err = %v, want ErrInvalidState", err)
	}
}

func TestPollUpdatesProcessingScenes(t *testing.T) {
	ledger := fundedLedger(t)
	gen := &scriptedGenerator{
		submitFn: func(req video.SceneRequest) (*video.Job, error) {
			return &video.Job{ProviderJobID: "job-" + req.Prompt, Status: "processing"}, nil
		},
		pollFn: func(id string) (*video.Job, error) {
			return &video.Job{ProviderJobID: id, Status: "succeeded", OutputURL: "https://cdn/" + id + ".mp4"}, nil
		},
	}
	svc := NewService(ledger, gen, testPricing())
	run, err := svc.ConfirmAndGenerate(context.Background(), ConfirmRequest{
		ProjectID: "p1", OwnerID: "u1", Scenes: testScenes(), References: testRefs(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if run.Status != domain.RunProcessing {
		t.Fatalf("status = %s", run.Status)
	}
	run, err = svc.Poll(context.Background(), run.ID)
	if err != nil {
		t.Fatal(err)
	}
	if run.Status != domain.RunSucceeded || run.Actual != 10500 {
		t.Fatalf("run = %+v", run)
	}
	if w := mustWallet(t, ledger, "u1"); w.Available != 39500 || w.Reserved != 0 {
		t.Fatalf("wallet = %+v", w)
	}
}

func TestConfirmReferenceQuota(t *testing.T) {
	for _, tc := range []struct {
		name      string
		refs      []video.ReferenceInput
		wantErr   bool
	}{
		{name: "zero product images rejected", refs: []video.ReferenceInput{}, wantErr: true},
		{name: "one product image allowed", refs: testRefs(), wantErr: false},
		{name: "fifty product images rejected", refs: productRefs(50), wantErr: true},
		{name: "two character images rejected", refs: append(testRefs(), video.ReferenceInput{Type: "character_image", URL: "https://img.example.com/c1.jpg"}, video.ReferenceInput{Type: "character_image", URL: "https://img.example.com/c2.jpg"}), wantErr: true},
		{name: "forty nine product plus one character allowed", refs: append(productRefs(49), video.ReferenceInput{Type: "character_image", URL: "https://img.example.com/c.jpg"}), wantErr: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ledger := fundedLedger(t)
			gen := &scriptedGenerator{
				submitFn: func(req video.SceneRequest) (*video.Job, error) {
					return &video.Job{ProviderJobID: "job", Status: "succeeded", OutputURL: "https://cdn/x.mp4"}, nil
				},
			}
			svc := NewService(ledger, gen, testPricing())
			run, err := svc.ConfirmAndGenerate(context.Background(), ConfirmRequest{
				ProjectID: "p1", OwnerID: "u1", PlanRevision: 1,
				Scenes: testScenes(), References: tc.refs, Resolution: "720p",
				IdempotencyKey: "quota-" + tc.name,
			})
			if tc.wantErr {
				if !errors.Is(err, ErrInvalidState) {
					t.Fatalf("err = %v, want ErrInvalidState", err)
				}
				if w := mustWallet(t, ledger, "u1"); w.Available != 50000 || w.Reserved != 0 {
					t.Fatalf("wallet after rejection = %+v", w)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if run.ID == "" {
				t.Fatal("run id is empty")
			}
		})
	}
}

func productRefs(n int) []video.ReferenceInput {
	refs := make([]video.ReferenceInput, 0, n)
	for i := 0; i < n; i++ {
		refs = append(refs, video.ReferenceInput{Type: "product_image", URL: fmt.Sprintf("https://img.example.com/p%d.jpg", i)})
	}
	return refs
}

func TestRunIDCollisionResistant(t *testing.T) {
	ledger := fundedLedger(t)
	gen := &scriptedGenerator{
		submitFn: func(req video.SceneRequest) (*video.Job, error) {
			return &video.Job{ProviderJobID: "job", Status: "succeeded", OutputURL: "https://cdn/x.mp4"}, nil
		},
	}
	svc := NewService(ledger, gen, testPricing())
	first, err := svc.ConfirmAndGenerate(context.Background(), ConfirmRequest{
		ProjectID: "p1", OwnerID: "u1", Scenes: testScenes(), References: testRefs(), IdempotencyKey: "id-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	second, err := svc.ConfirmAndGenerate(context.Background(), ConfirmRequest{
		ProjectID: "p1", OwnerID: "u1", Scenes: testScenes(), References: testRefs(), IdempotencyKey: "id-2",
	})
	if err != nil {
		t.Fatal(err)
	}
	if first.ID == second.ID {
		t.Fatalf("run ids collide: %s", first.ID)
	}
	if len(first.ID) < len("run-") || !strings.Contains(first.ID, "run-") {
		t.Fatalf("run id format = %q", first.ID)
	}
}

func TestGenerationPersistsAcrossRestart(t *testing.T) {
	store := NewMemoryStore()
	ledger := fundedLedger(t)
	gen := &scriptedGenerator{
		submitFn: func(req video.SceneRequest) (*video.Job, error) {
			return &video.Job{ProviderJobID: "job-" + req.Prompt, Status: "succeeded", OutputURL: "https://cdn/" + req.Prompt + ".mp4"}, nil
		},
	}
	first := NewServiceWithStore(ledger, gen, testPricing(), store)
	run, err := first.ConfirmAndGenerate(context.Background(), ConfirmRequest{
		ProjectID: "p1", OwnerID: "u1", Scenes: testScenes(), References: testRefs(), IdempotencyKey: "restart-1",
	})
	if err != nil {
		t.Fatal(err)
	}

	// Simulate a restart: a brand-new Service over the same Store. All reads
	// go through the public API, which must hydrate from the Store.
	second := NewServiceWithStore(ledger, gen, testPricing(), store)
	got, err := second.Run(run.ID)
	if err != nil {
		t.Fatalf("Run after restart: %v", err)
	}
	if got.ID != run.ID || got.Status != domain.RunSucceeded {
		t.Fatalf("run after restart = %+v", got)
	}
	scenes, err := second.Scenes(run.ID)
	if err != nil {
		t.Fatalf("Scenes after restart: %v", err)
	}
	if len(scenes) != 3 {
		t.Fatalf("scenes after restart = %d", len(scenes))
	}

	// Idempotent repeat after restart returns the same run without charging
	// the wallet again.
	before := mustWallet(t, ledger, "u1")
	repeat, err := second.ConfirmAndGenerate(context.Background(), ConfirmRequest{
		ProjectID: "p1", OwnerID: "u1", Scenes: testScenes(), References: testRefs(), IdempotencyKey: "restart-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if repeat.ID != run.ID {
		t.Fatalf("idempotent run id after restart = %s, want %s", repeat.ID, run.ID)
	}
	after := mustWallet(t, ledger, "u1")
	if after.Available != before.Available || after.Reserved != before.Reserved {
		t.Fatalf("wallet changed on idempotent repeat: before %+v after %+v", before, after)
	}

	// A non-terminal run can still be polled across the restart.
	processingGen := &scriptedGenerator{
		submitFn: func(req video.SceneRequest) (*video.Job, error) {
			return &video.Job{ProviderJobID: "job-" + req.Prompt, Status: "processing"}, nil
		},
		pollFn: func(id string) (*video.Job, error) {
			return &video.Job{ProviderJobID: id, Status: "succeeded", OutputURL: "https://cdn/" + id + ".mp4"}, nil
		},
	}
	processingLedger := fundedLedger(t)
	processingFirst := NewServiceWithStore(processingLedger, processingGen, testPricing(), store)
	processingRun, err := processingFirst.ConfirmAndGenerate(context.Background(), ConfirmRequest{
		ProjectID: "p2", OwnerID: "u1", Scenes: testScenes(), References: testRefs(), IdempotencyKey: "restart-2",
	})
	if err != nil {
		t.Fatal(err)
	}
	if processingRun.Status != domain.RunProcessing {
		t.Fatalf("processing run status = %s", processingRun.Status)
	}
	processingSecond := NewServiceWithStore(processingLedger, processingGen, testPricing(), store)
	polled, err := processingSecond.Poll(context.Background(), processingRun.ID)
	if err != nil {
		t.Fatalf("Poll after restart: %v", err)
	}
	if polled.Status != domain.RunSucceeded {
		t.Fatalf("polled run status = %s", polled.Status)
	}
}

type failingStore struct {
	MemoryStore
	failSave bool
}

func (f *failingStore) Save(rec RunRecord) error {
	if f.failSave {
		return errors.New("d1 unavailable")
	}
	return f.MemoryStore.Save(rec)
}

func TestConfirmReleasesFundsWhenPersistFails(t *testing.T) {
	store := &failingStore{failSave: true}
	ledger := fundedLedger(t)
	gen := &scriptedGenerator{
		submitFn: func(req video.SceneRequest) (*video.Job, error) {
			return &video.Job{ProviderJobID: "job", Status: "succeeded", OutputURL: "https://cdn/x.mp4"}, nil
		},
	}
	svc := NewServiceWithStore(ledger, gen, testPricing(), store)
	_, err := svc.ConfirmAndGenerate(context.Background(), ConfirmRequest{
		ProjectID: "p1", OwnerID: "u1", Scenes: testScenes(), References: testRefs(), IdempotencyKey: "persist-fail",
	})
	if err == nil {
		t.Fatal("expected persist error")
	}
	// The reservation must be released so no money is stuck.
	w := mustWallet(t, ledger, "u1")
	if w.Available != 50000 || w.Reserved != 0 {
		t.Fatalf("wallet after persist failure = %+v", w)
	}
}

type countingStore struct {
	*MemoryStore
	updates int
}

func (c *countingStore) Update(rec RunRecord) error {
	c.updates++
	return c.MemoryStore.Update(rec)
}

func TestPollSkipsRedundantStoreUpdatesWhenUnchanged(t *testing.T) {
	store := &countingStore{MemoryStore: NewMemoryStore()}
	ledger := fundedLedger(t)
	phase := "processing"
	gen := &scriptedGenerator{
		submitFn: func(req video.SceneRequest) (*video.Job, error) {
			return &video.Job{ProviderJobID: "job-1", Status: "processing"}, nil
		},
		pollFn: func(id string) (*video.Job, error) {
			if phase == "succeeded" {
				return &video.Job{ProviderJobID: id, Status: "succeeded", OutputURL: "https://cdn/out.mp4"}, nil
			}
			return &video.Job{ProviderJobID: id, Status: "processing"}, nil
		},
	}
	svc := NewServiceWithStore(ledger, gen, testPricing(), store)
	run, err := svc.ConfirmAndGenerate(context.Background(), ConfirmRequest{
		ProjectID:      "p-noop",
		OwnerID:        "u1",
		Scenes:         []ScenePlan{{SceneID: "scene-01", DurationSeconds: 10, R2VPrompt: "p"}},
		References:     testRefs(),
		IdempotencyKey: "noop-poll-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	before := store.updates

	// Unchanged processing poll must not trigger store.Update.
	if _, err := svc.Poll(context.Background(), run.ID); err != nil {
		t.Fatal(err)
	}
	if store.updates != before {
		t.Fatalf("unchanged poll updated store: got %d updates, want %d", store.updates, before)
	}

	// Transitioning processing -> succeeded must persist once and reconcile wallet.
	phase = "succeeded"
	polled, err := svc.Poll(context.Background(), run.ID)
	if err != nil {
		t.Fatal(err)
	}
	if polled.Status != domain.RunSucceeded {
		t.Fatalf("status = %s, want succeeded", polled.Status)
	}
	if store.updates != before+1 {
		t.Fatalf("transition poll updated store %d times, want %d", store.updates-before, 1)
	}
	w := mustWallet(t, ledger, "u1")
	if w.Reserved != 0 || w.Available != 50000-polled.Actual {
		t.Fatalf("wallet after completion = %+v, actual=%d", w, polled.Actual)
	}
}
