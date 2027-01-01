package editor

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const (
	MaxVideoClips     = 20
	MaxAudioClips     = 20
	MaxTotalDuration  = 120.0
	MaxDownloadBytes  = 80 << 20 // 80 MB per remote media file
	DownloadTimeout   = 30 * time.Second
	FFmpegRenderLimit = 120 * time.Second
)

var (
	ErrInvalidSpec = errors.New("invalid export spec")
	ErrSSRFBlocked = errors.New("blocked remote media URL")
	ErrNoFFmpeg    = errors.New("ffmpeg binary not found")
)

type VideoClipSpec struct {
	SourceURL string  `json:"sourceUrl,omitempty"`
	UploadKey string  `json:"uploadKey,omitempty"`
	SrcIn     float64 `json:"srcIn"`
	SrcOut    float64 `json:"srcOut"`
	Speed     float64 `json:"speed"`
	Volume    int     `json:"volume"` // 0-200
}

type AudioClipSpec struct {
	SourceURL string  `json:"sourceUrl,omitempty"`
	UploadKey string  `json:"uploadKey,omitempty"`
	Start     float64 `json:"start"`
	SrcIn     float64 `json:"srcIn"`
	SrcOut    float64 `json:"srcOut"`
	Volume    int     `json:"volume"` // 0-200
	Kind      string  `json:"kind"`   // voice, music
}

type ExportSpec struct {
	Resolution    string          `json:"resolution"` // 480p, 720p
	OriginalSound bool            `json:"originalSound"`
	VideoClips    []VideoClipSpec `json:"videoClips"`
	AudioClips    []AudioClipSpec `json:"audioClips"`
}

func (s *ExportSpec) ValidateAndNormalize() (float64, error) {
	if s.Resolution == "" {
		s.Resolution = "720p"
	}
	if s.Resolution != "480p" && s.Resolution != "720p" {
		return 0, fmt.Errorf("%w: resolution must be 480p or 720p", ErrInvalidSpec)
	}
	if len(s.VideoClips) < 1 || len(s.VideoClips) > MaxVideoClips {
		return 0, fmt.Errorf("%w: videoClips count must be between 1 and %d", ErrInvalidSpec, MaxVideoClips)
	}
	if len(s.AudioClips) > MaxAudioClips {
		return 0, fmt.Errorf("%w: audioClips count must not exceed %d", ErrInvalidSpec, MaxAudioClips)
	}

	totalDur := 0.0
	for i := range s.VideoClips {
		c := &s.VideoClips[i]
		if strings.TrimSpace(c.SourceURL) == "" && strings.TrimSpace(c.UploadKey) == "" {
			return 0, fmt.Errorf("%w: videoClips[%d] missing sourceUrl/uploadKey", ErrInvalidSpec, i)
		}
		if c.SrcIn < 0 || c.SrcOut <= c.SrcIn {
			return 0, fmt.Errorf("%w: videoClips[%d] invalid trim range", ErrInvalidSpec, i)
		}
		if c.Speed <= 0 {
			c.Speed = 1
		}
		if c.Speed < 0.25 {
			c.Speed = 0.25
		}
		if c.Speed > 4.0 {
			c.Speed = 4.0
		}
		if c.Volume < 0 {
			c.Volume = 0
		}
		if c.Volume > 200 {
			c.Volume = 200
		}
		totalDur += (c.SrcOut - c.SrcIn) / c.Speed
	}
	if totalDur <= 0.1 || totalDur > MaxTotalDuration+0.01 {
		return 0, fmt.Errorf("%w: total video duration %.2fs out of bounds (0.1–%.0fs)", ErrInvalidSpec, totalDur, MaxTotalDuration)
	}

	for i := range s.AudioClips {
		a := &s.AudioClips[i]
		if strings.TrimSpace(a.SourceURL) == "" && strings.TrimSpace(a.UploadKey) == "" {
			return 0, fmt.Errorf("%w: audioClips[%d] missing sourceUrl/uploadKey", ErrInvalidSpec, i)
		}
		if a.Start < 0 {
			a.Start = 0
		}
		if a.SrcIn < 0 || a.SrcOut <= a.SrcIn {
			return 0, fmt.Errorf("%w: audioClips[%d] invalid trim range", ErrInvalidSpec, i)
		}
		if a.Volume < 0 {
			a.Volume = 0
		}
		if a.Volume > 200 {
			a.Volume = 200
		}
	}
	return totalDur, nil
}

