package screenshot

import (
	"strings"
	"testing"
)

func TestSMU004_ExtendedAnnotateProtocolHighlightCounterCropAndColors(t *testing.T) {
	doc := Document{
		Version:       Version,
		CaptureID:     "cap-001",
		Kind:          "window",
		ImageSHA:      strings.Repeat("a", 64),
		PixelWidth:    800,
		PixelHeight:   600,
		PointWidth:    400,
		PointHeight:   300,
		PreviewID:     "prev-001",
		PreviewSHA:    strings.Repeat("b", 64),
		PreviewWidth:  800,
		PreviewHeight: 600,
		CapturedAt:    "2026-12-10T00:00:00Z",
	}

	validSpec := Spec{
		Version:   Version,
		CaptureID: doc.CaptureID,
		ImageSHA:  doc.ImageSHA,
		Space:     "image_px",
		Marks: []Mark{
			{Type: "highlight", X: 20, Y: 30, Width: 200, Height: 40, Color: "orange"},
			{Type: "counter", X: 100, Y: 100, Number: 1, Color: "green", WidthStyle: "medium"},
			{Type: "counter", X: 200, Y: 150, Number: 12, Color: "ink", WidthStyle: "thick"},
			{Type: "redact", X: 50, Y: 200, Width: 120, Height: 30},
			{Type: "crop", X: 10, Y: 10, Width: 400, Height: 300},
		},
	}
	if err := validSpec.Validate(doc); err != nil {
		t.Fatalf("expected valid extended spec, got: %v", err)
	}

	// Duplicate crop must be rejected.
	dupCrop := validSpec
	dupCrop.Marks = append(append([]Mark{}, validSpec.Marks...), Mark{Type: "crop", X: 20, Y: 20, Width: 200, Height: 200})
	if err := dupCrop.Validate(doc); err == nil {
		t.Fatalf("expected duplicate crop to fail validation")
	}

	// Counter out of range (>99) must be rejected.
	badCounter := validSpec
	badCounter.Marks = []Mark{{Type: "counter", X: 100, Y: 100, Number: 100, Color: "red"}}
	if err := badCounter.Validate(doc); err == nil {
		t.Fatalf("expected counter=100 to fail validation")
	}

	// Unsupported color must be rejected.
	badColor := validSpec
	badColor.Marks = []Mark{{Type: "highlight", X: 20, Y: 20, Width: 60, Height: 20, Color: "magenta"}}
	if err := badColor.Validate(doc); err == nil {
		t.Fatalf("expected unsupported color to fail validation")
	}
}
