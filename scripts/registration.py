"""Reviewed bindings for historical catalogue identities, independent of CI status."""
import hashlib
from pathlib import PurePosixPath
import re

from acceptance_cases import record


def device_scope(path, case):
    name = PurePosixPath(path).stem.split('.')[0]
    if case.get('kind') == 'reviewed-selector':
        return 'setup'
    if '/diagnostics/' in path:
        return 'diagnostic'
    if 'shot' in name or '/capture/' in path:
        return 'capture'
    if name in ('cursor', 'edge-stability', 'ipad-keys', 'long-press-sheet', 'nativeterm',
                'radar-end', 'radar-refresh-collapsed', 'split-shell', 'urltap', 'smoke'):
        return 'live'
    if name in ('detail-chrome-textsize', 'hq-keyboard', 'share-revoke-confirm', 'knowledge-audience'):
        return 'configuration'
    return 'extended'


def reconcile(rule, lines, path, kind, by_id, declarations, cases):
    # Rules describe expected identities only. No stored result is trusted.
    if 'alias' in rule:
        return [], dict(status='alias', alias=rule['alias'])
    note = {}
    if 'anchor' in rule:
        line = rule['line']
        hits = [i for i, text in enumerate(lines, 1)
                if hashlib.sha256(text.strip().encode()).hexdigest()[:20] == rule['anchor']]
        if line not in hits:
            if len(hits) != 1:
                return [], {}
            line = hits[0]
        note['line'] = line
    if 'scope' in rule:
        scope = rule['scope']
        return [], dict(note, status='retired' if scope == 'removed' else 'support', scope=scope)
    if 'count' in rule:
        token = record(path, str(line), 'pass')['id']
        rows = declarations[kind, token]
        if len(rows) != rule['count']:
            return [], {}
        return [[row] for row in rows], note
    if 'parent' in rule:
        parent = rule['parent']
        symbols = [m[1] for text in lines[:line] if (m := re.match(r'func (\w+)\(', text))]
        if not symbols or symbols[-1] != parent:
            return [], {}
        group = PurePosixPath(path).parent.name
        roots = by_id[kind, record(group, parent, 'pass')['id']]
        if len(roots) != 1:
            return [], {}
        note['parent'] = parent
        if 'child' in rule:
            key = record(group, parent + '/' + rule['child'], 'pass')['id']
            if not by_id[kind, key] and roots[0][1] == 'skip':
                return [], dict(note, status='outside', scope='parentSkip', related=[roots[0][0]])
            return [by_id[kind, key]], note
    ids = rule['ids']
    if not ids or len(ids) != len(set(ids)):
        return [], {}
    groups = [by_id[kind, key] for key in ids]
    if 'parent' in rule and any(cases[kind][pos-1]['test'] != parent
                                for rows in groups for pos, _ in rows):
        return [], {}
    return groups, note
