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
import {MODAL_ORIENTATIONS} from './modalOrientations';
import {MONO_FONT, Palette} from './theme';

export function CommandPaletteSheet({
  visible,
  initialTab = 'commands',
  catalog,
  loading,
  pal,
  lang,
  onClose,
  onSelectCommand,
  onSelectSkill,
}: {
  visible: boolean;
  initialTab?: 'commands' | 'skills';
  catalog: PaneCommandCatalog | null;
  loading: boolean;
  pal: Palette;
  lang: Lang;
  onClose: () => void;
  onSelectCommand: (cmd: PaneCommand) => void;
  onSelectSkill: (skill: PaneSkill, prefix: string) => void;
}) {
  const zh = lang === 'zh';
  const [tab, setTab] = useState<'commands' | 'skills'>(initialTab);
  const [query, setQuery] = useState('');

  useEffect(() => {
    if (visible) {
      setTab(initialTab);
      setQuery('');
    }
  }, [visible, initialTab]);

  useModalEscape(visible, onClose);

  const q = query.trim().toLowerCase();
  const commands = useMemo(() => {
    const all = catalog?.commands ?? [];
    if (!q) return all;
    return all.filter(c =>
      `${c.slash} ${c.title} ${c.title_zh ?? ''} ${c.description} ${c.description_zh ?? ''}`
        .toLowerCase()
        .includes(q),
    );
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
            {loading && !catalog ? (
              <Text style={[styles.empty, {color: pal.fg3}]}>{zh ? '加载中…' : 'Loading…'}</Text>
            ) : tab === 'commands' ? (
              commands.length === 0 ? (
                <Text style={[styles.empty, {color: pal.fg3}]}>
                  {zh ? '没有匹配的命令' : 'No matching commands'}
                </Text>
              ) : (
                commands.map(cmd => (
                  <TouchableOpacity
                    key={cmd.id}
                    testID={`command-item-${cmd.action || cmd.slash.replace(/^\//, '')}`}
                    onPress={() => handlePressCommand(cmd)}
                    style={[styles.item, {backgroundColor: pal.bg, borderColor: pal.divider}]}>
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
                    {!!(zh ? (cmd.description_zh || cmd.description) : cmd.description) && (
                      <Text style={[styles.desc, {color: pal.fg3}]} numberOfLines={2}>
                        {zh ? (cmd.description_zh || cmd.description) : cmd.description}
                      </Text>
                    )}
                  </TouchableOpacity>
                ))
              )
            ) : skills.length === 0 ? (
              <Text style={[styles.empty, {color: pal.fg3}]}>
                {zh ? '未发现匹配的技能' : 'No matching skills'}
              </Text>
            ) : (
              skills.map(sk => (
                <TouchableOpacity
                  key={sk.slug}
                  testID={`skill-item-${sk.slug}`}
                  onPress={() => {
                    onClose();
                    onSelectSkill(sk, prefix);
                  }}
                  style={[styles.item, {backgroundColor: pal.bg, borderColor: pal.divider}]}>
                  <View style={styles.itemHead}>
                    <Text style={[styles.slug, {color: pal.fg}]}>{`${prefix}${sk.slug}`}</Text>
                    <Text style={[styles.badge, {color: pal.fg3, borderColor: pal.divider}]}>
                      {sk.source === 'project' ? (zh ? '项目' : 'Project') : (zh ? '用户' : 'User')}
                    </Text>
                  </View>
                  {!!sk.description && (
                    <Text style={[styles.desc, {color: pal.fg3}]} numberOfLines={2}>
                      {sk.description}
                    </Text>
                  )}
                </TouchableOpacity>
              ))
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
    maxHeight: '78%',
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
  list: {maxHeight: 380},
  empty: {textAlign: 'center', paddingVertical: 24, fontSize: 13},
  item: {
    borderRadius: 10,
    borderWidth: StyleSheet.hairlineWidth,
    paddingHorizontal: 12,
    paddingVertical: 10,
    marginBottom: 8,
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
});
