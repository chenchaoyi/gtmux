package relay

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestStorageRelay(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	if err := os.MkdirAll(archiveDir(), 0700); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(archiveDir(), "2020-01.jsonl")
	if err := os.WriteFile(p, []byte("{\"id\":\"base\",\"body\":\"before\"}\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := MaintainArchives("compact", time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("{\"id\":\"late\"}\n"), 0600); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(dir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if r, e := readArchived("base"); e != nil || r.Body != "before" {
		t.Fatal(r, e)
	}
	if r, e := readArchivedFromRoot(root, "base"); e != nil || r.Body != "before" {
		t.Fatal(r, e)
	}
	if all := ListArchived(); len(all) != 2 {
		t.Fatal(all)
	}
	if ids, e := existingArchiveIDs(p); e != nil || !ids["base"] || !ids["late"] {
		t.Fatal(ids, e)
	}
}
