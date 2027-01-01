package editor

import (
	"context"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestValidateRemoteMediaURL(t *testing.T) {
	noLookup := func(string) ([]net.IP, error) {
		return []net.IP{net.ParseIP("93.184.216.34")}, nil
	}
	blocked := []string{
		"http://cdn.example.com/a.mp4",
		"https://localhost/a.mp4",
		"https://127.0.0.1/a.mp4",
		"https://169.254.169.254/latest/meta-data",
		"https://10.0.0.1/secret.mp4",
		"https://192.168.1.10/a.mp4",
	}
	for _, raw := range blocked {
		if err := validateRemoteMediaURLWithLookup(raw, noLookup); err == nil {
			t.Fatalf("expected %q to be blocked", raw)
		}
	}
	if err := validateRemoteMediaURLWithLookup("https://cdn.example.com/video.mp4", noLookup); err != nil {
		t.Fatalf("expected public https URL allowed, got %v", err)
	}
}

func TestBuildFFmpegArgsMultiTrack(t *testing.T) {
	spec := ExportSpec{
		Resolution:    "720p",
		OriginalSound: true,
		VideoClips: []VideoClipSpec{
			{UploadKey: "v0", SrcIn: 0, SrcOut: 2, Speed: 1, Volume: 100},
			{UploadKey: "v1", SrcIn: 0, SrcOut: 2, Speed: 2, Volume: 50},
		},
		AudioClips: []AudioClipSpec{
			{UploadKey: "a0", Start: 0.5, SrcIn: 0, SrcOut: 1.5, Volume: 100, Kind: "voice"},
			{UploadKey: "a1", Start: 0, SrcIn: 0, SrcOut: 3, Volume: 40, Kind: "music"},
		},
	}
	dur, err := spec.ValidateAndNormalize()
	if err != nil {
		t.Fatal(err)
	}
	if dur != 3.0 {
		t.Fatalf("dur = %.2f, want 3.0", dur)
	}
	args, err := BuildFFmpegArgs(spec, []string{"v0.mp4", "v1.mp4"}, []bool{true, false}, []string{"vo.wav", "bgm.wav"}, dur, "out.mp4")
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(args, " ")
	for _, want := range []string{
		"scale=720:1280",
		"concat=n=2:v=1:a=0[vbase]",
		"anullsrc=",
		"adelay=500|500",
		"amix=inputs=3",
		"-c:v libx264",
		"-c:a aac",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("args missing %q:\n%s", want, joined)
		}
	}
	if strings.Contains(joined, "drawtext=") {
		t.Fatalf("unexpected drawtext filter in args:\n%s", joined)
	}
}

func TestResolutionValidationAndDimensions(t *testing.T) {
	baseClip := []VideoClipSpec{{UploadKey: "v0", SrcIn: 0, SrcOut: 2, Speed: 1, Volume: 100}}

	spec480 := ExportSpec{Resolution: "480p", VideoClips: baseClip}
	dur, err := spec480.ValidateAndNormalize()
	if err != nil {
		t.Fatalf("expected 480p valid, got %v", err)
	}
	args480, err := BuildFFmpegArgs(spec480, []string{"v0.mp4"}, []bool{false}, nil, dur, "out.mp4")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(args480, " "), "scale=480:854") {
		t.Fatalf("expected scale=480:854 for 480p, got %s", strings.Join(args480, " "))
	}

	specDefault := ExportSpec{VideoClips: baseClip}
	if _, err := specDefault.ValidateAndNormalize(); err != nil {
		t.Fatalf("expected empty resolution valid, got %v", err)
	}
	if specDefault.Resolution != "720p" {
		t.Fatalf("expected default resolution 720p, got %q", specDefault.Resolution)
	}

	spec1080 := ExportSpec{Resolution: "1080p", VideoClips: baseClip}
	if _, err := spec1080.ValidateAndNormalize(); err == nil {
		t.Fatal("expected 1080p to be rejected")
	}
}

func TestExporterRenderIntegration(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
	tmp := t.TempDir()
	v1 := filepath.Join(tmp, "v1.mp4")
	v2 := filepath.Join(tmp, "v2.mp4")
	vo := filepath.Join(tmp, "vo.wav")

	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("ffmpeg", append([]string{"-y", "-loglevel", "error"}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("ffmpeg %v failed: %v: %s", args, err, string(out))
		}
	}
	run("-f", "lavfi", "-i", "color=c=red:s=360x640:d=1", "-f", "lavfi", "-i", "sine=frequency=440:duration=1", "-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", "aac", v1)
	run("-f", "lavfi", "-i", "color=c=blue:s=360x640:d=1", "-c:v", "libx264", "-pix_fmt", "yuv420p", v2)
	run("-f", "lavfi", "-i", "sine=frequency=660:duration=1", vo)

	spec := ExportSpec{
		Resolution:    "720p",
		OriginalSound: true,
		VideoClips: []VideoClipSpec{
			{UploadKey: "file_0", SrcIn: 0, SrcOut: 1, Speed: 1, Volume: 80},
			{UploadKey: "file_1", SrcIn: 0, SrcOut: 1, Speed: 1, Volume: 100},
		},
		AudioClips: []AudioClipSpec{
			{UploadKey: "file_2", Start: 0.2, SrcIn: 0, SrcOut: 0.8, Volume: 100, Kind: "voice"},
		},
	}

	outPath, cleanup, err := NewExporter().Render(context.Background(), spec, map[string]string{
		"file_0": v1,
		"file_1": v2,
		"file_2": vo,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()

	info, err := os.Stat(outPath)
	if err != nil {
		t.Fatal(err)
	}
	if info.Size() < 1000 {
		t.Fatalf("rendered mp4 too small: %d bytes", info.Size())
	}
}
