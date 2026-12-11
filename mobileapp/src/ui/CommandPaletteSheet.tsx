import React, {useEffect, useMemo, useState} from 'react';
import {
  Alert,
  Modal,
  Platform,
  ScrollView,
  StyleSheet,
  Text,
  TextInput,
  TouchableOpacity,
  View,
} from 'react-native';
import type {PaneCommand, PaneCommandCatalog, PaneSkill} from '../api/client';
import type {Lang} from '../i18n';
import {useModalEscape} from '../keys/useModalEscape';
import {DisclosureChevron} from './DisclosureChevron';
import {MODAL_ORIENTATIONS} from './modalOrientations';
import {MONO_FONT, Palette} from './theme';

const COLLAPSED_DESC_LINES = 3;

// Estimate display width (CJK/wide glyphs count as 2) so multi-line skill or
// custom-command descriptions consistently expose an inline expand toggle.
function needsDescriptionToggle(text: string): boolean {
  if (!text) return false;
  if (text.includes('\n')) return true;
  let weight = 0;
  for (let i = 0; i < text.length; i++) {
    weight += text.charCodeAt(i) > 0x2e7f ? 2 : 1;
    if (weight > 110) return true;
  }
  return false;
}

const CUSTOM_SLASH_RE = /^(\/[A-Za-z0-9][A-Za-z0-9._:-]*)(?:\s+(.+))?$/;

function parseCustomSlash(raw: string): {slash: string; args: string; full: string} | null {
  const trimmed = raw.trim();
  if (!trimmed.startsWith('/') || /[\r\n]/.test(trimmed)) return null;
  const m = CUSTOM_SLASH_RE.exec(trimmed);
  if (!m) return null;
  const slash = m[1];
  const args = (m[2] ?? '').trim();
  return {slash, args, full: args ? `${slash} ${args}` : slash};
}

