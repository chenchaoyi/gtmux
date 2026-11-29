package app

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/chenchaoyi/gtmux/internal/i18n"
)

// What changed, in the user's terms (update-changelog).
//
// `gtmux update` used to end at "Installed. gtmux v0.39.0" — the one thing it never said
// was what you got. The generated commit list isn't an answer: it is addressed to whoever
// reads the diff, and a sha plus a PR number plus an author is noise to someone who only
// wants to know whether something they rely on moved.
//
// So a release carries a SECOND section, written for the user, in the TAG MESSAGE:
//
//	user:
//	- spawn --title now names the session
//	- restore returns you to the window you were on
//
//	user-zh:
//	- spawn --title 现在会命名会话
//	- restore 会把你带回原来的窗口
//
// goreleaser copies the tag body into the release, and this file reads it back. Two rules
// make it trustworthy:
//
//   - It AGGREGATES ACROSS VERSIONS. Someone five releases behind is told about all five;
//     describing only the newest would be a lie of omission for exactly the user who most
//     needs the summary.
//   - It is SILENT when it has nothing. No release notes, no network — print nothing.
//     A "couldn't fetch the changelog" error after a successful install is noise about a
//     cosmetic step, and reads as though the update itself went wrong.
//
// The `user-zh:` block is OPTIONAL. Tags were authored sometimes in English, sometimes in
// Chinese, so the changelog language flipped between releases; two named blocks let the
// reader's language (the same resolution every other gtmux string uses) pick the right
// one, and either block stands in for a missing other — an old single-block tag keeps
// working unchanged.

// userLinePrefix marks the section of a tag message written for users (English).
const userLinePrefix = "user:"

// userZhLinePrefix marks the optional Chinese twin of the `user:` block.
const userZhLinePrefix = "user-zh:"

// changelogMax is how many lines `gtmux update` prints. The reader just ran an update and
// is on their way somewhere else; past a handful this stops being a summary. The rest is
// what `gtmux whatsnew` is for.
const changelogMax = 5

// release is the slice of the GitHub releases API we read.
type release struct {
	TagName    string `json:"tag_name"`
	Body       string `json:"body"`
	Draft      bool   `json:"draft"`
	Prerelease bool   `json:"prerelease"`
}

// The desktop reads the same authored blocks as the CLI, never commit subjects.
type releaseNoteJSON struct {
	Version string   `json:"version"`
	EN      []string `json:"en"`
	ZH      []string `json:"zh"`
}
type releaseNotesJSON struct {
	Schema           int               `json:"schema"`
	Since            string            `json:"since"`
	Until            string            `json:"until"`
	Limit            int               `json:"limit"`
	PublishedThrough string            `json:"published_through"`
	OldestAvailable  string            `json:"oldest_available"`
	Entries          []releaseNoteJSON `json:"entries"`
}

func releaseNotesReport(rels []release, since, until string) releaseNotesJSON {
	r := releaseNotesJSON{Schema: 1, Since: since, Until: until, Limit: 30, Entries: []releaseNoteJSON{}}
	seen := map[string]bool{}
	for _, rel := range rels {
		v, ok := parseSemver(rel.TagName)
		if !ok || rel.Draft || rel.Prerelease || strings.ContainsAny(rel.TagName, "-+") {
			continue
		}
		version := fmt.Sprintf("%d.%d.%d", v[0], v[1], v[2])
		if seen[version] {
			continue
		}
		seen[version] = true
		if hi, ok := parseSemver(r.PublishedThrough); !ok || compareSemver(v, hi) > 0 {
			r.PublishedThrough = version
		}
		if lo, ok := parseSemver(r.OldestAvailable); !ok || compareSemver(v, lo) < 0 {
			r.OldestAvailable = version
		}
		if !inVersionRange(version, since, until) {
			continue
		}
		en, zh := markerLines(rel.Body, userLinePrefix), markerLines(rel.Body, userZhLinePrefix)
		if len(en) == 0 && len(zh) == 0 {
			continue
		}
		if en == nil {
			en = []string{}
		}
		if zh == nil {
			zh = []string{}
		}
		r.Entries = append(r.Entries, releaseNoteJSON{Version: version, EN: en, ZH: zh})
	}
	sort.Slice(r.Entries, func(i, j int) bool {
		a, _ := parseSemver(r.Entries[i].Version)
		b, _ := parseSemver(r.Entries[j].Version)
		return compareSemver(a, b) > 0
	})
	return r
}

// VersionEntry is one version's user-facing notes.
type VersionEntry struct {
	Tag   string
	Lines []string
}

