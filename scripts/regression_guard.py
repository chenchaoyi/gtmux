"""Check changed files against earlier fixes without executing repository history."""

import argparse
import csv
from collections import defaultdict, deque
from contextlib import contextmanager
from dataclasses import dataclass
from difflib import SequenceMatcher
from functools import lru_cache
import re
import subprocess


# A review queue, not a claim that every commit here corresponds to one bug.
REPAIR = re.compile(
    r"(?i)\b(?:fix(?:es|ed)?|bug(?:fix)?s?|regressions?|reverts?|prevent|avoid|"
    r"broken|repair|restore|stale|incorrect|crash(?:es)?|race|deadlock|leak|"
    r"resolve|recover|harden|misclassif\w*|workaround)\b|修复|修正|回归"
)
SOURCE = re.compile(
    r"\.(?:go|swift|[cm]?[jt]sx?|py|rb|sh|html|css|ya?ml|plist|kt|java|m|mm|h|"
    r"entitlements|toml|xml|gradle(?:\.kts)?|pbxproj|sql|rs|mod|sum)$|(?:^|/)(?:Makefile|(?:package|tsconfig|app)\.json)$"
)
FIXTURE = re.compile(
    r"(?i)^(?:mobileapp/src/(?:version|releaseNotes)\.ts)$|(?:^|/)(?:docs|openspec|vendor|third_party|testdata|fixtures?|__tests__|"
    r"tests?|__snapshots__|Pods|node_modules)(?:/|$)|(?:_test|\.test|\.spec|Tests?)\."
)
# Keep string literals and identifier boundaries. Ignore indentation and full-line comments.
TOKEN = re.compile(r'''(?:"(?:\\.|[^"\\])*"|'(?:\\.|[^'\\])*'|\w+|[^\s])''')


def git(*args):
    return subprocess.check_output(["git", "--no-replace-objects", *args])


def revision(ref):
    return git("rev-parse", "--verify", "--end-of-options", ref + "^{commit}").decode().strip()


@dataclass(frozen=True)
class Edit:
    path: str
    before: str
    after: str


def changes(base, head=None):
    common = ["--raw", "--no-abbrev", "--no-renames", "--no-ext-diff", "-z"]
    if head:
        raw = git("diff", *common, base, head, "--")
    else:
        raw = git("log", *common, "--first-parent", "--diff-merges=first-parent",
                  "--format=%H%x09%s%x09%b", "--reverse", base, "--")
    sha, title, edits, kind = head, "", [], ""
    entries = iter(raw.split(b"\0"))
    for item in entries:
        item = item.lstrip(b"\n")
        if not item:
            continue
        if item.startswith(b":"):
            oldmode, mode, old, new, _ = item.decode().split()
            path = next(entries).decode("utf-8", "replace")
            if (SOURCE.search(path) and not FIXTURE.search(path)
                    and mode in ("100644", "100755", "000000")
                    and oldmode in (":100644", ":100755", ":000000")):
                edits.append(Edit(path, old, new))
        else:
            if sha:
                yield sha, title, edits, kind
            sha, title, body = item.decode("utf-8", "replace").split("\t", 2)
            kind = "subject" if REPAIR.search(title) else ""
            if not kind and re.search(r"(?i)\b(?:fix(?:es|ed)?|bugs?|regressions?|revert(?:ed)?)\b|修复|修正|回归", body):
                kind = "body"
            edits = []
    if sha:
        yield sha, title, edits, kind


@contextmanager
def blobs():
    with subprocess.Popen(["git", "--no-replace-objects", "cat-file", "--batch"],
                          stdin=subprocess.PIPE, stdout=subprocess.PIPE) as proc:
        def read(oid):
            if not oid.strip("0"):
                return ""
            proc.stdin.write(oid.encode() + b"\n")
            proc.stdin.flush()
            actual, kind, size = proc.stdout.readline().split()
            if actual.decode() != oid or kind != b"blob":
                raise ValueError("missing historical source blob")
            data = proc.stdout.read(int(size))
            if len(data) != int(size) or proc.stdout.read(1) != b"\n":
                raise ValueError("incomplete historical source blob")
            return data.decode("utf-8", "replace")
        try:
            yield read
        finally:
            proc.stdin.close()
    if proc.returncode:
        raise RuntimeError("git cat-file failed")


@lru_cache(maxsize=32768)
def tokenize(raw):
    return tuple(TOKEN.findall(raw))


def windows(text):
    """Index small, distinctive neighborhoods. Exclude ambiguous repeated fragments."""
    found = {}
    lines = deque(maxlen=3)
    for number, raw in enumerate(text.splitlines(), 1):
        if len(raw) > 2048:
            lines.clear()
            continue
        if not raw.strip() or raw.lstrip().startswith(("//", "#", "/*", "<!--")):
            continue
        tokens = tokenize(raw)
        lines.append((tokens, number))
        if len(lines) < 3:
            continue
        key = tuple(tokens for tokens, _ in lines)
        if sum(map(len, key)) >= 6:
            found[key] = lines[-2][1] if key not in found else None
    return found


def delta(before, after):
    return {key: number for key, number in before.items() if number and key not in after}