// ValidateRemoteMediaURL enforces HTTPS and blocks loopback, private, and
// link-local targets to prevent SSRF during server-side media fetching.
func ValidateRemoteMediaURL(raw string) error {
	return validateRemoteMediaURLWithLookup(raw, net.LookupIP)
}

func validateRemoteMediaURLWithLookup(raw string, lookup func(string) ([]net.IP, error)) error {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme != "https" || u.Hostname() == "" {
		return fmt.Errorf("%w: URL must be https with a valid host", ErrSSRFBlocked)
	}
	host := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
	if host == "localhost" || strings.HasSuffix(host, ".localhost") || strings.HasSuffix(host, ".local") {
		return fmt.Errorf("%w: local host %q is blocked", ErrSSRFBlocked, host)
	}
	if ip := net.ParseIP(host); ip != nil {
		if isBlockedIP(ip) {
			return fmt.Errorf("%w: IP %s is blocked", ErrSSRFBlocked, ip.String())
		}
		return nil
	}
	if lookup != nil {
		ips, err := lookup(host)
		if err == nil {
			for _, ip := range ips {
				if isBlockedIP(ip) {
					return fmt.Errorf("%w: resolved IP %s for %q is blocked", ErrSSRFBlocked, ip.String(), host)
				}
			}
		}
	}
	return nil
}

func isBlockedIP(ip net.IP) bool {
	return ip.IsLoopback() ||
		ip.IsPrivate() ||
		ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() ||
		ip.IsUnspecified() ||
		ip.IsMulticast()
}

func targetDimensions(resolution string) (int, int) {
	if resolution == "480p" {
		return 480, 854
	}
	return 720, 1280
}

