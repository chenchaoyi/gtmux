package insights

import (
	"os"
	"strings"
	"testing"
)

func TestC2GC008InsightsSaveIndexAndReviewPublishAtomically(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	for _, tc := range []struct {
		name string
		dir  string
	}{
		{"managed", Dir()},
		{"unmanaged", t.TempDir()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			idx := Index{
				Version:    indexSchemaVersion,
				LastSyncAt: 1_790_500_200,
				Files:      map[string]fileEntry{},
			}
			if err := saveIndex(tc.dir, idx); err != nil {
				t.Fatalf("saveIndex(%s): %v", tc.name, err)
			}
			gotIdx, _, err := LoadIndex(tc.dir)
			if err != nil || gotIdx.LastSyncAt != 1_790_500_200 {
				t.Fatalf("LoadIndex(%s) = %+v %v", tc.name, gotIdx, err)
			}
			if fi, err := os.Stat(indexPath(tc.dir)); err != nil || fi.Mode().Perm() != 0o600 {
				t.Fatalf("index.json mode err=%v perm=%v", err, fi)
			}

			rev := ReviewReport{
				ID:          "rev-c2gc008",
				GeneratedAt: 1_790_500_201,
				Headline:    "synthetic review",
			}
			if err := SaveReview(tc.dir, rev); err != nil {
				t.Fatalf("SaveReview(%s): %v", tc.name, err)
			}
			gotRev, err := LoadLatestReview(tc.dir)
			if err != nil || gotRev == nil || gotRev.ID != "rev-c2gc008" {
				t.Fatalf("LoadLatestReview(%s) = %+v %v", tc.name, gotRev, err)
			}
			if fi, err := os.Stat(reviewPath(tc.dir)); err != nil || fi.Mode().Perm() != 0o600 {
				t.Fatalf("review.json mode err=%v perm=%v", err, fi)
			}

			entries, err := os.ReadDir(tc.dir)
			if err != nil {
				t.Fatal(err)
			}
			for _, ent := range entries {
				if strings.HasPrefix(ent.Name(), ".insights-tmp-") || strings.HasPrefix(ent.Name(), ".private-") {
					t.Fatalf("stray temp file left behind in %s: %s", tc.dir, ent.Name())
				}
			}
		})
	}
}
