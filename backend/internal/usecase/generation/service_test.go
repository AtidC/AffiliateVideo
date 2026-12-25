package generation

import (
	"context"
	"errors"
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