// BuildFFmpegArgs builds a deterministic ffmpeg command line combining video
// clips (scaled/padded to 9:16), optional original audio, and voice/music tracks.
// videoHasAudio matches videoFiles 1:1.
func BuildFFmpegArgs(
	spec ExportSpec,
	videoFiles []string,
	videoHasAudio []bool,
	audioFiles []string,
	totalDur float64,
	outPath string,
) ([]string, error) {
	if len(videoFiles) != len(spec.VideoClips) || len(audioFiles) != len(spec.AudioClips) {
		return nil, fmt.Errorf("%w: resolved file counts do not match spec", ErrInvalidSpec)
	}
	w, h := targetDimensions(spec.Resolution)
	args := []string{"-y", "-hide_banner", "-loglevel", "error"}

	for _, f := range videoFiles {
		args = append(args, "-i", f)
	}
	for _, f := range audioFiles {
		args = append(args, "-i", f)
	}

	var filters []string
	var vConcatInputs strings.Builder
	var aConcatInputs strings.Builder
	mixOrigAudio := spec.OriginalSound

	for i, c := range spec.VideoClips {
		dur := (c.SrcOut - c.SrcIn) / c.Speed
		filters = append(filters, fmt.Sprintf(
			"[%d:v]trim=start=%.3f:end=%.3f,setpts=(PTS-STARTPTS)/%.4f,scale=%d:%d:force_original_aspect_ratio=decrease,pad=%d:%d:(ow-iw)/2:(oh-ih)/2:color=black,fps=30,setsar=1[v%d]",
			i, c.SrcIn, c.SrcOut, c.Speed, w, h, w, h, i,
		))
		vConcatInputs.WriteString(fmt.Sprintf("[v%d]", i))

		if mixOrigAudio {
			hasAud := i < len(videoHasAudio) && videoHasAudio[i]
			if hasAud {
				vol := float64(c.Volume) / 100.0
				atempo := buildAtempoChain(c.Speed)
				filters = append(filters, fmt.Sprintf(
					"[%d:a]atrim=start=%.3f:end=%.3f,asetpts=PTS-STARTPTS,%svolume=%.2f,aformat=sample_rates=44100:channel_layouts=stereo[va%d]",
					i, c.SrcIn, c.SrcOut, atempo, vol, i,
				))
			} else {
				filters = append(filters, fmt.Sprintf(
					"anullsrc=r=44100:cl=stereo:d=%.3f[va%d]",
					dur, i,
				))
			}
			aConcatInputs.WriteString(fmt.Sprintf("[va%d]", i))
		}
	}

	filters = append(filters, fmt.Sprintf("%sconcat=n=%d:v=1:a=0[vbase]", vConcatInputs.String(), len(spec.VideoClips)))
	lastV := "vbase"

	var mixInputs []string
	if mixOrigAudio {
		filters = append(filters, fmt.Sprintf("%sconcat=n=%d:v=0:a=1[aorig]", aConcatInputs.String(), len(spec.VideoClips)))
		mixInputs = append(mixInputs, "[aorig]")
	}
	audioOffset := len(videoFiles)
	for i, a := range spec.AudioClips {
		inIdx := audioOffset + i
		delayMs := int(a.Start * 1000)
		vol := float64(a.Volume) / 100.0
		label := fmt.Sprintf("ax%d", i)
		filters = append(filters, fmt.Sprintf(
			"[%d:a]atrim=start=%.3f:end=%.3f,asetpts=PTS-STARTPTS,volume=%.2f,aformat=sample_rates=44100:channel_layouts=stereo,adelay=%d|%d[%s]",
			inIdx, a.SrcIn, a.SrcOut, vol, delayMs, delayMs, label,
		))
		mixInputs = append(mixInputs, "["+label+"]")
	}

	hasAudioOut := len(mixInputs) > 0
	if len(mixInputs) == 1 {
		filters = append(filters, fmt.Sprintf("%sapad=whole_dur=%.3f,atrim=0:%.3f[aout]", mixInputs[0], totalDur, totalDur))
	} else if len(mixInputs) > 1 {
		filters = append(filters, fmt.Sprintf(
			"%samix=inputs=%d:duration=longest:dropout_transition=0:normalize=0,atrim=0:%.3f[aout]",
			strings.Join(mixInputs, ""), len(mixInputs), totalDur,
		))
	}

	args = append(args, "-filter_complex", strings.Join(filters, ";"))
	args = append(args, "-map", "["+lastV+"]")
	if hasAudioOut {
		args = append(args, "-map", "[aout]", "-c:a", "aac", "-b:a", "128k")
	}
	args = append(args,
		"-c:v", "libx264", "-preset", "veryfast", "-crf", "23", "-pix_fmt", "yuv420p",
		"-t", fmt.Sprintf("%.3f", totalDur),
		"-movflags", "+faststart",
		outPath,
	)
	return args, nil
}

func buildAtempoChain(speed float64) string {
	if speed == 1 || speed <= 0 {
		return ""
	}
	var parts []string
	rem := speed
	for rem > 2.0 {
		parts = append(parts, "atempo=2.0")
		rem /= 2.0
	}
	for rem < 0.5 {
		parts = append(parts, "atempo=0.5")
		rem /= 0.5
	}
	parts = append(parts, fmt.Sprintf("atempo=%.4f", rem))
	return strings.Join(parts, ",") + ","
}

type Exporter struct {
	Client *http.Client
}

func NewExporter() *Exporter {
	return &Exporter{
		Client: &http.Client{Timeout: DownloadTimeout},
	}
}

