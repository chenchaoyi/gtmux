import {RecoveryPanel} from '../ui/RecoveryPanel';
import React from 'react';
import {Linking, ScrollView, StyleSheet, Text, TextInput, TouchableOpacity, View} from 'react-native';
import type {KnowledgeEntry, KnowledgeReviseRequest, KnowledgeReviseResult, KnowledgeRevisionRow} from '../api/client';
import {AnchoredMenu, type MenuAnchor, type MenuItem} from '../ui/AnchoredMenu';
import {BrandLoader} from '../ui/BrandLoader';
import {Chevron} from '../ui/Icons';
import {MarkdownView, type MdColors} from '../ui/MarkdownView';
import {SIcon} from '../ui/SettingsIcons';
import {ERRORED_COLOR, MONO_FONT, type Palette} from '../ui/theme';
import {READING_WIDTH} from '../ui/layout';
import {actsFor, axesLine, provenanceOf, resolveEntry, splitTitleKey, type EntryAct} from './knowledgeModel';
import {formatTopicDisplay, isStandingKnowledgeUse, knowledgeRefinePrompt, knowledgeTopicColors, knowledgeTopicVisual, knowledgeUsage} from './knowledgePresentation';
import {knowledgeReadingStructured} from './knowledgeReading';

type RecordAction = Exclude<EntryAct, {kind: 'feedback'}>['kind'];
export interface KnowledgeEntryReaderProps {
  entry: KnowledgeEntry | null;
  loading: boolean;
  error?: 'failed' | 'timeout' | null;
  pal: Palette;
  zh: boolean;
  scope?: object;
  actionPending?: boolean;
  ageOf: (at?: number) => string;
  onRetry: () => void;
  onAct: (kind: RecordAction, id: string, revision?: string) => void;
  onPromote?: (entry: KnowledgeEntry) => void;
  onFeedback?: (entry: KnowledgeEntry) => void;
  onConfirm?: (id: string) => void;
  onRevise?: (req: KnowledgeReviseRequest) => Promise<KnowledgeReviseResult>;
  loadHistory?: (id: string, signal?: AbortSignal) => Promise<KnowledgeRevisionRow[]>;
  onAskHQ?: (prompt: string) => void;
  onReveal?: (id: string) => void;
  onOpenEntry?: (id: string) => void;
}

function Disclosure({id, title, open, toggle, pal, children}: {
  id: string; title: string; open: boolean; toggle: () => void; pal: Palette; children: React.ReactNode;
}) {
  return <View style={[styles.section, {borderTopColor: pal.divider}]}>
    <TouchableOpacity testID={id} accessibilityRole="button" accessibilityState={{expanded: open}}
      onPress={toggle} style={styles.sectionHead}>
      <Text style={[styles.sectionTitle, {color: pal.fg}]}>{title}</Text>
      <Chevron size={16} color={pal.fg2} open={open} />
    </TouchableOpacity>
    {open && children}
  </View>;
}