export function CommandPaletteSheet({
  visible,
  initialTab = 'commands',
  initialQuery = '',
  catalog,
  loading,
  error,
  onRetry,
  pal,
  lang,
  onClose,
  onSelectCommand,
  onSelectSkill,
}: {
  visible: boolean;
  initialTab?: 'commands' | 'skills';
  initialQuery?: string;
  catalog: PaneCommandCatalog | null;
  loading: boolean;
  error?: string | null;
  onRetry?: () => void;
  pal: Palette;
  lang: Lang;
  onClose: () => void;
  onSelectCommand: (cmd: PaneCommand) => void;
  onSelectSkill: (skill: PaneSkill, prefix: string) => void;
}) {
  const zh = lang === 'zh';
  const [tab, setTab] = useState<'commands' | 'skills'>(initialTab);
  const [query, setQuery] = useState(initialQuery);
  const [expandedIds, setExpandedIds] = useState<Record<string, boolean>>({});

  useEffect(() => {
    if (visible) {
      setTab(initialTab);
      setQuery(initialQuery);
      setExpandedIds({});
    }
  }, [visible, initialTab, initialQuery]);

  const toggleExpanded = (key: string) => {
    setExpandedIds(prev => ({...prev, [key]: !prev[key]}));
  };

  useModalEscape(visible, onClose);

  const q = query.trim().toLowerCase();
  const customSlash = useMemo(() => {
    const parsed = parseCustomSlash(query);
    if (!parsed) return null;
    const exactMatch = (catalog?.commands ?? []).some(
      c => c.slash.toLowerCase() === parsed.full.toLowerCase(),
    );
    return exactMatch ? null : parsed;
  }, [catalog, query]);
  const commands = useMemo(() => {
    const all = catalog?.commands ?? [];
    if (!q) return all;
    const token = q.split(/\s+/)[0];
    return all.filter(c => {
      const hay = `${c.slash} ${c.title} ${c.title_zh ?? ''} ${c.description} ${c.description_zh ?? ''}`.toLowerCase();
      return hay.includes(q) || (token.startsWith('/') && c.slash.toLowerCase().includes(token));
    });
  }, [catalog, q]);

  const skills = useMemo(() => {
    const all = catalog?.skills ?? [];
    if (!q) return all;
    return all.filter(s => `${s.slug} ${s.name} ${s.description}`.toLowerCase().includes(q));
  }, [catalog, q]);

  const prefix = catalog?.skill_prefix || '/';

  const handlePressCommand = (cmd: PaneCommand) => {
    if (cmd.requires_confirm) {
      const desc = zh ? (cmd.description_zh || cmd.description) : cmd.description;
      Alert.alert(
        zh ? `确认执行 ${cmd.slash}` : `Run ${cmd.slash}?`,
        desc,
        [
          {text: zh ? '取消' : 'Cancel', style: 'cancel'},
          {
            text: zh ? `执行 ${cmd.slash}` : `Run ${cmd.slash}`,
            style: 'destructive',
            onPress: () => {
              onClose();
              onSelectCommand(cmd);
            },
          },
        ],
      );
      return;
    }
    onClose();
    onSelectCommand(cmd);
  };

  return (
    <Modal
      visible={visible}
      transparent
      animationType="slide"
      supportedOrientations={MODAL_ORIENTATIONS}
      onRequestClose={onClose}>
      <View style={styles.backdrop}>
        <TouchableOpacity
          style={styles.dismissArea}
          activeOpacity={1}
          accessibilityLabel={zh ? '关闭面板' : 'Close palette'}
          onPress={onClose}
        />
        <View style={[styles.sheet, {backgroundColor: pal.surface, borderColor: pal.divider}]}>
          <View style={styles.header}>
            <Text style={[styles.title, {color: pal.fg}]}>
              {zh ? '命令与技能' : 'Commands & Skills'}
            </Text>
            <TouchableOpacity
              testID="command-palette-close"
              onPress={onClose}
              style={styles.closeBtn}
              accessibilityRole="button"
              accessibilityLabel={zh ? '关闭' : 'Close'}>
              <Text style={[styles.closeText, {color: pal.fg2}]}>{zh ? '关闭' : 'Close'}</Text>
            </TouchableOpacity>
          </View>

          <TextInput
            testID="command-palette-search"
            value={query}
            onChangeText={setQuery}
            placeholder={zh ? '搜索命令或技能…' : 'Filter commands or skills…'}
            placeholderTextColor={pal.fg3}
            autoCapitalize="none"
            autoCorrect={false}
            style={[styles.search, {backgroundColor: pal.bg, borderColor: pal.divider, color: pal.fg}]}
          />

          <View style={styles.tabs}>
            <TouchableOpacity
              testID="command-palette-tab-commands"
              accessibilityRole="tab"
              accessibilityState={{selected: tab === 'commands'}}
              onPress={() => setTab('commands')}
              style={[
                styles.tab,
                {borderColor: pal.divider, backgroundColor: tab === 'commands' ? pal.bg : 'transparent'},
              ]}>
              <Text style={[styles.tabText, {color: tab === 'commands' ? pal.fg : pal.fg2}]}>
                {zh ? `命令 (${catalog?.commands?.length ?? 0})` : `Commands (${catalog?.commands?.length ?? 0})`}
              </Text>
            </TouchableOpacity>
            <TouchableOpacity
              testID="command-palette-tab-skills"
              accessibilityRole="tab"
              accessibilityState={{selected: tab === 'skills'}}
              onPress={() => setTab('skills')}
              style={[
                styles.tab,
                {borderColor: pal.divider, backgroundColor: tab === 'skills' ? pal.bg : 'transparent'},
              ]}>
              <Text style={[styles.tabText, {color: tab === 'skills' ? pal.fg : pal.fg2}]}>
                {zh ? `技能 (${catalog?.skills?.length ?? 0})` : `Skills (${catalog?.skills?.length ?? 0})`}
              </Text>
            </TouchableOpacity>
          </View>

          <ScrollView style={styles.list} keyboardShouldPersistTaps="handled">
            {!!error && !loading && (
              <View
                testID="command-palette-error"
                style={[styles.errorCard, {backgroundColor: pal.bg, borderColor: pal.divider}]}>
                <Text style={[styles.errorText, {color: pal.fg2}]}>{error}</Text>
                {onRetry && (
                  <TouchableOpacity
                    testID="command-palette-retry"
                    accessibilityRole="button"
                    onPress={onRetry}
                    style={[styles.retryBtn, {borderColor: pal.divider, backgroundColor: pal.surface}]}>
                    <Text style={[styles.retryText, {color: pal.fg}]}>{zh ? '重试' : 'Retry'}</Text>
                  </TouchableOpacity>
                )}
              </View>
            )}
            {loading && !catalog ? (
              <Text style={[styles.empty, {color: pal.fg3}]}>{zh ? '加载中…' : 'Loading…'}</Text>
            ) : tab === 'commands' ? (
              commands.length === 0 && !customSlash ? (
                error ? null : (
                  <Text style={[styles.empty, {color: pal.fg3}]}>
                    {zh ? '没有匹配的命令（可输入 /命令 直接发送）' : 'No matching commands (type /command to run directly)'}
                  </Text>
                )
              ) : (
                <>
                  {customSlash && (
                    <View style={[styles.item, {backgroundColor: pal.bg, borderColor: pal.divider}]}>
                      <TouchableOpacity
                        testID="command-item-custom-run"
                        onPress={() =>
                          handlePressCommand({
                            id: `custom.${customSlash.slash}`,
                            kind: 'command',
                            slash: customSlash.slash,
                            arguments: customSlash.args || undefined,
                            title: customSlash.full,
                            description: zh ? '直接作为终端命令执行' : 'Run directly as a slash command',
                            source: 'user',
                          })
                        }
                        style={styles.itemBody}>
                        <View style={styles.itemHead}>
                          <Text style={[styles.slug, {color: pal.fg}]}>{customSlash.full}</Text>
                          <Text style={[styles.badge, {color: pal.fg3, borderColor: pal.divider}]}>
                            {zh ? '直接执行' : 'Run'}
                          </Text>
                        </View>
                        <Text style={[styles.desc, {color: pal.fg3}]} numberOfLines={2}>
                          {zh ? `直接发送「${customSlash.full}」到当前会话` : `Run "${customSlash.full}" in this session`}
                        </Text>
                      </TouchableOpacity>
                    </View>
                  )}
                  {commands.map(cmd => {
                  const cmdKey = cmd.action || cmd.slash.replace(/^\//, '');
                  const desc = zh ? (cmd.description_zh || cmd.description) : cmd.description;
                  const expandable = needsDescriptionToggle(desc);
                  const isExpanded = !!expandedIds[`cmd:${cmd.id}`];
                  return (
                    <View
                      key={cmd.id}
                      style={[styles.item, {backgroundColor: pal.bg, borderColor: pal.divider}]}>
                      <TouchableOpacity
                        testID={`command-item-${cmdKey}`}
                        onPress={() => handlePressCommand(cmd)}
                        style={styles.itemBody}>
                        <View style={styles.itemHead}>
                          <Text
                            style={[
                              styles.slug,
                              {color: cmd.requires_confirm ? '#EF4444' : pal.fg},
                            ]}>
                            {cmd.slash}
                          </Text>
                          <Text style={[styles.itemTitle, {color: pal.fg2}]} numberOfLines={1}>
                            {zh ? (cmd.title_zh || cmd.title) : cmd.title}
                          </Text>
                          {cmd.interactive_tui ? (
                            <Text style={[styles.badge, {color: pal.fg3, borderColor: pal.divider}]}>TUI</Text>
                          ) : cmd.source === 'project' ? (
                            <Text style={[styles.badge, {color: pal.fg3, borderColor: pal.divider}]}>
                              {zh ? '项目' : 'Project'}
                            </Text>
                          ) : null}
                        </View>
                        {!!desc && (
                          <Text
                            testID={`command-desc-${cmdKey}`}
                            style={[styles.desc, {color: pal.fg3}]}
                            numberOfLines={isExpanded ? undefined : COLLAPSED_DESC_LINES}>
                            {desc}
                          </Text>
                        )}
                      </TouchableOpacity>
                      {expandable && (
                        <TouchableOpacity
                          testID={`command-expand-${cmdKey}`}
                          onPress={() => toggleExpanded(`cmd:${cmd.id}`)}
                          hitSlop={{top: 6, bottom: 6, left: 10, right: 10}}
                          accessibilityRole="button"
                          accessibilityState={{expanded: isExpanded}}
                          style={[styles.expandBtn, {borderTopColor: pal.divider}]}>
                          <Text style={[styles.expandText, {color: pal.fg2}]}>
                            {isExpanded ? (zh ? '收起' : 'Show less') : (zh ? '展开全部' : 'Show more')}
                          </Text>
                          <DisclosureChevron open={isExpanded} prose color={pal.fg2} />
                        </TouchableOpacity>
                      )}
                    </View>
                  );
                  })}
                </>
              )
            ) : skills.length === 0 ? (
              error ? null : (
                <Text style={[styles.empty, {color: pal.fg3}]}>
                  {zh ? '未发现匹配的技能' : 'No matching skills'}
                </Text>
              )
            ) : (
              skills.map(sk => {
                const expandable = needsDescriptionToggle(sk.description);
                const isExpanded = !!expandedIds[`skill:${sk.slug}`];
                return (
                  <View
                    key={sk.slug}
                    style={[styles.item, {backgroundColor: pal.bg, borderColor: pal.divider}]}>
                    <TouchableOpacity
                      testID={`skill-item-${sk.slug}`}
                      onPress={() => {
                        onClose();
                        onSelectSkill(sk, prefix);
                      }}
                      style={styles.itemBody}>
                      <View style={styles.itemHead}>
                        <Text style={[styles.slug, {color: pal.fg}]}>{`${prefix}${sk.slug}`}</Text>
                        <Text style={[styles.badge, {color: pal.fg3, borderColor: pal.divider}]}>
                          {sk.source === 'project' ? (zh ? '项目' : 'Project') : (zh ? '用户' : 'User')}
                        </Text>
                      </View>
                      {!!sk.description && (
                        <Text
                          testID={`skill-desc-${sk.slug}`}
                          style={[styles.desc, {color: pal.fg3}]}
                          numberOfLines={isExpanded ? undefined : COLLAPSED_DESC_LINES}>
                          {sk.description}
                        </Text>
                      )}
                    </TouchableOpacity>
                    {expandable && (
                      <TouchableOpacity
                        testID={`skill-expand-${sk.slug}`}
                        onPress={() => toggleExpanded(`skill:${sk.slug}`)}
                        hitSlop={{top: 6, bottom: 6, left: 10, right: 10}}
                        accessibilityRole="button"
                        accessibilityState={{expanded: isExpanded}}
                        style={[styles.expandBtn, {borderTopColor: pal.divider}]}>
                        <Text style={[styles.expandText, {color: pal.fg2}]}>
                          {isExpanded ? (zh ? '收起' : 'Show less') : (zh ? '展开全部' : 'Show more')}
                        </Text>
                        <DisclosureChevron open={isExpanded} prose color={pal.fg2} />
                      </TouchableOpacity>
                    )}
                  </View>
                );
              })
            )}
          </ScrollView>
        </View>
      </View>
    </Modal>
  );
}

const styles = StyleSheet.create({
  backdrop: {
    flex: 1,
    backgroundColor: 'rgba(0,0,0,0.45)',
    justifyContent: 'flex-end',
  },
  dismissArea: {flex: 1},
  sheet: {
    borderTopLeftRadius: 18,
    borderTopRightRadius: 18,
    borderWidth: StyleSheet.hairlineWidth,
    paddingHorizontal: 16,
    paddingTop: 14,
    paddingBottom: Platform.OS === 'ios' ? 28 : 18,
    maxHeight: '86%',
  },
  header: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    marginBottom: 10,
  },
  title: {fontSize: 16, fontWeight: '700'},
  closeBtn: {paddingHorizontal: 8, paddingVertical: 6},
  closeText: {fontSize: 14, fontWeight: '500'},
  search: {
    borderWidth: StyleSheet.hairlineWidth,
    borderRadius: 10,
    paddingHorizontal: 12,
    paddingVertical: 9,
    fontSize: 14,
    marginBottom: 10,
  },
  tabs: {flexDirection: 'row', gap: 8, marginBottom: 10},
  tab: {
    flex: 1,
    minHeight: 38,
    borderRadius: 9,
    borderWidth: StyleSheet.hairlineWidth,
    alignItems: 'center',
    justifyContent: 'center',
    paddingHorizontal: 8,
  },
  tabText: {fontSize: 13, fontWeight: '600'},
  list: {flexShrink: 1},
  errorCard: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: 10,
    borderWidth: StyleSheet.hairlineWidth,
    borderRadius: 10,
    paddingHorizontal: 12,
    paddingVertical: 10,
    marginBottom: 10,
  },
  errorText: {flex: 1, fontSize: 12, lineHeight: 17},
  retryBtn: {
    minHeight: 32,
    paddingHorizontal: 12,
    borderRadius: 8,
    borderWidth: StyleSheet.hairlineWidth,
    alignItems: 'center',
    justifyContent: 'center',
  },
  retryText: {fontSize: 12, fontWeight: '600'},
  empty: {textAlign: 'center', paddingVertical: 24, fontSize: 13},
  item: {
    borderRadius: 10,
    borderWidth: StyleSheet.hairlineWidth,
    marginBottom: 8,
    overflow: 'hidden',
  },
  itemBody: {
    paddingHorizontal: 12,
    paddingVertical: 10,
    gap: 4,
  },
  itemHead: {flexDirection: 'row', alignItems: 'center', gap: 8},
  slug: {fontFamily: MONO_FONT, fontSize: 13, fontWeight: '700'},
  itemTitle: {flex: 1, fontSize: 13},
  badge: {
    fontSize: 10,
    paddingHorizontal: 6,
    paddingVertical: 1,
    borderRadius: 999,
    borderWidth: StyleSheet.hairlineWidth,
    overflow: 'hidden',
  },
  desc: {fontSize: 12, lineHeight: 17},
  expandBtn: {
    borderTopWidth: StyleSheet.hairlineWidth,
    paddingHorizontal: 12,
    paddingVertical: 7,
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'flex-end',
    gap: 4,
  },
  expandText: {fontSize: 12, fontWeight: '500'},
});