func (e *Exporter) Render(
	ctx context.Context,
	spec ExportSpec,
	uploadedFiles map[string]string,
) (string, func(), error) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		return "", nil, ErrNoFFmpeg
	}
	totalDur, err := spec.ValidateAndNormalize()
	if err != nil {
		return "", nil, err
	}
	tmpDir, err := os.MkdirTemp("", "affiliatevideo-export-*")
	if err != nil {
		return "", nil, err
	}
	cleanup := func() { _ = os.RemoveAll(tmpDir) }

	resolveFile := func(sourceURL, uploadKey, ext string, idx int, prefix string) (string, error) {
		if k := strings.TrimSpace(uploadKey); k != "" {
			if p, ok := uploadedFiles[k]; ok && p != "" {
				return p, nil
			}
			return "", fmt.Errorf("%w: uploaded file %q not found", ErrInvalidSpec, k)
		}
		if err := ValidateRemoteMediaURL(sourceURL); err != nil {
			return "", err
		}
		dest := filepath.Join(tmpDir, fmt.Sprintf("%s_%d%s", prefix, idx, ext))
		if err := e.download(ctx, sourceURL, dest); err != nil {
			return "", err
		}
		return dest, nil
	}

	videoFiles := make([]string, len(spec.VideoClips))
	videoHasAudio := make([]bool, len(spec.VideoClips))
	for i, c := range spec.VideoClips {
		path, err := resolveFile(c.SourceURL, c.UploadKey, ".mp4", i, "vid")
		if err != nil {
			cleanup()
			return "", nil, err
		}
		videoFiles[i] = path
		if spec.OriginalSound {
			videoHasAudio[i] = probeHasAudio(ctx, path)
		}
	}

	audioFiles := make([]string, len(spec.AudioClips))
	for i, a := range spec.AudioClips {
		path, err := resolveFile(a.SourceURL, a.UploadKey, ".audio", i, "aud")
		if err != nil {
			cleanup()
			return "", nil, err
		}
		audioFiles[i] = path
	}

	outPath := filepath.Join(tmpDir, "export.mp4")
	args, err := BuildFFmpegArgs(spec, videoFiles, videoHasAudio, audioFiles, totalDur, outPath)
	if err != nil {
		cleanup()
		return "", nil, err
	}

	renderCtx, cancel := context.WithTimeout(ctx, FFmpegRenderLimit)
	defer cancel()
	cmd := exec.CommandContext(renderCtx, "ffmpeg", args...)
	if out, err := cmd.CombinedOutput(); err != nil {
		cleanup()
		return "", nil, fmt.Errorf("ffmpeg render failed: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return outPath, cleanup, nil
}

func (e *Exporter) download(ctx context.Context, rawURL, dest string) error {
	dlCtx, cancel := context.WithTimeout(ctx, DownloadTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(dlCtx, http.MethodGet, rawURL, nil)
	if err != nil {
		return err
	}
	client := e.Client
	if client == nil {
		client = &http.Client{Timeout: DownloadTimeout}
	}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("download media: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download media: http %d", resp.StatusCode)
	}
	f, err := os.Create(dest)
	if err != nil {
		return err
	}
	defer f.Close()
	written, err := io.Copy(f, io.LimitReader(resp.Body, MaxDownloadBytes+1))
	if err != nil {
		return err
	}
	if written > MaxDownloadBytes {
		return fmt.Errorf("%w: remote file exceeds %d bytes", ErrInvalidSpec, MaxDownloadBytes)
	}
	return nil
}

func probeHasAudio(ctx context.Context, path string) bool {
	if _, err := exec.LookPath("ffprobe"); err != nil {
		return false
	}
	pCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(
		pCtx,
		"ffprobe",
		"-v", "error",
		"-select_streams", "a:0",
		"-show_entries", "stream=codec_type",
		"-of", "csv=p=0",
		path,
	).Output()
	if err != nil {
		return false
	}
	return strings.Contains(string(out), "audio")
}