@dataclass
class Repair:
    original: frozenset
    fixed: frozenset

    def reversal(self, removed, added):
        # Require both directions. For a partial reversal, one side must match
        # completely and at least half of the other must also be restored.
        if not added or not removed:
            return None
        if self.original <= added.keys() and self.fixed <= removed.keys():
            return min(added[key] for key in self.original)
        restored = added.keys() & self.original
        lost = removed.keys() & self.fixed
        if ((len(restored) == len(added) and len(lost) * 2 >= len(removed))
                or (len(lost) == len(removed) and len(restored) * 2 >= len(added))):
            return min(added[key] for key in restored)
        return None


def learn(old, new):
    if old and new:
        return Repair(frozenset(old), frozenset(new))
    return None


def partial_replay(rule, before, after, fixed):
    """Restore the first and last observable edits separately, leaving other fixes intact."""
    old = before.splitlines()
    new = after.splitlines()
    if len(old) + len(new) > 20000:
        return None
    edits = [op for op in SequenceMatcher(None, old, new).get_opcodes() if op[0] != "equal"]
    if len(edits) < 2:
        return None
    def replay(blocks):
        for _, i, j, a, b in blocks:
            mutated = windows("\n".join(new[:a] + old[i:j] + new[b:]))
            if mutated.keys() != fixed.keys():
                return bool(rule and rule.reversal(delta(fixed, mutated), delta(mutated, fixed)))
        return None

    first = replay(edits)
    if first is not None:
        return first, replay(reversed(edits))
    return None


def compare(events, read):
    """Score forward edits only against earlier repairs on this path."""
    rules = []
    prev, after = None, None
    for sha, edit, candidate, evaluate in events:
        if not candidate and not (evaluate and rules):
            continue
        before = after if prev == edit.before else windows(read(edit.before))
        after = windows(read(edit.after))
        prev = edit.after
        old, new = delta(before, after), delta(after, before)
        if evaluate and old and new:
            for fix, rule in reversed(rules):
                line = rule.reversal(old, new)
                if line:
                    yield sha, fix, line
        if candidate:
            rule = learn(old, new)
            if rule:
                rules.append((sha, rule))
            if evaluate:
                partial = partial_replay(rule, read(edit.before), read(edit.after), after)
                yield sha, None, (bool(old), bool(rule and rule.reversal(new, old)), partial)


def audit(base, output):
    """Score historical reversals separately from chronological forward alerts."""
    timeline = defaultdict(list)
    records = {}
    for sha, title, edits, kind in changes(base):
        if title.lstrip().startswith(("=", "+", "-", "@")):
            title = "'" + title
        records[sha] = dict(candidate=int(bool(kind)), evidence=kind, sources=len(edits),
                            prior_alerts=set(), restored_files=0, paired_files=0,
                            multi_edit_files=0, first_hits=0, last_hits=0, title=title)
        for edit in edits:
            timeline[edit.path].append((sha, edit, records[sha]["candidate"], True))
    with blobs() as read:
        for events in timeline.values():
            for sha, fix, result in compare(events, read):
                row = records[sha]
                if fix:
                    row["prior_alerts"].add(fix)
                else:
                    row["restored_files"] += result[0]
                    row["paired_files"] += result[1]
                    if result[2] is not None:
                        row["multi_edit_files"] += 1
                        row["first_hits"] += result[2][0]
                        row["last_hits"] += result[2][1]
    with open(output, "w", newline="", encoding="utf-8") as stream:
        writer = csv.writer(stream)
        writer.writerow(["commit", *next(iter(records.values()))])
        for sha, row in records.items():
            row["prior_alerts"] = " ".join(sorted(row["prior_alerts"]))
            writer.writerow([sha, *row.values()])
    candidates = [r for r in records.values() if r["candidate"]]
    print("review candidates:", len(candidates), "of", len(records))
    for field in ("sources", "restored_files", "paired_files", "multi_edit_files", "first_hits", "last_hits"):
        print(field, sum(bool(r[field]) for r in candidates), sum(r[field] for r in candidates))
    print("forward alerts:", sum(bool(r["prior_alerts"]) for r in records.values()))


def check(base, head):
    """Only materialize rules relevant to the proposed edits."""
    edits = next(changes(base, head))[2]
    pending = {e.path: e for e in edits if e.before.strip("0") and e.after.strip("0")}
    history = defaultdict(list)
    for sha, _, previous, kind in changes(base):
        if kind:
            for e in previous:
                if e.path in pending and e.before.strip("0") and e.after.strip("0"):
                    history[e.path].append((sha, e, True, False))

    failed = False
    with blobs() as read:
        for path, examples in history.items():
            examples.append((head, pending[path], False, True))
            for _, fix, line in compare(examples, read):
                if fix:
                    print(f"{path!r}:{line} restores code replaced by {fix}. "
                          "Review the fix and preserve its behavior.")
                    failed = True
                    break
    print(f"Compared {len(edits)} source edits against repairs through {base}.")
    return int(failed)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--base", required=True)
    parser.add_argument("--head", default="HEAD")
    parser.add_argument("--audit", metavar="CSV")
    args = parser.parse_args()
    if git("rev-parse", "--is-shallow-repository").strip() != b"false":
        parser.error("full history required (fetch-depth: 0)")
    base = revision(args.base)
    if args.audit:
        return audit(base, args.audit)
    head = revision(args.head)
    if git("merge-base", base, head).decode().strip() != base:
        parser.error("compare the base with the merged candidate")
    return check(base, head)


if __name__ == "__main__":
    raise SystemExit(main())
