package app

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"syscall"

	"github.com/chenchaoyi/gtmux/internal/diag"
	"github.com/chenchaoyi/gtmux/internal/i18n"
	"github.com/chenchaoyi/gtmux/internal/state"
)

//go:embed skills/gtmux/SKILL.md
var skillBody []byte

const skillFile = "SKILL.md"
const skillReceipt = ".gtmux-skill-v1"

type skillResult struct {
	State   string `json:"state"`
	Action  string `json:"action"`
	Path    string `json:"path"`
	Preview bool   `json:"preview"`
}

func skillDigest(data []byte) []byte {
	return fmt.Appendf(nil, "gtmux/skill/v1 %x\n", sha256.Sum256(data))
}

func skillRead(root *os.Root, name string) ([]byte, error) {
	info, err := root.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > 1<<20 {
		return nil, os.ErrInvalid
	}
	f, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	actual, err := f.Stat()
	if err != nil || !os.SameFile(info, actual) {
		return nil, os.ErrInvalid
	}
	return io.ReadAll(io.LimitReader(f, 1<<20))
}

func skillWrite(root *os.Root, name string, data []byte) error {
	f, err := root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	return errors.Join(err, f.Close())
}

// Only walk real directories. A shared skills folder may contain user-owned
// material, including a completely unrelated skill with the same name.
func manageSkill(home, op string, preview bool) (skillResult, error) {
	r := skillResult{Path: "~/.agents/skills/gtmux", State: "absent", Action: "none", Preview: preview}
	dir, err := os.OpenRoot(home)
	if err != nil {
		return r, err
	}
	defer func() { dir.Close() }()
	conflict := func() (skillResult, error) { r.State = "conflict"; r.Action = "keep"; return r, os.ErrExist }
	for _, component := range strings.Split(strings.TrimPrefix(r.Path, "~/"), "/") {
		created := false
		info, e := dir.Lstat(component)
		if errors.Is(e, os.ErrNotExist) {
			if op != "install" {
				return r, nil
			}
			r.Action = "install"
			if preview {
				return r, nil
			}
			if e = dir.Mkdir(component, 0700); e != nil {
				return r, e
			}
			created = true
			info, e = dir.Lstat(component)
		}
		if e != nil {
			return r, e
		}
		if !info.IsDir() {
			return conflict()
		}
		next, e := dir.OpenRoot(component)
		if e != nil {
			return r, e
		}
		actual, e := next.Stat(".")
		if e != nil || !os.SameFile(info, actual) {
			next.Close()
			return conflict()
		}
		if component == "gtmux" {
			defer next.Close()
			if created {
				if e = skillWrite(next, skillFile, skillBody); e != nil {
					return r, e
				}
				if e = skillWrite(next, skillReceipt, skillDigest(skillBody)); e != nil {
					return r, e
				}
				r.State = "installed"
				return r, nil
			}
			body, e := skillRead(next, skillFile)
			receipt, err := skillRead(next, skillReceipt)
			// An unrelated file can keep the directory alive after removal.
			// Do not claim that directory on a later install.
			if op != "install" && errors.Is(e, os.ErrNotExist) && errors.Is(err, os.ErrNotExist) {
				r.State, r.Action = "unmanaged", "keep"
				return r, nil
			}
			if e != nil || err != nil || !bytes.Equal(receipt, skillDigest(body)) {
				return conflict()
			}
			r.State = "installed"
			if !bytes.Equal(body, skillBody) {
				r.State = "outdated"
			}
			if op != "uninstall" {
				return r, nil
			}
			r.Action = "remove"
			if preview {
				return r, nil
			}
			if e = next.Remove(skillFile); e != nil {
				return r, e
			}
			if e = next.Remove(skillReceipt); e != nil {
				return r, e
			}
			// A non-empty directory belongs to the user.
			if e = dir.Remove(component); e != nil && !errors.Is(e, syscall.ENOTEMPTY) {
				return r, e
			}
			r.State = "absent"
			return r, nil
		}
		dir.Close()
		dir = next
	}
	return r, os.ErrInvalid
}

func cmdSkill(op string, args []string) int {
	preview, jsonOut := false, false
	for _, a := range args {
		switch a {
		case "--dry-run":
			preview = true
		case "--json":
			jsonOut = true
		default:
			i18n.Sae("Use --dry-run or --json.", "请使用 --dry-run 或 --json。")
			return 2
		}
	}
	r, err := manageSkill(state.Home(), op, preview)
	if !preview && r.Action != "none" && r.Action != "keep" {
		outcome := diag.OK
		if err != nil {
			outcome = diag.Failed
		}
		diag.Did("act.skill", op, outcome, "manage agent skill")
	}
	if jsonOut {
		_ = json.NewEncoder(os.Stdout).Encode(r)
	} else {
		en := map[string]string{"installed": "Installed", "outdated": "Older version. Remove and reinstall to update.", "absent": "Not installed", "unmanaged": "No skill installed. Existing folder kept.", "conflict": "Unmanaged or edited. Kept."}[r.State]
		zh := map[string]string{"installed": "已安装", "outdated": "旧版本，请卸载后重新安装", "absent": "未安装", "unmanaged": "未安装，已保留现有目录", "conflict": "文件已有改动或不归 gtmux 管理，已保留"}[r.State]
		if preview && r.Action == "install" {
			en, zh = "Would install", "将安装"
		}
		if preview && r.Action == "remove" {
			en, zh = "Would remove", "将卸载"
		}
		i18n.Say(r.Path+"  "+en, r.Path+"  "+zh)
	}
	if err != nil {
		if r.State != "conflict" {
			i18n.Sae("Could not manage the skill. Check file permissions.", "操作失败，请检查文件权限。")
		}
		return 1
	}
	return 0
}
