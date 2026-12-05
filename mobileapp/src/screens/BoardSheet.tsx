// BoardSheet — the supervisor's situation board, read as an OUTLINE (MOBILE §17.3).
//
// The board is an archive: 48,000 characters on the machine this was built for, pinned
// handoff at the top, newest progress at the bottom. Rendering it as one scroll meant
// dragging through everything to reach anything, so it was split into collapsible
// sections down to `###` entries, keeping initial layout cost tiny (~3 ms).

import React, {useDeferredValue, useEffect, useMemo, useRef, useState} from 'react';
import {
  Alert,
  Modal,
  Platform,
  RefreshControl,
  ScrollView,
  StyleSheet,
  Text,
  TextInput,
  TouchableOpacity,
  View,
  useWindowDimensions,
} from 'react-native';
import {useSafeAreaInsets} from 'react-native-safe-area-context';
import {Agent} from '../api/types';
import {useModalEscape} from '../keys/useModalEscape';
import {DisclosureChevron} from '../ui/DisclosureChevron';
import {READING_WIDTH} from '../ui/layout';
import {MarkdownView, MdColors} from '../ui/MarkdownView';
import {MODAL_ORIENTATIONS} from '../ui/modalOrientations';
import {readingColors} from '../ui/ReadingPalette';
import {ERRORED_COLOR, Palette, StatusColor} from '../ui/theme';
import {extractBoardLivePanes, filterBoardLivePanes, filterBoardOutline} from './boardModel';
import {AskItem, askItems, boardOutline, BoardSection, findAsk, parseBoardSections, sectionCount} from './boardSections';

const hit = {top: 8, bottom: 8, left: 8, right: 8};
const chipHit = {top: 4, bottom: 4, left: 4, right: 4};

export function boardMdColors(pal: Palette): MdColors {
  return {
    text: pal.fg,
    dim: pal.fg2,
    code: pal.fg,
    codeBg: pal.surface,
    border: pal.divider,
    link: readingColors(pal).link,
  };
}