// fetchReleases returns recent releases, newest first ("" tags dropped).
func fetchReleases() []release {
	b := httpGetBytes("https://api.github.com/repos/chenchaoyi/gtmux/releases?per_page=30", 10*time.Second)
	if b == nil {
		return nil
	}
	var out []release
	if json.Unmarshal(b, &out) != nil {
		return nil
	}
	return out
}

// userLines extracts the user-facing notes from a release body in the reader's language
// (the same resolution every other gtmux string uses): zh prefers the `user-zh:` block,
// en prefers `user:`, and each falls back to the other when its own is absent — so an
// old single-block tag keeps working unchanged, whichever language it was written in.
func userLines(body string) []string { return userLinesFor(body, i18n.Lang()) }

// userLinesFor is userLines with the language explicit (tests exercise both without
// touching the process-global language).
func userLinesFor(body, lang string) []string {
	primary, fallback := userLinePrefix, userZhLinePrefix
	if lang == "zh" {
		primary, fallback = userZhLinePrefix, userLinePrefix
	}
	if l := markerLines(body, primary); len(l) > 0 {
		return l
	}
	return markerLines(body, fallback)
}

// matchedMarker reports which user marker (if any) the trimmed line t opens, plus any
// inline content on the marker line itself. `user-zh:` is checked first only for
// tidiness — the two markers are not prefixes of each other.
func matchedMarker(t string) (marker, rest string, ok bool) {
	lt := strings.ToLower(t)
	for _, m := range []string{userZhLinePrefix, userLinePrefix} {
		if lt == m || strings.HasPrefix(lt, m+" ") {
			return m, strings.TrimSpace(t[len(m):]), true
		}
	}
	return "", "", false
}

// markerLines extracts one named block from a release body: the lines after its marker,
// up to the first blank line, the generated changelog heading, or the OTHER language's
// marker (the two blocks may sit back to back in either order). Bullet markers are
// stripped so the caller controls presentation.
func markerLines(body, marker string) []string {
	lines := strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n")
	var out []string
	in, fenced := false, false
	for _, l := range lines {
		t := strings.TrimSpace(l)
		// A release body routinely QUOTES the convention it documents. Without fence
		// tracking the parser found the example inside a code block and reported the
		// fence and a stray quote character as changes — nonsense presented to the user
		// as "what changed". A marker only counts outside a fence, and a fence ends a
		// block that was already open.
		if strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~") {
			fenced = !fenced
			if in {
				break
			}
			continue
		}
		if fenced {
			continue
		}
		if !in {
			if m, rest, ok := matchedMarker(t); ok && m == marker {
				in = true
				// `user: one thing` on the marker line itself is that one thing.
				if rest != "" {
					out = append(out, rest)
				}
			}
			continue
		}
		// The block ends at a blank line, the generated section below it, or the other
		// block's marker.
		if t == "" || strings.HasPrefix(t, "#") {
			break
		}
		if _, _, ok := matchedMarker(t); ok {
			break
		}
		out = append(out, strings.TrimSpace(strings.TrimLeft(t, "-*• \t")))
	}
	return out
}

// changesBetween returns the user-facing notes for every version in (from, to], newest
// first. `from` and `to` may carry a leading "v".
//
// A version with neither user-note block contributes nothing rather than falling back to commit
// subjects: a release whose author wrote no user-facing note is one where there was
// nothing for a user to know, and inventing a line from a commit subject would put
// developer vocabulary in front of them.
func changesBetween(rels []release, from, to string) []VersionEntry {
	var out []VersionEntry
	for _, r := range rels {
		if !inVersionRange(r.TagName, from, to) {
			continue
		}
		if lines := userLines(r.Body); len(lines) > 0 {
			out = append(out, VersionEntry{Tag: strings.TrimPrefix(r.TagName, "v"), Lines: lines})
		}
	}
	return out
}

// inVersionRange reports whether tag is in (from, to]. An unparseable bound admits
// everything up to `to`, so a missing "previous version" still yields the newest notes
// rather than nothing.
func inVersionRange(tag, from, to string) bool {
	t, ok := parseSemver(tag)
	if !ok {
		return false
	}
	if hi, ok := parseSemver(to); ok && compareSemver(t, hi) > 0 {
		return false
	}
	if lo, ok := parseSemver(from); ok && compareSemver(t, lo) <= 0 {
		return false
	}
	return true
}

// parseSemver reads "vX.Y.Z" / "X.Y.Z" into comparable parts. Trailing pre-release text
// is ignored for ordering — releases here are plain triples.
func parseSemver(s string) ([3]int, bool) {
	var v [3]int
	s = strings.TrimPrefix(strings.TrimSpace(s), "v")
	if s == "" {
		return v, false
	}
	if i := strings.IndexAny(s, "-+"); i >= 0 {
		s = s[:i]
	}
	parts := strings.Split(s, ".")
	if len(parts) != 3 {
		return v, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil {
			return v, false
		}
		v[i] = n
	}
	return v, true
}

