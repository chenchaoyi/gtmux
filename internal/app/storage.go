package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"

	"github.com/chenchaoyi/gtmux/internal/agentprofile"
	"github.com/chenchaoyi/gtmux/internal/coldstore"
	"github.com/chenchaoyi/gtmux/internal/diag"
	"github.com/chenchaoyi/gtmux/internal/hqworkspace"
	"github.com/chenchaoyi/gtmux/internal/i18n"
	"github.com/chenchaoyi/gtmux/internal/relay"
	"github.com/chenchaoyi/gtmux/internal/state"
)

type storageGroup struct {
	Files     int   `json:"files"`
	Bytes     int64 `json:"bytes"`
	Allocated int64 `json:"allocated_bytes"`
	Older     int   `json:"older_than_30_days"`
}
type storageResult struct {
	Schema       int                      `json:"schema"`
	Action       string                   `json:"action"`
	DryRun       bool                     `json:"dry_run"`
	Groups       map[string]*storageGroup `json:"groups,omitempty"`
	Months       map[string]int64         `json:"archive_bytes_by_month,omitempty"`
	Archive      coldstore.Report         `json:"archive"`
	Scratch      int                      `json:"profile_scratch_files"`
	ScratchBytes int64                    `json:"profile_scratch_bytes"`
}

func (r *storageResult) measure(root string, hq bool, now time.Time) error {
	return filepath.WalkDir(root, func(path string, e fs.DirEntry, err error) error {
		if err != nil {
			if path == root && os.IsNotExist(err) {
				return nil
			}
			return err
		}
		if e.Type()&os.ModeSymlink != 0 {
			return nil
		}
		if !e.Type().IsRegular() {
			return nil
		}
		info, err := e.Info()
		if err != nil {
			if os.IsNotExist(err) {
				return nil
			}
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		group := state.StorageStoreName(rel)
		if !state.IsKnownRuntimeStore(group) {
			group = "other"
		}
		if hq {
			group = "other"
			switch {
			case strings.HasPrefix(rel, "workspace/archives/"):
				group = "archives"
			case strings.HasPrefix(rel, "workspace/"):
				group = "workspace"
			case strings.HasPrefix(rel, "notes/"):
				group = "notes"
			case strings.HasPrefix(rel, "knowledge/"):
				group = "knowledge"
			case strings.HasPrefix(rel, "runbooks/"):
				group = "runbooks"
			}
			group = "hq/" + group
		}
		if group == "hq/archives" || group == "relay" && strings.Contains(rel, "/archive/") {
			month := strings.TrimSuffix(strings.TrimSuffix(e.Name(), ".gz"), ".jsonl")
			if _, err := time.Parse("2006-01", month); err == nil {
				r.Months[month] += info.Size()
			}
		}
		g := r.Groups[group]
		if g == nil {
			g = &storageGroup{}
			r.Groups[group] = g
		}
		g.Files++
		g.Bytes += info.Size()
		if st, ok := info.Sys().(*syscall.Stat_t); ok {
			g.Allocated += int64(st.Blocks) * 512
		}
		if now.Sub(info.ModTime()) >= 30*24*time.Hour {
			g.Older++
		}
		return nil
	})
}

func storageAction(mode string, dry, pack bool, now time.Time) (storageResult, error) {
	r := storageResult{Schema: 1, Action: mode, DryRun: dry}
	home := state.HQHome()
	var err error
	if mode == "cleanup" || mode == "status" {
		r.Scratch, r.ScratchBytes, err = agentprofile.ProfileScratch(now, mode == "cleanup" && !dry)
		if err != nil {
			return r, err
		}
	} else {
		if err := state.CheckPrivateDirectory(home); err != nil && !errors.Is(err, os.ErrNotExist) {
			return r, err
		}
		r.Archive, err = hqworkspace.New(home).Maintain(mode, now, pack)
		if err != nil {
			return r, err
		}
		a, e := relay.MaintainArchives(mode, now)
		r.Archive.Add(a)
		return r, e
	}
	if mode == "status" {
		r.Groups = map[string]*storageGroup{}
		r.Months = map[string]int64{}
		if err = r.measure(state.Dir(), false, now); err == nil {
			err = r.measure(home, true, now)
		}
	}
	return r, err
}

func cmdStorage(args []string) int {
	mode := "status"
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		mode, args = args[0], args[1:]
	}
	flags := map[string]bool{}
	for _, a := range args {
		if flags[a] || !(a == "--json" || a == "--dry-run" && mode == "cleanup" || a == "--pack-history" && mode == "compact") {
			return usageStorage()
		}
		flags[a] = true
	}
	switch mode {
	case "status", "verify", "cleanup", "compact", "expand":
	default:
		return usageStorage()
	}
	r, err := storageAction(mode, flags["--dry-run"], flags["--pack-history"], time.Now())
	if !r.DryRun && (mode == "cleanup" || mode == "compact" || mode == "expand") {
		diag.Did("act.cleanup", mode, diag.Outcome(err), "local storage maintenance", "scratch_files", r.Scratch, "months", r.Archive.Changed, "bytes_saved", r.Archive.Saved, "pack_history", flags["--pack-history"])
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "gtmux storage:", err)
		return 1
	}
	if flags["--json"] {
		if json.NewEncoder(os.Stdout).Encode(r) != nil {
			return 1
		}
		return 0
	}
	if mode == "status" {
		var names []string
		for name := range r.Groups {
			names = append(names, name)
		}
		sort.Slice(names, func(i, j int) bool {
			a, b := r.Groups[names[i]], r.Groups[names[j]]
			if a.Allocated == b.Allocated {
				return names[i] < names[j]
			}
			return a.Allocated > b.Allocated
		})
		i18n.Say("Store                      Files   Logical   Allocated   >30d", "存储区                      文件数   内容大小   磁盘占用    超30天")
		for _, name := range names {
			g := r.Groups[name]
			fmt.Printf("%-26s %5d %10s %10s %6d\n", name, g.Files, humanBytes(g.Bytes), humanBytes(g.Allocated), g.Older)
		}
	}
	if mode == "status" || mode == "cleanup" {
		label := i18n.Tr("Eligible scratch files", "可回收临时文件")
		if mode == "cleanup" && !r.DryRun {
			label = i18n.Tr("Removed scratch files", "已清理临时文件")
		}
		fmt.Printf("%s  %d · %s\n", label, r.Scratch, humanBytes(r.ScratchBytes))
	} else {
		a := r.Archive
		fmt.Printf(i18n.Tr("%d shards · %d rows · %d repeated · %d converted · bytes saved %d\n", "%d 个分片 · %d 行 · 重复 %d 行 · 转换 %d 个分片 · 节省 %d 字节\n"), a.Months, a.Rows, a.Duplicates, a.Changed, a.Saved)
	}
	return 0
}

func usageStorage() int {
	fmt.Fprintln(os.Stderr, "gtmux storage [status | verify | cleanup [--dry-run] | compact [--pack-history] | expand] [--json]")
	return 2
}