export function BoardSheet({
  visible,
  sections,
  age,
  pal,
  zh,
  onClose,
  onDismiss,
  onTell,
  agents,
  onOpenPane,
  onRefresh,
  refreshing = false,
  openFile,
  openPreview,
}: {
  visible: boolean;
  sections: BoardSection[];
  /** Already-formatted age of the board, e.g. "50m ago" — the sheet does no clock work. */
  age: string;
  pal: Palette;
  zh: boolean;
  onClose: () => void;
  /** Optional iOS modal onDismiss hook so deferred navigation runs cleanly after dismissal. */
  onDismiss?: () => void;
  /**
   * The way out of a decision (board-ask-reply): the commander picked one of his items
   * and either takes HQ's recommendation as written (`accept`) or wants to word it
   * himself (`compose`). Absent, the items are read-only.
   */
  onTell?: (item: AskItem, mode: 'accept' | 'compose') => void;
  /** Optional live agents list to resolve status dots and live pane jump targets. */
  agents?: Agent[];
  /** Jump directly from a board pane reference to its session. */
  onOpenPane?: (paneId: string) => void;
  /** Optional pull-to-refresh callback to fetch the latest board immediately. */
  onRefresh?: () => void;
  refreshing?: boolean;
  /** Optional in-app file & localhost dev server preview handlers. */
  openFile?: (reference: string) => void;
  openPreview?: (url: string) => void;
}) {
  const t = (en: string, cn: string) => (zh ? cn : en);
  const insets = useSafeAreaInsets();
  const {width} = useWindowDimensions();
  const wide = width >= READING_WIDTH + 64;
  useModalEscape(visible, onClose);

  const [open, setOpen] = useState<Set<string>>(new Set());
  const [query, setQuery] = useState('');
  const deferredQuery = useDeferredValue(query);
  // Symmetric overrides applied on top of filtered.autoOpenKeys during active search,
  // so auto-expanded sections can be collapsed without mutating pre-search `open` state.
  const [searchToggled, setSearchToggled] = useState<Set<string>>(new Set());

  // The one section gtmux owns and both surfaces lift.
  const ask = useMemo(() => findAsk(sections), [sections]);
  const outline = useMemo(() => boardOutline(sections), [sections]);
  const items = useMemo(() => (ask ? askItems(ask.body) : []), [ask]);
  const mdColors = useMemo(() => boardMdColors(pal), [pal]);

  const hasOpenPane = Boolean(onOpenPane);
  const livePanes = useMemo(
    () => (hasOpenPane ? extractBoardLivePanes(sections, agents) : []),
    [sections, agents, hasOpenPane],
  );
  // Always pass a concrete Set (possibly empty) so MarkdownView never treats an empty
  // live roster as "allow every pane ID in the table".
  const livePaneKey = useMemo(() => livePanes.map(p => p.paneId).join(','), [livePanes]);
  const livePaneIds = useMemo(
    () => new Set(livePaneKey ? livePaneKey.split(',') : []),
    [livePaneKey],
  );

  const searching = deferredQuery.trim() !== '';
  const filtered = useMemo(
    () => filterBoardOutline(outline, ask, items, deferredQuery),
    [outline, ask, items, deferredQuery],
  );
  const shownLivePanes = useMemo(
    () => (searching ? filterBoardLivePanes(livePanes, deferredQuery) : livePanes),
    [livePanes, searching, deferredQuery],
  );

  // Tapping an item asks how to answer it. The two ways are the two things a commander
  // says to a chief of staff: "do as you suggest", or "here is what I want". An item
  // with no recommendation in it offers only the second.
  const tell = (item: AskItem) => {
    if (!onTell) return;
    const buttons: Parameters<typeof Alert.alert>[2] = [];
    if (item.suggests) {
      buttons.push({text: t('Do as you suggest', '按你的建议办'), onPress: () => onTell(item, 'accept')});
    }
    buttons.push({text: t('Let me say…', '我来说…'), onPress: () => onTell(item, 'compose')});
    buttons.push({text: t('Cancel', '取消'), style: 'cancel'});
    Alert.alert(t(`#${item.n}`, `第 ${item.n} 条`), item.head, buttons);
  };

  // Seeded ONCE per open visit, not on every background poll. Re-seeding depends on
  // `[visible, outline]` so reopening the sheet while `board.text` is unchanged still
  // seeds cleanly and prevents the next poll from collapsing sections mid-read.
  const seeded = useRef(false);
  useEffect(() => {
    if (!visible) {
      seeded.current = false;
      setQuery('');
      setSearchToggled(new Set());
    }
  }, [visible]);
  useEffect(() => {
    if (!visible || seeded.current) return;
    const first = outline.find(x => x.title !== '');
    if (!first) return;
    seeded.current = true;
    setOpen(new Set([first.key]));
  }, [visible, outline]);
  useEffect(() => {
    setSearchToggled(new Set());
  }, [deferredQuery]);

  const toggle = (k: string) => {
    if (searching) {
      setSearchToggled(prev => {
        const next = new Set(prev);
        next.has(k) ? next.delete(k) : next.add(k);
        return next;
      });
      return;
    }
    setOpen(prev => {
      const next = new Set(prev);
      next.has(k) ? next.delete(k) : next.add(k);
      return next;
    });
  };

  const toggleChildren = (children: BoardSection[], allOpen: boolean) =>
    setOpen(prev => {
      const next = new Set(prev);
      for (const kid of children) {
        if (allOpen) next.delete(kid.key);
        else next.add(kid.key);
      }
      return next;
    });

  const hasContent = (!!ask && ask.body.trim() !== '') || outline.length > 0;
  const showAsk =
    !!ask &&
    ask.body.trim() !== '' &&
    (searching
      ? filtered.askItems.length > 0 || filtered.askBodyMatched
      : true);
  const shownAskItems = searching ? filtered.askItems : items;
  const shownOutline = searching ? filtered.outline : outline;
  const isOpen = (key: string) =>
    searching
      ? filtered.autoOpenKeys.has(key) !== searchToggled.has(key)
      : open.has(key);

  // On iOS pageSheet modals, the system already insets the top edge; Android modals are
  // full-screen and need top safe-area padding so the header clears the status bar.
  const topInset = Platform.OS === 'android' ? insets.top : 0;

  return (
    <Modal
      supportedOrientations={MODAL_ORIENTATIONS}
      visible={visible}
      animationType="slide"
      presentationStyle="pageSheet"
      onDismiss={onDismiss}
      onRequestClose={onClose}>
      <View
        style={[
          styles.root,
          {
            backgroundColor: pal.bg,
            paddingTop: topInset,
            paddingLeft: insets.left,
            paddingRight: insets.right,
          },
        ]}>
        <View style={[styles.head, {borderBottomColor: pal.divider}]}>
          <View style={styles.mid}>
            <Text accessibilityRole="header" style={[styles.title, {color: pal.fg}]}>
              {t('Situation board', '态势板')}
            </Text>
            <Text style={[styles.sub, {color: pal.fg2}]} numberOfLines={1}>
              {age}
              {age ? ' · ' : ''}
              {t('read-only', '只读')}
            </Text>
          </View>
          <TouchableOpacity
            testID="hq-board-close"
            accessibilityRole="button"
            accessibilityLabel={t('Close situation board', '关闭态势板')}
            onPress={onClose}
            hitSlop={hit}
            style={[styles.close, {borderColor: pal.divider}]}>
            <Text style={[styles.closeText, {color: pal.fg}]}>{t('Done', '完成')}</Text>
          </TouchableOpacity>
        </View>

        {hasContent && (
          <View style={[styles.searchWrap, {borderBottomColor: pal.divider}]}>
            <View style={[styles.searchInner, wide && styles.centered]}>
              <View style={[styles.searchBox, {backgroundColor: pal.surface, borderColor: pal.divider}]}>
                <TextInput
                  testID="hq-board-search"
                  accessibilityLabel={t('Filter situation board', '搜索态势板')}
                  value={query}
                  onChangeText={setQuery}
                  placeholder={t('Filter panes, projects, or notes…', '搜索窗格、项目或交接记录…')}
                  placeholderTextColor={pal.fg3}
                  returnKeyType="search"
                  autoCapitalize="none"
                  autoCorrect={false}
                  style={[styles.searchInput, {color: pal.fg}]}
                />
                {query.length > 0 && (
                  <TouchableOpacity
                    testID="hq-board-search-clear"
                    accessibilityRole="button"
                    accessibilityLabel={t('Clear filter', '清除搜索')}
                    onPress={() => setQuery('')}
                    hitSlop={hit}
                    style={styles.clearBtn}>
                    <Text style={[styles.clearText, {color: pal.fg2}]}>{t('Clear', '清除')}</Text>
                  </TouchableOpacity>
                )}
              </View>
            </View>
          </View>
        )}

        <ScrollView
          keyboardShouldPersistTaps="handled"
          keyboardDismissMode="on-drag"
          refreshControl={
            onRefresh ? (
              <RefreshControl
                refreshing={refreshing}
                onRefresh={onRefresh}
                tintColor={pal.fg2}
              />
            ) : undefined
          }
          contentContainerStyle={[
            styles.pad,
            {paddingBottom: Math.max(24, insets.bottom + 16)},
          ]}>
          <View style={wide ? styles.centered : undefined}>
            {!hasContent && (
              <Text testID="hq-board-empty" style={[styles.sub, styles.emptyText, {color: pal.fg2}]}>
                {t('No situation board notes yet.', '态势板暂时没有记录。')}
              </Text>
            )}

            {hasContent && shownLivePanes.length > 0 && onOpenPane && (
              <ScrollView
                horizontal
                showsHorizontalScrollIndicator={false}
                testID="hq-board-live-panes"
                contentContainerStyle={styles.paneStrip}>
                {shownLivePanes.map(p => {
                  const dotColor = p.errored && p.status === 'idle' ? ERRORED_COLOR : StatusColor[p.status];
                  return (
                    <TouchableOpacity
                      key={p.paneId}
                      testID={`hq-board-pane-${p.paneId}`}
                      accessibilityRole="button"
                      accessibilityLabel={t(`Open pane ${p.paneId} ${p.label}`, `打开窗格 ${p.paneId} ${p.label}`)}
                      activeOpacity={0.65}
                      hitSlop={chipHit}
                      onPress={() => onOpenPane(p.paneId)}
                      style={[
                        styles.paneChip,
                        p.status === 'waiting'
                          ? [styles.paneChipWaiting, {backgroundColor: pal.waitingTint}]
                          : {backgroundColor: pal.surface, borderColor: pal.divider},
                      ]}>
                      <View style={[styles.paneDot, {backgroundColor: dotColor}]} />
                      <Text style={[styles.paneChipId, {color: pal.fg}]}>{p.paneId}</Text>
                      <Text style={[styles.paneChipLabel, {color: pal.fg2}]} numberOfLines={1}>
                        {p.label}
                      </Text>
                    </TouchableOpacity>
                  );
                })}
              </ScrollView>
            )}

            {searching && !showAsk && shownOutline.length === 0 && shownLivePanes.length === 0 && (
              <Text testID="hq-board-no-matches" style={[styles.sub, styles.emptyText, {color: pal.fg2}]}>
                {t('No matching board entries.', '没有找到匹配的态势板内容。')}
              </Text>
            )}

            {showAsk && ask && (
              <View testID="hq-board-ask" style={[styles.ask, styles.askBorder]}>
                <Text style={[styles.askHead, {color: StatusColor.waiting}]} numberOfLines={1}>
                  {ask.title.replace(/^#+\s*/, '').toUpperCase()}
                </Text>
                {items.length === 0 ? (
                  <MarkdownView
                    source={ask.body}
                    colors={mdColors}
                    fontSize={14}
                    lang={zh ? 'zh' : 'en'}
                    selectable
                    calmEmphasis
                    foldRows
                    clampProse
                    openFile={openFile}
                    openPreview={openPreview}
                  />
                ) : (
                  shownAskItems.map((item, i) => (
                    <View key={item.n + ':' + i}>
                      {(i === 0 || shownAskItems[i - 1].group !== item.group) && item.group !== '' && (
                        <Text style={[styles.askGroup, {color: pal.fg2}]}>{item.group.replace(/`/g, '')}</Text>
                      )}
                      <TouchableOpacity
                        testID={`hq-board-ask-${item.n}`}
                        accessibilityLabel={t(`Item ${item.n}: tell HQ`, `第 ${item.n} 条：告诉 HQ`)}
                        activeOpacity={onTell ? 0.6 : 1}
                        onPress={() => tell(item)}
                        style={[styles.askItem, {borderTopColor: pal.divider}]}>
                        <Text style={[styles.askNum, {color: pal.fg3}]}>{item.n}</Text>
                        <View style={styles.askBody}>
                          <MarkdownView
                            source={item.text}
                            colors={mdColors}
                            fontSize={14}
                            lang={zh ? 'zh' : 'en'}
                            selectable
                            calmEmphasis
                            openFile={openFile}
                            openPreview={openPreview}
                          />
                        </View>
                        {onTell && (
                          <Text style={[styles.askGo, {color: StatusColor.waiting}]}>{t('Tell HQ ›', '告诉 HQ ›')}</Text>
                        )}
                      </TouchableOpacity>
                    </View>
                  ))
                )}
              </View>
            )}

            {shownOutline.map((sec, i) => {
              const secOpen = isOpen(sec.key);
              const n = sectionCount(sec.body) ?? (sec.children.length > 0 ? sec.children.length : null);
              const allKidsOpen =
                sec.children.length >= 2 && sec.children.every(kid => isOpen(kid.key));
              return (
                <View key={sec.key} style={[styles.sec, {borderColor: pal.divider}]}>
                  {sec.title !== '' && (
                    <TouchableOpacity
                      testID={`hq-board-section-${i}`}
                      accessibilityRole="button"
                      accessibilityState={{expanded: secOpen}}
                      accessibilityLabel={sec.title}
                      activeOpacity={0.6}
                      onPress={() => toggle(sec.key)}
                      style={styles.secHead}>
                      <Text style={[styles.secTitle, {color: pal.fg}]} numberOfLines={secOpen ? undefined : 2}>
                        {sec.title}
                      </Text>
                      {n == null ? null : (
                        <View style={[styles.countBox, {borderColor: pal.divider, backgroundColor: pal.surface}]}>
                          <Text style={[styles.count, {color: pal.fg2}]}>{n}</Text>
                        </View>
                      )}
                      <DisclosureChevron open={secOpen} color={pal.fg2} />
                    </TouchableOpacity>
                  )}
                  {(secOpen || sec.title === '') && (
                    <View style={sec.title === '' ? undefined : styles.secBody}>
                      {sec.body !== '' && (
                        <MarkdownView
                          source={sec.body}
                          colors={mdColors}
                          fontSize={14}
                          lang={zh ? 'zh' : 'en'}
                          selectable
                          calmEmphasis
                          foldRows
                          clampProse
                          openFile={openFile}
                          openPreview={openPreview}
                          onOpenPane={onOpenPane}
                          livePaneIds={livePaneIds}
                        />
                      )}
                      {sec.children.length >= 2 && !searching && (
                        <View style={styles.bulkRow}>
                          <TouchableOpacity
                            testID={`hq-board-expand-all-${i}`}
                            accessibilityRole="button"
                            accessibilityLabel={
                              allKidsOpen
                                ? t('Collapse all entries', '全部收起')
                                : t('Expand all entries', '展开全部')
                            }
                            activeOpacity={0.6}
                            onPress={() => toggleChildren(sec.children, allKidsOpen)}
                            hitSlop={hit}
                            style={styles.bulkBtn}>
                            <Text style={[styles.bulkText, {color: mdColors.link}]}>
                              {allKidsOpen ? t('Collapse all', '全部收起') : t('Expand all', '展开全部')}
                            </Text>
                          </TouchableOpacity>
                        </View>
                      )}
                      {sec.children.map((kid, k) => {
                        const kidOpen = isOpen(kid.key);
                        const kidCount = sectionCount(kid.body);
                        return (
                          <View key={kid.key} style={[styles.kid, {borderTopColor: pal.divider}]}>
                            <TouchableOpacity
                              testID={`hq-board-entry-${i}-${k}`}
                              accessibilityRole="button"
                              accessibilityState={{expanded: kidOpen}}
                              accessibilityLabel={kid.title}
                              activeOpacity={0.6}
                              onPress={() => toggle(kid.key)}
                              style={styles.kidHead}>
                              <Text
                                style={[styles.kidTitle, {color: pal.fg}]}
                                numberOfLines={kidOpen ? undefined : 2}>
                                {kid.title}
                              </Text>
                              {kidCount == null ? null : (
                                <View style={[styles.countBox, {borderColor: pal.divider, backgroundColor: pal.surface}]}>
                                  <Text style={[styles.count, {color: pal.fg2}]}>{kidCount}</Text>
                                </View>
                              )}
                              <DisclosureChevron open={kidOpen} color={pal.fg2} />
                            </TouchableOpacity>
                            {kidOpen && (
                              <View style={styles.kidBody}>
                                <MarkdownView
                                  source={kid.body}
                                  colors={mdColors}
                                  fontSize={14}
                                  lang={zh ? 'zh' : 'en'}
                                  selectable
                                  calmEmphasis
                                  foldRows
                                  openFile={openFile}
                                  openPreview={openPreview}
                                  onOpenPane={onOpenPane}
                                  livePaneIds={livePaneIds}
                                />
                              </View>
                            )}
                          </View>
                        );
                      })}
                    </View>
                  )}
                </View>
              );
            })}
          </View>
        </ScrollView>
      </View>
    </Modal>
  );
}

export {parseBoardSections};

const styles = StyleSheet.create({
  centered: {width: '100%', maxWidth: READING_WIDTH, alignSelf: 'center'},
  emptyText: {textAlign: 'center', paddingVertical: 32},
  askBorder: {borderColor: 'rgba(239,68,68,0.3)'},
  askGroup: {fontSize: 11.5, fontWeight: '700', paddingTop: 10, paddingBottom: 4},
  askItem: {flexDirection: 'row', alignItems: 'flex-start', gap: 8, paddingVertical: 8, borderTopWidth: StyleSheet.hairlineWidth, minHeight: 44},
  askNum: {fontSize: 12.5, fontVariant: ['tabular-nums'], width: 20, textAlign: 'right', paddingTop: 2},
  askBody: {flex: 1, minWidth: 0},
  askGo: {fontSize: 12, fontWeight: '600', paddingTop: 2},
  ask: {borderWidth: 1, borderRadius: 11, backgroundColor: 'rgba(239,68,68,0.07)',
    paddingHorizontal: 11, paddingTop: 9, paddingBottom: 4, marginBottom: 12, gap: 4},
  askHead: {fontSize: 10.5, fontWeight: '700', letterSpacing: 0.6},
  root: {flex: 1},
  head: {
    flexDirection: 'row',
    alignItems: 'center',
    paddingHorizontal: 14,
    paddingVertical: 12,
    borderBottomWidth: StyleSheet.hairlineWidth,
  },
  mid: {flex: 1},
  title: {fontSize: 17, fontWeight: '700'},
  sub: {fontSize: 11.5, marginTop: 2},
  close: {borderWidth: StyleSheet.hairlineWidth, borderRadius: 8, paddingHorizontal: 12, paddingVertical: 6},
  closeText: {fontSize: 13, fontWeight: '600'},
  searchWrap: {
    paddingHorizontal: 14,
    paddingVertical: 8,
    borderBottomWidth: StyleSheet.hairlineWidth,
  },
  searchInner: {width: '100%'},
  searchBox: {
    flexDirection: 'row',
    alignItems: 'center',
    borderWidth: StyleSheet.hairlineWidth,
    borderRadius: 9,
    paddingHorizontal: 10,
    minHeight: 38,
    gap: 8,
  },
  searchInput: {flex: 1, fontSize: 14, paddingVertical: 6},
  clearBtn: {paddingHorizontal: 4, paddingVertical: 4},
  clearText: {fontSize: 12.5, fontWeight: '600'},
  paneStrip: {gap: 8, paddingBottom: 12},
  paneChip: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 6,
    paddingHorizontal: 10,
    paddingVertical: 7,
    minHeight: 36,
    borderRadius: 9,
    borderWidth: StyleSheet.hairlineWidth,
    maxWidth: 190,
  },
  paneChipWaiting: {borderColor: 'rgba(239,68,68,0.35)'},
  paneDot: {width: 7, height: 7, borderRadius: 4},
  paneChipId: {fontSize: 12, fontWeight: '700', fontVariant: ['tabular-nums']},
  paneChipLabel: {fontSize: 12, flexShrink: 1},
  pad: {paddingHorizontal: 14, paddingVertical: 10},
  sec: {borderTopWidth: StyleSheet.hairlineWidth, paddingTop: 2},
  secHead: {flexDirection: 'row', alignItems: 'center', minHeight: 52, paddingVertical: 12, gap: 10},
  secTitle: {flex: 1, minWidth: 0, fontSize: 16, fontWeight: '700', lineHeight: 22},
  count: {fontSize: 10.5, fontVariant: ['tabular-nums']},
  countBox: {
    minWidth: 24,
    alignItems: 'center',
    paddingHorizontal: 5,
    paddingVertical: 1,
    borderRadius: 8,
    borderWidth: StyleSheet.hairlineWidth,
    marginTop: 1,
  },
  secBody: {paddingBottom: 10},
  bulkRow: {flexDirection: 'row', justifyContent: 'flex-end', paddingBottom: 4},
  bulkBtn: {paddingVertical: 4, paddingHorizontal: 4},
  bulkText: {fontSize: 12, fontWeight: '600'},
  kid: {borderTopWidth: StyleSheet.hairlineWidth, marginLeft: 12},
  kidHead: {flexDirection: 'row', alignItems: 'center', minHeight: 48, paddingVertical: 12, gap: 10},
  kidTitle: {flex: 1, minWidth: 0, fontSize: 14, fontWeight: '600', lineHeight: 20},
  kidBody: {paddingBottom: 8},
});