func compareSemver(a, b [3]int) int {
	for i := 0; i < 3; i++ {
		if a[i] != b[i] {
			if a[i] < b[i] {
				return -1
			}
			return 1
		}
	}
	return 0
}

// flatten turns per-version entries into at most `max` lines, plus how many were left
// out. Newest first, so a truncated list keeps what changed most recently.
func flatten(entries []VersionEntry, max int) (lines []string, omitted int) {
	for _, e := range entries {
		for _, l := range e.Lines {
			if len(lines) < max {
				lines = append(lines, l)
			} else {
				omitted++
			}
		}
	}
	return lines, omitted
}

// cmdWhatsnew implements `gtmux whatsnew` — the full list layer 1 summarises.
//
// It defaults to "since the version you are running", which is the question someone
// actually has after an update told them there was more. `--since` widens it.
func cmdWhatsnew(args []string) int {
	return runWhatsnew(args, fetchReleases)
}

func runWhatsnew(args []string, fetch func() []release) int {
	since := strings.TrimPrefix(Version, "v")
	sinceSet := false
	until := ""
	untilSet := false
	jsonOutput := false
	for i := 0; i < len(args); i++ {
		switch a := args[i]; {
		case a == "-h" || a == "--help":
			i18n.Say("usage: gtmux whatsnew [--since vX.Y.Z] [--all] [--until vX.Y.Z] [--json]",
				"用法：gtmux whatsnew [--since vX.Y.Z] [--all] [--until vX.Y.Z] [--json]")
			i18n.Say("  Full user notes within the latest 30 releases; `gtmux update` prints a summary.",
				"  最近 30 个发布中的完整用户说明；`gtmux update` 只印摘要。")
			i18n.Say("  Defaults to everything newer than the version you're running.",
				"  默认显示比你当前版本更新的所有条目。")
			return 0
		case a == "--all":
			since = "0.0.0"
			sinceSet = false
		case a == "--json":
			jsonOutput = true
		case a == "--until":
			untilSet = true
			if i+1 >= len(args) {
				i18n.Sae("gtmux whatsnew: --until needs a version", "gtmux whatsnew: --until 需要一个版本号")
				return 2
			}
			i++
			until = strings.TrimPrefix(args[i], "v")
		case strings.HasPrefix(a, "--until="):
			untilSet = true
			until = strings.TrimPrefix(strings.TrimPrefix(a, "--until="), "v")
		case a == "--since":
			sinceSet = true
			if i+1 >= len(args) {
				i18n.Sae("gtmux whatsnew: --since needs a version", "gtmux whatsnew: --since 需要一个版本号")
				return 2
			}
			i++
			since = strings.TrimPrefix(args[i], "v")
		case strings.HasPrefix(a, "--since="):
			sinceSet = true
			since = strings.TrimPrefix(strings.TrimPrefix(a, "--since="), "v")
		default:
			i18n.Sae("gtmux whatsnew: unknown option '"+a+"'", "gtmux whatsnew: 未知选项 '"+a+"'")
			return 2
		}
	}
	if sinceSet && since != "0.0.0" {
		if _, ok := parseSemver(since); !ok {
			i18n.Sae("gtmux whatsnew: invalid --since version", "gtmux whatsnew: --since 版本号无效")
			return 2
		}
	}
	if untilSet {
		if _, ok := parseSemver(until); !ok {
			i18n.Sae("gtmux whatsnew: invalid --until version", "gtmux whatsnew: --until 版本号无效")
			return 2
		}
	}

	rels := fetch()
	if rels == nil {
		i18n.Sae("gtmux whatsnew: couldn't reach the release API (network?).",
			"gtmux whatsnew: 连不上发布接口（网络问题？）。")
		return 1
	}
	if jsonOutput {
		if err := json.NewEncoder(os.Stdout).Encode(releaseNotesReport(rels, since, until)); err != nil {
			return 1
		}
		return 0
	}
	// An open upper bound: everything published, not just up to what's installed — the
	// point of asking is often to see whether it's worth updating.
	entries := changesBetween(rels, since, until)
	if len(entries) == 0 {
		if untilSet {
			i18n.Say("No release notes in this range.", "此版本范围内没有更新说明。")
		} else {
			i18n.Say("Nothing newer than "+since+".", "没有比 "+since+" 更新的内容。")
		}
		return 0
	}
	for _, e := range entries {
		fmt.Println()
		i18n.Say(i18n.Bold+"  v"+e.Tag+i18n.Reset, i18n.Bold+"  v"+e.Tag+i18n.Reset)
		for _, l := range e.Lines {
			fmt.Println("    · " + l)
		}
	}
	fmt.Println()
	return 0
}
