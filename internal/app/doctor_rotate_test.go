package app

import (
	"strings"
	"testing"

	"github.com/chenchaoyi/gtmux/internal/hq"
)

func TestHQAD002DoctorSessionHealthReflectsCanRotate(t *testing.T) {
	t.Setenv("GTMUX_LANG", "en")

	rotatable := hqSessionHealthCheckFor(hq.SessionHealthRow{
		AgeSec: 20 * 3600, Turns: 400, Over: "age 20h ≥ 12h",
		State: hq.MaintenanceSlipped, CanRotate: true,
	})
	if !strings.Contains(rotatable.note, "gtmux hq --rotate") {
		t.Fatalf("rotatable doctor note = %q, want gtmux hq --rotate advice", rotatable.note)
	}

	nonRotatable := hqSessionHealthCheckFor(hq.SessionHealthRow{
		AgeSec: 20 * 3600, Turns: 400, Over: "age 20h ≥ 12h",
		State: hq.MaintenanceSlipped, CanRotate: false,
	})
	if strings.Contains(nonRotatable.note, "gtmux hq --rotate") {
		t.Fatalf("non-rotatable doctor note must not advise gtmux hq --rotate: %q", nonRotatable.note)
	}
	if !strings.Contains(nonRotatable.note, "manually") {
		t.Fatalf("non-rotatable doctor note = %q, want manual rotation guidance", nonRotatable.note)
	}
}
