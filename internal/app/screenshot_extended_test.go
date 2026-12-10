package app

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/chenchaoyi/gtmux/internal/screenshot"
)

func makeTestPNGBytes(t *testing.T, w, h int) ([]byte, string) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{R: 220, G: 220, B: 230, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("png encode: %v", err)
	}
	sum := sha256.Sum256(buf.Bytes())
	return buf.Bytes(), hex.EncodeToString(sum[:])
}

func captureScreenshotStdout(t *testing.T, fn func() int) (int, string) {
	t.Helper()
	old := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("pipe: %v", err)
	}
	os.Stdout = w
	code := fn()
	_ = w.Close()
	os.Stdout = old
	var out bytes.Buffer
	_, _ = out.ReadFrom(r)
	_ = r.Close()
	return code, out.String()
}

func TestSMU004_CLIScrollAndRedactScanOperations(t *testing.T) {
	dir := t.TempDir()
	pngBytes, pngHash := makeTestPNGBytes(t, 200, 160)
	basePNG := filepath.Join(dir, "base.png")
	previewPNG := filepath.Join(dir, "base.preview.png")
	if err := os.WriteFile(basePNG, pngBytes, 0o600); err != nil {
		t.Fatalf("write base png: %v", err)
	}
	if err := os.WriteFile(previewPNG, pngBytes, 0o600); err != nil {
		t.Fatalf("write preview png: %v", err)
	}
	docPath := filepath.Join(dir, "base.capture.json")
	doc := screenshot.Document{
		Version:       screenshot.Version,
		CaptureID:     "cap-scan-1",
		Kind:          "window",
		ImagePath:     basePNG,
		ImageSHA:      pngHash,
		PixelWidth:    200,
		PixelHeight:   160,
		PointWidth:    200,
		PointHeight:   160,
		PreviewID:     "prev-scan-1",
		PreviewPath:   previewPNG,
		PreviewSHA:    pngHash,
		PreviewWidth:  200,
		PreviewHeight: 160,
		CapturedAt:    "2026-12-10T00:00:00Z",
	}
	docBytes, _ := json.Marshal(doc)
	if err := os.WriteFile(docPath, docBytes, 0o600); err != nil {
		t.Fatalf("write doc: %v", err)
	}

	origNative := screenshotNative
	defer func() { screenshotNative = origNative }()

	var seenOps []string
	var seenMaxHeight int
	screenshotNative = func(ctx context.Context, req screenshot.Request, files []*os.File) (screenshot.Reply, error) {
		seenOps = append(seenOps, req.Operation)
		switch req.Operation {
		case "redact-scan":
			if len(files) != 1 {
				t.Fatalf("expected 1 input fd for redact-scan, got %d", len(files))
			}
			payload, _ := json.Marshal(screenshot.RedactScanResult{
				CaptureID: doc.CaptureID,
				ImageSHA:  doc.ImageSHA,
				Suggestions: []screenshot.RedactSuggestion{{
					Kind:          "secret",
					Label:         "Secret / Token",
					RectImagePx:   []float64{10, 20, 120, 24},
					RectPreviewPx: []float64{10, 20, 120, 24},
				}},
			})
			return screenshot.Reply{Version: screenshot.Version, OK: true, Result: payload}, nil
		case "scroll":
			seenMaxHeight = req.MaxHeight
			if len(files) != 2 {
				t.Fatalf("expected 2 output fds for scroll, got %d", len(files))
			}
			_, _ = files[0].Write(pngBytes)
			_, _ = files[1].Write(pngBytes)
			resDoc := doc
			resDoc.Kind = "scroll"
			resDoc.ImagePath = ""
			resDoc.PreviewPath = ""
			payload, _ := json.Marshal(resDoc)
			return screenshot.Reply{Version: screenshot.Version, OK: true, Result: payload}, nil
		default:
			return screenshot.Reply{}, screenshot.Fail("unexpected-op", req.Operation)
		}
	}

	// 1. redact-scan returns structured suggestions without raw secret text.
	code, out := captureScreenshotStdout(t, func() int {
		return cmdScreenshot([]string{"redact-scan", "--capture", docPath})
	})
	if code != 0 {
		t.Fatalf("redact-scan exited %d: %s", code, out)
	}
	var scanEnv struct {
		OK     bool                        `json:"ok"`
		Result screenshot.RedactScanResult `json:"result"`
	}
	if err := json.Unmarshal([]byte(out), &scanEnv); err != nil || !scanEnv.OK || len(scanEnv.Result.Suggestions) != 1 {
		t.Fatalf("unexpected redact-scan output: %s", out)
	}
	if scanEnv.Result.Suggestions[0].Kind != "secret" {
		t.Fatalf("unexpected kind: %+v", scanEnv.Result.Suggestions[0])
	}

	// 2. scroll validates --max-height and --timeout bounds and publishes artifact.
	scrollOut := filepath.Join(dir, "scrolled.png")
	code, out = captureScreenshotStdout(t, func() int {
		return cmdScreenshot([]string{"scroll", "--source-ref", "ref-123", "--max-height", "12000", "--timeout", "25s", "--output", scrollOut})
	})
	if code != 0 {
		t.Fatalf("scroll exited %d: %s", code, out)
	}
	if seenMaxHeight != 12000 {
		t.Fatalf("expected max_height=12000, got %d", seenMaxHeight)
	}
	if _, err := os.Stat(scrollOut); err != nil {
		t.Fatalf("expected scrolled PNG on disk: %v", err)
	}

	// 3. scroll refuses invalid max-height (>24000) and timeout (>30s).
	code, _ = captureScreenshotStdout(t, func() int {
		return cmdScreenshot([]string{"scroll", "--source-ref", "ref-123", "--max-height", "99999", "--output", filepath.Join(dir, "bad.png")})
	})
	if code == 0 {
		t.Fatalf("expected invalid max-height to fail")
	}
	code, _ = captureScreenshotStdout(t, func() int {
		return cmdScreenshot([]string{"scroll", "--source-ref", "ref-123", "--timeout", "45s", "--output", filepath.Join(dir, "bad2.png")})
	})
	if code == 0 {
		t.Fatalf("expected timeout > 30s to fail")
	}
}