export function KnowledgeEntryReader({entry, loading, error, pal, zh, scope, actionPending, ageOf, onRetry, onAct, onPromote, onFeedback, onConfirm, onRevise, loadHistory, onAskHQ, onReveal, onOpenEntry}: KnowledgeEntryReaderProps) {
  const [bodyOpen, setBodyOpen] = React.useState(true);
  const [historyOpen, setHistoryOpen] = React.useState(false);
  const [recordOpen, setRecordOpen] = React.useState(false);
  const [revisionsOpen, setRevisionsOpen] = React.useState(false);
  const [revisionsLoading, setRevisionsLoading] = React.useState(false);
  const [revisions, setRevisions] = React.useState<KnowledgeRevisionRow[]>([]);
  const [editing, setEditing] = React.useState(false);
  const [editBaseRevision, setEditBaseRevision] = React.useState('');
  const [editHalfIsAlt, setEditHalfIsAlt] = React.useState(false);
  const [editTitle, setEditTitle] = React.useState('');
  const [editBody, setEditBody] = React.useState('');
  const [editAltTitle, setEditAltTitle] = React.useState('');
  const [editAltBody, setEditAltBody] = React.useState('');
  const [editWhy, setEditWhy] = React.useState('');
  const [editPreview, setEditPreview] = React.useState(false);
  const [editBusy, setEditBusy] = React.useState(false);
  const [editError, setEditError] = React.useState<string | null>(null);
  const [editConflict, setEditConflict] = React.useState(false);
  const [menuOpen, setMenuOpen] = React.useState(false);
  const [preferOriginal, setPreferOriginal] = React.useState(false);
  const [anchor, setAnchor] = React.useState<MenuAnchor | null>(null);
  const more = React.useRef<View>(null);
  const mounted = React.useRef(true);
  React.useEffect(() => {mounted.current = true; return () => {mounted.current = false;};}, []);
  const current = React.useRef({entry: '', scope});
  current.current = {entry: JSON.stringify([entry?.id, entry?.revision]), scope};
  React.useEffect(() => {
    setBodyOpen(true); setHistoryOpen(false); setRecordOpen(false); setRevisionsOpen(false); setRevisions([]);
    setEditing(false); setEditBaseRevision(''); setEditHalfIsAlt(false);
    setEditError(null); setEditConflict(false); setEditPreview(false);
    setMenuOpen(false); setPreferOriginal(false);
  }, [entry?.id, scope]);
  React.useEffect(() => setMenuOpen(false), [entry?.revision]);
  React.useEffect(() => {
    if (!revisionsOpen || !entry?.id || !loadHistory) return;
    const controller = new AbortController();
    setRevisionsLoading(true);
    loadHistory(entry.id, controller.signal)
      .then(rows => {
        if (!controller.signal.aborted && mounted.current) {
          setRevisions(rows);
          setRevisionsLoading(false);
        }
      })
      .catch(() => {
        if (!controller.signal.aborted && mounted.current) setRevisionsLoading(false);
      });
    return () => controller.abort();
  }, [revisionsOpen, entry?.id, entry?.revision, loadHistory]);
  const t = (en: string, cn: string) => zh ? cn : en;
  const retry = <TouchableOpacity testID="knowledge-entry-retry" accessibilityRole="button" disabled={loading}
    onPress={onRetry} style={[styles.retry, {borderColor: pal.divider}]}>
    <Text style={{color: pal.fg, fontSize: 14, fontWeight: '600'}}>{loading ? t('Loading…', '加载中…') : t('Try again', '重新加载')}</Text>
  </TouchableOpacity>;
  if (!entry) return loading
    ? <View style={styles.state}><BrandLoader label={t('Loading entry…', '正在加载条目…')} neutral={pal.fg3} labelColor={pal.fg2} /></View>
    : <ScrollView contentContainerStyle={styles.notice}>
      <RecoveryPanel pal={pal} icon={error === 'timeout' ? 'time' : 'document'}
        title={error === 'timeout' ? t('Loading timed out', '加载超时') : t('Could not load this entry', '暂时无法加载条目')}
        body={t('Retry or return to the knowledge base and select another entry.', '请重试，或返回知识库选择其他条目。')}
        primary={{id: 'knowledge-entry-retry', label: t('Try again', '重新加载'), retry: true, onPress: onRetry}} />
    </ScrollView>;

  const hasAlternate = !!(entry.alt_title || entry.alt_body);
  const baseResolved = resolveEntry(entry, zh);
  const resolved = hasAlternate && preferOriginal
    ? (baseResolved.title === entry.alt_title
        ? {title: entry.title, body: entry.body, tag: entry.lang ?? ''}
        : {title: entry.alt_title || entry.title, body: entry.alt_body ?? entry.body, tag: entry.alt_lang ?? ''})
    : baseResolved;
  const parts = knowledgeReadingStructured(resolved.body);
  const use = knowledgeUsage(entry, zh);
  const isRule = isStandingKnowledgeUse(entry);
  const actions = actsFor(entry);
  const primary = actions.find(a => a.kind === 'feedback' || a.kind === 'carry' || a.kind === 'land');
  const secondary = actions.filter(a => a !== primary);
  const key = current.current.entry;
  const entryID = entry.id;
  const revision = entry.revision;
  const run = (action: EntryAct) => {
    if (!mounted.current || current.current.entry !== key || current.current.scope !== scope) return;
    if (action.kind === 'feedback') void Linking.openURL(action.url);
    else onAct(action.kind, entryID, revision);
  };
  const label = (action: EntryAct) => action.kind === 'feedback' ? t('Prepare feedback', '准备反馈')
    : action.kind === 'carry' ? t('Write instructions', '写入指令')
    : action.kind === 'land' ? t('Record result', '记录结果')
    : action.kind === 'withdraw' ? t('Cancel plan', '取消安排') : t('No longer applicable', '不再适用');
  const isVaultLocked = !!entry.vault_locked;
  const isMaskedVault = !isVaultLocked && !!(entry.sensitive || entry.encrypted) && !resolved.body?.trim();
  const isPendingPromotion = !!(entry.promoted_at && !entry.landed_at);
  const items: MenuItem[] = [
    ...(!isMaskedVault && !isVaultLocked && onRevise ? [{
      key: 'edit',
      label: t('Edit', '编辑条目'),
      icon: 'pencil' as const,
      danger: false,
      onPress: () => {
        setEditBaseRevision(entry.revision ?? '');
        setEditTitle(entry.title ?? '');
        setEditBody(entry.body ?? '');
        setEditAltTitle(entry.alt_title ?? '');
        setEditAltBody(entry.alt_body ?? '');
        setEditHalfIsAlt(hasAlternate && resolved.title === entry.alt_title);
        setEditWhy('');
        setEditPreview(false);
        setEditError(null);
        setEditConflict(false);
        setEditing(true);
      },
    }] : []),
    ...(!isPendingPromotion && onPromote ? [{
      key: 'promote',
      label: isRule ? t('Rule scope…', '调整规则范围…') : t('Promote to rule', '设为常驻规则'),
      icon: 'check' as const,
      danger: false,
      onPress: () => onPromote(entry),
    }] : []),
    ...(!isPendingPromotion && !(entry.sensitive || entry.encrypted) && onFeedback ? [{
      key: 'send-feedback',
      label: t('Send feedback to gtmux…', '向 gtmux 提改进建议…'),
      icon: 'share' as const,
      danger: false,
      onPress: () => onFeedback(entry),
    }] : []),
    ...(onAskHQ ? [{
      key: 'revise',
      label: t('Ask HQ to refine', '让 HQ 精炼整理'),
      icon: 'pencil' as const,
      danger: false,
      onPress: () => onAskHQ(knowledgeRefinePrompt(entryID, splitTitleKey(resolved.title, entryID).rest, zh)),
    }] : []),
    ...secondary.map(action => ({key: action.kind, label: label(action),
      icon: (action.kind === 'land' ? 'check' : action.kind === 'withdraw' ? 'return' : 'trash') as 'check' | 'return' | 'trash',
      danger: action.kind === 'retire', onPress: () => run(action)})),
  ];
  const colors: MdColors = {text: pal.fg, dim: pal.fg2, code: pal.fg, codeBg: pal.surface, border: pal.divider, link: pal.fg};
  const markdown = (source: string) => <MarkdownView source={source} colors={colors} fontSize={16} selectable calmEmphasis />;
  const targetLang = resolved.title === entry.title ? entry.alt_lang : entry.lang;
  const altToggleLabel = hasAlternate
    ? (targetLang === 'en' ? t('View English', '查看英文')
        : targetLang === 'zh' ? t('View Chinese', '查看中文')
        : (resolved.title === entry.title ? t('View translation', '查看译文') : t('View original', '查看原文')))
    : '';
  const activeEditTitle = hasAlternate && editHalfIsAlt ? editAltTitle : editTitle;
  const activeEditBody = hasAlternate && editHalfIsAlt ? editAltBody : editBody;
  const setActiveEditTitle = (val: string) => {
    if (hasAlternate && editHalfIsAlt) setEditAltTitle(val);
    else setEditTitle(val);
  };
  const setActiveEditBody = (val: string) => {
    if (hasAlternate && editHalfIsAlt) setEditAltBody(val);
    else setEditBody(val);
  };
  const submitEdit = async () => {
    const cleanTitle = editTitle.trim();
    if (!onRevise || !cleanTitle || editBusy) return;
    setEditBusy(true);
    setEditError(null);
    setEditConflict(false);
    try {
      const req: KnowledgeReviseRequest = {
        id: entryID,
        base_revision: editBaseRevision,
        title: cleanTitle,
        body: editBody,
        ...(hasAlternate ? {
          alt_lang: entry.alt_lang || (entry.lang === 'zh' ? 'en' : 'zh'),
          alt_title: editAltTitle.trim(),
          alt_body: editAltBody,
        } : {}),
        why: editWhy.trim() || undefined,
      };
      const r = await onRevise(req);
      if (!mounted.current || current.current.scope !== scope) return;
      if (!r.ok) {
        setEditConflict(!!r.conflict);
        setEditError(
          r.conflict
            ? t('This entry changed elsewhere. Reload the latest version to compare before saving.', '该条目已在别处更新，请重新加载最新版本核对后再保存。')
            : r.error,
        );
        return;
      }
      setEditing(false);
      setEditError(null);
      setEditConflict(false);
    } catch {
      if (mounted.current && current.current.scope === scope) {
        setEditError(t('Could not save revision. Your draft is preserved.', '保存失败，草稿已保留，请重试。'));
      }
    } finally {
      if (mounted.current) setEditBusy(false);
    }
  };
  const primaryIcon: 'share' | 'check' | 'pencil' =
    primary?.kind === 'feedback' ? 'share' : primary?.kind === 'land' ? 'check' : 'pencil';
  const topicVisual = entry.topic ? knowledgeTopicVisual(entry.topic) : null;
  const topicColors = entry.topic ? knowledgeTopicColors(entry.topic, pal) : null;
  return <View style={styles.reader}>
    <ScrollView testID="knowledge-entry-reading" keyboardShouldPersistTaps="handled" contentContainerStyle={styles.scroll}>
      {topicVisual && topicColors && (
        <View style={styles.topicBadgeRow}>
          <View testID="knowledge-reader-topic-pill" style={[styles.topicPill, {backgroundColor: topicColors.bg, borderColor: topicColors.border}]}>
            <SIcon name={topicVisual.icon} size={13} color={topicColors.ink} />
            <Text style={[styles.topicPillText, {color: topicColors.ink}]} numberOfLines={1}>
              {formatTopicDisplay(entry.topic, zh)}
            </Text>
          </View>
        </View>
      )}
      <Text accessibilityRole="header" style={[styles.title, {color: pal.fg}]}>{splitTitleKey(resolved.title, entry.id).rest}</Text>
      <View style={styles.metadata}>
        <View testID="knowledge-use-summary" style={styles.status}>
          <Text style={[styles.meta, {color: pal.fg2}]}>
            {[
              (entry.sensitive || entry.encrypted) ? t('Vault', '隐私保险库') : '',
              ageOf(entry.at),
              (entry.hits ?? 0) >= 2 ? `×${entry.hits}` : '',
              use.state || use.title,
            ].filter(Boolean).join(' · ')}
          </Text>
        </View>
        {entry.status === 'hypothesis' && onConfirm && (
          <TouchableOpacity
            testID="knowledge-entry-confirm"
            accessibilityRole="button"
            onPress={() => onConfirm(entry.id)}
            style={[styles.langToggle, {borderColor: pal.divider, backgroundColor: pal.surface}]}
          >
            <Text style={{fontSize: 12, fontWeight: '600', color: pal.fg}}>{t('Confirm', '确认')}</Text>
          </TouchableOpacity>
        )}
        {hasAlternate && (
          <TouchableOpacity
            testID="knowledge-entry-lang-toggle"
            accessibilityRole="button"
            onPress={() => setPreferOriginal(v => !v)}
            style={[styles.langToggle, {borderColor: pal.divider, backgroundColor: pal.surface}]}
          >
            <Text style={{fontSize: 12, fontWeight: '600', color: pal.fg2}}>{altToggleLabel}</Text>
          </TouchableOpacity>
        )}
        <TouchableOpacity ref={more} testID="knowledge-entry-more" accessibilityRole="button" accessibilityLabel={t('More entry actions', '更多条目操作')}
          accessibilityState={{expanded: menuOpen}} style={styles.more} onPress={() => {
            setAnchor(null); more.current?.measureInWindow((x, y, width, height) => setAnchor({x, y, width, height})); setMenuOpen(true);
          }}>
          <Text style={{fontSize: 13, color: pal.fg2}}>{t('More', '更多')}</Text><SIcon name="chevronDown" size={14} color={pal.fg2} />
        </TouchableOpacity>
      </View>
      {Array.isArray(entry.tags) && entry.tags.length > 0 && (
        <View testID="knowledge-entry-tags" style={styles.tagsRow}>
          {entry.tags.map(tag => (
            <View key={tag} style={[styles.tagChip, {backgroundColor: pal.surface, borderColor: pal.divider}]}>
              <Text style={[styles.tagText, {color: pal.fg2}]}>#{tag}</Text>
            </View>
          ))}
        </View>
      )}
      {(loading || error) && <View style={[styles.refresh, {borderColor: pal.divider}]}>
        <Text style={[styles.meta, {color: pal.fg2}]}>{loading ? t('Refreshing…', '正在刷新…') : t('Content could not be refreshed', '内容暂未刷新')}</Text>{retry}
      </View>}
      {editing && !isMaskedVault && !isVaultLocked ? (
        <View testID="knowledge-editor" style={[styles.editorWrap, {borderColor: pal.divider, backgroundColor: pal.surface}]}>
          <View style={styles.editorHead}>
            <TouchableOpacity
              testID="knowledge-edit-write"
              accessibilityRole="button"
              accessibilityState={{selected: !editPreview}}
              onPress={() => setEditPreview(false)}
              style={[styles.langToggle, {borderColor: !editPreview ? pal.fg : pal.divider, backgroundColor: !editPreview ? pal.fg : pal.bg}]}
            >
              <Text style={[styles.editorTabText, {color: !editPreview ? pal.bg : pal.fg2}]}>{t('Write', '编辑')}</Text>
            </TouchableOpacity>
            <TouchableOpacity
              testID="knowledge-edit-preview"
              accessibilityRole="button"
              accessibilityState={{selected: editPreview}}
              onPress={() => setEditPreview(true)}
              style={[styles.langToggle, {borderColor: editPreview ? pal.fg : pal.divider, backgroundColor: editPreview ? pal.fg : pal.bg}]}
            >
              <Text style={[styles.editorTabText, {color: editPreview ? pal.bg : pal.fg2}]}>{t('Preview', '预览')}</Text>
            </TouchableOpacity>
            {hasAlternate && (
              <>
                <TouchableOpacity
                  testID="knowledge-edit-half-primary"
                  accessibilityRole="button"
                  accessibilityState={{selected: !editHalfIsAlt}}
                  onPress={() => setEditHalfIsAlt(false)}
                  style={[styles.langToggle, {borderColor: !editHalfIsAlt ? pal.fg : pal.divider, backgroundColor: !editHalfIsAlt ? pal.fg : pal.bg}]}
                >
                  <Text style={[styles.editorTabText, {color: !editHalfIsAlt ? pal.bg : pal.fg2}]}>
                    {(entry.lang || 'primary').toUpperCase()}
                  </Text>
                </TouchableOpacity>
                <TouchableOpacity
                  testID="knowledge-edit-half-alt"
                  accessibilityRole="button"
                  accessibilityState={{selected: editHalfIsAlt}}
                  onPress={() => setEditHalfIsAlt(true)}
                  style={[styles.langToggle, {borderColor: editHalfIsAlt ? pal.fg : pal.divider, backgroundColor: editHalfIsAlt ? pal.fg : pal.bg}]}
                >
                  <Text style={[styles.editorTabText, {color: editHalfIsAlt ? pal.bg : pal.fg2}]}>
                    {(entry.alt_lang || (entry.lang === 'zh' ? 'en' : 'zh')).toUpperCase()}
                  </Text>
                </TouchableOpacity>
              </>
            )}
          </View>
          <TextInput
            testID="knowledge-edit-title"
            value={activeEditTitle}
            editable={!editBusy}
            onChangeText={setActiveEditTitle}
            placeholder={t('Title', '标题')}
            placeholderTextColor={pal.fg3}
            style={[styles.editorInput, {color: pal.fg, borderColor: pal.divider, backgroundColor: pal.bg}]}
          />
          {editPreview ? (
            <View testID="knowledge-edit-preview-box" style={[styles.editorPreview, {borderColor: pal.divider, backgroundColor: pal.bg}]}>
              {activeEditBody.trim() ? markdown(activeEditBody) : <Text style={[styles.meta, {color: pal.fg3}]}>{t('Nothing to preview.', '暂无可预览内容。')}</Text>}
            </View>
          ) : (
            <TextInput
              testID="knowledge-edit-body"
              value={activeEditBody}
              editable={!editBusy}
              onChangeText={setActiveEditBody}
              multiline
              textAlignVertical="top"
              placeholder={t('Markdown content…', '支持 Markdown 正文…')}
              placeholderTextColor={pal.fg3}
              style={[styles.editorBodyInput, {color: pal.fg, borderColor: pal.divider, backgroundColor: pal.bg}]}
            />
          )}
          <TextInput
            testID="knowledge-edit-why"
            value={editWhy}
            editable={!editBusy}
            onChangeText={setEditWhy}
            placeholder={t('Revision note (optional)', '修订说明（可选）')}
            placeholderTextColor={pal.fg3}
            style={[styles.editorInput, {color: pal.fg, borderColor: pal.divider, backgroundColor: pal.bg}]}
          />
          {!!editError && (
            <View testID="knowledge-edit-error" style={styles.editorErrorBox}>
              <Text style={[styles.meta, {color: ERRORED_COLOR}]}>{editError}</Text>
              {editConflict && (
                <TouchableOpacity
                  testID="knowledge-edit-reload"
                  accessibilityRole="button"
                  onPress={() => { setEditing(false); setEditError(null); setEditConflict(false); onRetry(); }}
                  style={[styles.vaultBtn, {borderColor: pal.divider, backgroundColor: pal.bg}]}
                >
                  <Text style={[styles.editorTabText, {color: pal.fg}]}>{t('Reload latest', '重新加载最新版本')}</Text>
                </TouchableOpacity>
              )}
            </View>
          )}
          <View style={styles.editorActions}>
            <TouchableOpacity
              testID="knowledge-edit-cancel"
              accessibilityRole="button"
              disabled={editBusy}
              onPress={() => { setEditing(false); setEditError(null); setEditConflict(false); }}
              style={[styles.vaultBtn, {borderColor: pal.divider, backgroundColor: pal.bg}]}
            >
              <Text style={[styles.editorTabText, {color: pal.fg2}]}>{t('Cancel', '取消')}</Text>
            </TouchableOpacity>
            <TouchableOpacity
              testID="knowledge-edit-save"
              accessibilityRole="button"
              disabled={editBusy || editTitle.trim() === ''}
              onPress={() => { void submitEdit(); }}
              style={[styles.vaultBtn, {borderColor: pal.fg, backgroundColor: pal.fg}]}
            >
              <Text style={[styles.editorTabText, {color: pal.bg}]}>{editBusy ? t('Saving…', '保存中…') : t('Save revision', '保存修订')}</Text>
            </TouchableOpacity>
          </View>
        </View>
      ) : isVaultLocked ? (
        <View testID="knowledge-vault-locked" style={[styles.vaultCard, {backgroundColor: pal.surface, borderColor: pal.divider}]}>
          <Text style={[styles.vaultTitle, {color: pal.fg}]}>{t('Private vault key unavailable', '隐私保险库密钥不可用')}</Text>
          <Text style={[styles.meta, {color: pal.fg2}]}>
            {t('This entry is encrypted and cannot be decrypted or edited until the vault key is restored on this host.', '该条目已加密，本机恢复隐私保险库密钥前无法解密或编辑。')}
          </Text>
        </View>
      ) : isMaskedVault ? (
        <View testID="knowledge-vault-mask" style={[styles.vaultCard, {backgroundColor: pal.surface, borderColor: pal.divider}]}>
          <Text style={[styles.vaultTitle, {color: pal.fg}]}>{t('Private vault content hidden', '隐私保险库内容已隐藏')}</Text>
          <Text style={[styles.meta, {color: pal.fg2}]}>
            {t('Sensitive entries stay hidden until you explicitly reveal them.', '敏感条目默认隐藏，仅在你主动查看时在服务端解密读取。')}
          </Text>
          {onReveal && (
            <TouchableOpacity
              testID="knowledge-vault-reveal"
              accessibilityRole="button"
              disabled={loading}
              onPress={() => onReveal(entry.id)}
              style={[styles.vaultBtn, {borderColor: pal.divider, backgroundColor: pal.bg}]}
            >
              <Text style={{color: pal.fg, fontSize: 14, fontWeight: '600'}}>
                {loading ? t('Revealing…', '正在显示…') : t('Reveal content', '显示内容')}
              </Text>
            </TouchableOpacity>
          )}
        </View>
      ) : !resolved.body?.trim() ? (
        <Text style={[styles.emptyBody, {color: pal.fg2}]}>{t('No content to display', '暂无可显示的正文')}</Text>
      ) : null}
      {!editing && !isVaultLocked && parts.takeaways.length > 0 && (
        <View testID="knowledge-takeaways-card" style={[styles.takeawaysCard, {backgroundColor: pal.surface, borderColor: pal.divider, borderLeftColor: pal.fg2}]}>
          <Text accessibilityRole="header" style={[styles.takeawaysLabel, {color: pal.fg2}]}>
            {t('Takeaways', '核心要点')}
          </Text>
          {markdown(parts.takeaways.join('\n\n'))}
        </View>
      )}
      {!editing && !isVaultLocked && !!parts.lead && <View testID="knowledge-core-guidance" style={styles.guidance}>
        <View style={styles.guidanceHead}><View style={[styles.accent, {backgroundColor: pal.fg3}]} /><Text accessibilityRole="header" style={[styles.sectionTitle, {color: pal.fg}]}>{t('Key guidance', '核心建议')}</Text></View>
        {markdown(parts.lead)}
      </View>}
      {!editing && !isVaultLocked && !!parts.body.trim() && <Disclosure id="knowledge-body-details" title={t('Details', '正文说明')} open={bodyOpen} toggle={() => setBodyOpen(o => !o)} pal={pal}>{markdown(parts.body)}</Disclosure>}
      {!editing && !isVaultLocked && !!parts.history && (
        <Disclosure
          id="knowledge-history-details"
          title={parts.historyCount > 0
            ? t(`Evidence & history (${parts.historyCount})`, `证据与历史（${parts.historyCount} 段）`)
            : t('Evidence & history', '证据与历史')}
          open={historyOpen}
          toggle={() => setHistoryOpen(o => !o)}
          pal={pal}
        >
          {markdown(parts.history)}
        </Disclosure>
      )}
      {Array.isArray(entry.backlinks) && entry.backlinks.length > 0 && (
        <View testID="knowledge-backlinks" style={[styles.section, {borderTopColor: pal.divider}]}>
          <View style={styles.backlinksHead}>
            <Text style={[styles.sectionTitle, {color: pal.fg}]}>{t('Referenced by', '被以下条目引用')}</Text>
            <Text style={[styles.meta, {color: pal.fg3}]}>{entry.backlinks.length}</Text>
          </View>
          <View style={styles.backlinksList}>
            {entry.backlinks.map(bl => {
              const blTitle = zh && bl.alt_lang === 'zh' && bl.alt_title
                ? bl.alt_title
                : !zh && bl.alt_lang === 'en' && bl.alt_title
                ? bl.alt_title
                : bl.title;
              return (
                <TouchableOpacity
                  key={bl.id}
                  testID={`knowledge-backlink-${bl.id}`}
                  accessibilityRole="button"
                  disabled={!onOpenEntry}
                  onPress={() => onOpenEntry?.(bl.id)}
                  style={[styles.backlinkRow, {backgroundColor: pal.surface, borderColor: pal.divider}]}
                >
                  <Text style={[styles.backlinkTitle, {color: pal.fg}]} numberOfLines={1}>
                    {splitTitleKey(blTitle, bl.id).rest}
                  </Text>
                  <Text style={[styles.backlinkId, {color: pal.fg3}]} numberOfLines={1}>{bl.id}</Text>
                </TouchableOpacity>
              );
            })}
          </View>
        </View>
      )}
      <Disclosure id="knowledge-record-details" title={t('Entry info', '条目信息')} open={recordOpen} toggle={() => setRecordOpen(o => !o)} pal={pal}>
        <View style={styles.records}>
          <Text selectable style={[styles.meta, {color: pal.fg2}]}>{entry.id}</Text>
          {!!resolved.tag && <Text style={[styles.meta, {color: pal.fg2}]}>{t('Original language: ', '原文语言：')}{resolved.tag === 'zh' ? t('Chinese', '中文') : resolved.tag === 'en' ? t('English', '英文') : resolved.tag}</Text>}
          {!!axesLine(entry, zh) && <Text testID="knowledge-axes" style={[styles.meta, {color: pal.fg2}]}>{axesLine(entry, zh)}</Text>}
          {!!provenanceOf(entry, zh) && <Text style={[styles.meta, {color: pal.fg2}]}>{provenanceOf(entry, zh)}</Text>}
          <Text style={[styles.meta, {color: pal.fg2}]}>{use.line}</Text>
          <Text style={[styles.meta, {color: pal.fg2}]}>{use.explanation}</Text>
          {!!entry.audience_repo && <Text selectable style={[styles.meta, {color: pal.fg2}]}>{entry.audience_repo}</Text>}
          {!!entry.promote_why && <Text style={[styles.meta, {color: pal.fg2}]}>{entry.promote_why}</Text>}
          {!!entry.landed_ref && <Text selectable style={[styles.meta, {color: pal.fg2}]}>{t('Recorded result: ', '应用记录：')}{entry.landed_ref}</Text>}
          {!!entry.promote_target && <Text style={[styles.meta, {color: pal.fg2}]}>{t('Planned destination: ', '计划位置：')}{entry.promote_target}</Text>}
          {loadHistory && (
            <View style={[styles.revSec, {borderTopColor: pal.divider}]}>
              <TouchableOpacity
                testID="knowledge-history-revisions"
                accessibilityRole="button"
                accessibilityState={{expanded: revisionsOpen}}
                onPress={() => setRevisionsOpen(o => !o)}
                style={styles.revHead}
              >
                <Text style={[styles.meta, {color: pal.fg, fontWeight: '600'}]}>{t('Revision history', '修订历史')}</Text>
                <Chevron size={14} color={pal.fg2} open={revisionsOpen} />
              </TouchableOpacity>
              {revisionsOpen && (
                <View testID="knowledge-history-revisions-list" style={styles.revList}>
                  {revisionsLoading ? (
                    <Text style={[styles.meta, {color: pal.fg3}]}>{t('Loading revisions…', '正在加载历史…')}</Text>
                  ) : revisions.length === 0 ? (
                    <Text style={[styles.meta, {color: pal.fg3}]}>{t('No revisions recorded.', '暂无修订记录。')}</Text>
                  ) : (
                    revisions.map(rv => (
                      <View key={`${rv.revision}-${rv.at}`} style={[styles.revRow, {borderLeftColor: pal.divider}]}>
                        <Text style={[styles.revMono, {color: pal.fg2}]}>
                          {[rv.revision.slice(0, 8), ageOf(rv.at), rv.current ? t('Current', '当前') : rv.op].filter(Boolean).join(' · ')}
                        </Text>
                        <Text style={[styles.meta, {color: pal.fg}]}>{rv.title}</Text>
                        {!!rv.why && <Text style={[styles.meta, {color: pal.fg3}]}>{rv.why}</Text>}
                      </View>
                    ))
                  )}
                </View>
              )}
            </View>
          )}
        </View>
      </Disclosure>
    </ScrollView>
    {!!primary && !actionPending && <View testID="knowledge-entry-footer" style={[styles.footer, {backgroundColor: pal.bg, borderTopColor: pal.divider}]}>
      <TouchableOpacity testID={`knowledge-act-${primary.kind}`} accessibilityRole="button" onPress={() => run(primary)} style={[styles.primary, {borderColor: pal.divider, backgroundColor: pal.surface}]}>
        <SIcon name={primaryIcon} color={pal.fg} size={19} /><Text style={[styles.primaryText, {color: pal.fg}]}>{label(primary)}</Text>
      </TouchableOpacity>
    </View>}
    <AnchoredMenu testID="knowledge-act" visible={menuOpen} anchor={anchor} title={t('Entry actions', '条目操作')}
      sections={[items.filter(item => !item.danger), items.filter(item => item.danger)]} iconPlacement="leading" pal={pal}
      closeLabel={t('Close actions', '关闭操作菜单')} onClose={() => setMenuOpen(false)} />
  </View>;
}

const styles = StyleSheet.create({
  reader: {flex: 1, minHeight: 0, minWidth: 0},
  scroll: {paddingHorizontal: 20, paddingTop: 20, paddingBottom: 28, width: '100%', maxWidth: READING_WIDTH, alignSelf: 'center'},
  topicBadgeRow: {flexDirection: 'row', alignItems: 'center', marginBottom: 8},
  topicPill: {flexDirection: 'row', alignItems: 'center', gap: 5, paddingHorizontal: 8, paddingVertical: 3, borderRadius: 999, borderWidth: StyleSheet.hairlineWidth, maxWidth: '100%'},
  topicPillText: {fontSize: 12, fontWeight: '600', flexShrink: 1},
  title: {fontSize: 21, lineHeight: 29, fontWeight: '700'},
  metadata: {flexDirection: 'row', alignItems: 'center', gap: 12, marginTop: 2},
  status: {flex: 1},
  langToggle: {minHeight: 32, paddingHorizontal: 10, borderRadius: 16, borderWidth: StyleSheet.hairlineWidth, justifyContent: 'center'},
  more: {minHeight: 44, paddingHorizontal: 4, flexDirection: 'row', alignItems: 'center', gap: 4},
  meta: {fontSize: 13, lineHeight: 20},
  guidance: {marginTop: 28, gap: 14, marginBottom: 8},
  takeawaysCard: {marginTop: 18, padding: 14, borderRadius: 10, borderWidth: StyleSheet.hairlineWidth, borderLeftWidth: 3, gap: 8},
  takeawaysLabel: {fontSize: 13, fontWeight: '600'},
  guidanceHead: {flexDirection: 'row', alignItems: 'center', gap: 10},
  accent: {width: 3, height: 20, borderRadius: 2},
  section: {marginTop: 24, borderTopWidth: StyleSheet.hairlineWidth},
  sectionHead: {minHeight: 56, flexDirection: 'row', alignItems: 'center', gap: 16, paddingVertical: 12},
  sectionTitle: {flex: 1, fontSize: 18, lineHeight: 25, fontWeight: '600'},
  records: {gap: 10},
  emptyBody: {fontSize: 16, lineHeight: 24, marginTop: 24},
  refresh: {marginTop: 18, paddingTop: 8, borderTopWidth: StyleSheet.hairlineWidth, gap: 4},
  footer: {paddingHorizontal: 20, paddingVertical: 12, borderTopWidth: StyleSheet.hairlineWidth},
  primary: {minHeight: 48, borderWidth: StyleSheet.hairlineWidth, borderRadius: 10, paddingVertical: 12, paddingHorizontal: 16, flexDirection: 'row', gap: 10, alignItems: 'center', justifyContent: 'center', width: '100%', maxWidth: READING_WIDTH, alignSelf: 'center'},
  primaryText: {fontSize: 16, lineHeight: 22, fontWeight: '600', flexShrink: 1},
  retry: {minHeight: 44, borderWidth: StyleSheet.hairlineWidth, borderRadius: 9, paddingHorizontal: 16, paddingVertical: 10, alignSelf: 'flex-start', justifyContent: 'center'},
  tagsRow: {flexDirection: 'row', flexWrap: 'wrap', gap: 6, marginTop: 8},
  tagChip: {paddingHorizontal: 8, paddingVertical: 3, borderRadius: 6, borderWidth: StyleSheet.hairlineWidth},
  tagText: {fontSize: 12, fontWeight: '500'},
  vaultCard: {marginTop: 22, padding: 16, borderRadius: 12, borderWidth: StyleSheet.hairlineWidth, gap: 10},
  vaultTitle: {fontSize: 16, fontWeight: '600'},
  vaultBtn: {minHeight: 40, paddingHorizontal: 14, paddingVertical: 8, borderRadius: 8, borderWidth: StyleSheet.hairlineWidth, alignSelf: 'flex-start', justifyContent: 'center'},
  backlinksHead: {flexDirection: 'row', alignItems: 'center', justifyContent: 'space-between', paddingTop: 16, paddingBottom: 10},
  backlinksList: {gap: 8},
  backlinkRow: {paddingHorizontal: 12, paddingVertical: 10, borderRadius: 9, borderWidth: StyleSheet.hairlineWidth, gap: 2},
  backlinkTitle: {fontSize: 14, fontWeight: '600'},
  backlinkId: {fontSize: 12},
  editorWrap: {marginTop: 16, padding: 14, borderRadius: 12, borderWidth: StyleSheet.hairlineWidth, gap: 10},
  editorHead: {flexDirection: 'row', gap: 8},
  editorTabText: {fontSize: 13, fontWeight: '600'},
  editorInput: {borderWidth: StyleSheet.hairlineWidth, borderRadius: 8, paddingHorizontal: 10, paddingVertical: 8, fontSize: 14},
  editorBodyInput: {minHeight: 180, borderWidth: StyleSheet.hairlineWidth, borderRadius: 8, paddingHorizontal: 10, paddingVertical: 10, fontFamily: MONO_FONT, fontSize: 13.5, lineHeight: 20},
  editorPreview: {minHeight: 160, borderWidth: StyleSheet.hairlineWidth, borderRadius: 8, padding: 12},
  editorErrorBox: {gap: 8},
  editorActions: {flexDirection: 'row', justifyContent: 'flex-end', gap: 8},
  revSec: {marginTop: 8, paddingTop: 10, borderTopWidth: StyleSheet.hairlineWidth, gap: 8},
  revHead: {flexDirection: 'row', alignItems: 'center', justifyContent: 'space-between', paddingVertical: 4},
  revList: {gap: 8},
  revRow: {borderLeftWidth: 2, paddingLeft: 10, gap: 2},
  revMono: {fontFamily: MONO_FONT, fontSize: 11.5},
  state: {flex: 1, alignItems: 'center', justifyContent: 'center', padding: 24, gap: 18},
  notice: {padding: 16},
});
