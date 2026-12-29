import React, {useState} from 'react';
import {Pressable, ScrollView, StyleSheet, Text, TextInput, useWindowDimensions, View} from 'react-native';
import {ContentColumn} from '../ui/ContentColumn';
import {SearchIcon} from '../ui/Icons';
import {CloseIcon} from '../ui/OnboardingIcons';
import {IconName, SIcon} from '../ui/SettingsIcons';
import {SettingsGroup} from '../ui/SettingsRow';
import {Palette} from '../ui/theme';

const categories = {
  connection: ['server', 'Connection', '连接', 'status offline online 状态 离线 在线'],
  servers: ['swap', 'My servers', '我的服务器', 'switch server 切换 换一台服务器'],
  appearance: ['palette', 'Appearance', '外观', 'theme color scheme dark light system 主题 配色模式 深色 浅色 跟随系统'],
  terminal: ['terminal', 'Terminal', '终端', 'default mode chat send on return enter keyboard 默认模式 对话 回车发送 键盘'],
  notifications: ['bell', 'Notifications', '通知', 'push alerts turn completion input requests 推送 提醒 待处理 本轮结束'],
  general: ['globe', 'General', '通用', 'language english chinese 语言 中文 英文'],
  backup: ['copy', 'Backup and migration', '备份与迁移', 'local copy export HQ 本地副本 导出副本'],
  about: ['info', 'About & diagnostics', '关于与诊断', "version what's new record logs 版本 更新内容 诊断记录 日志"],
} as const satisfies Record<string, readonly [IconName, string, string, string]>;

export type Category = keyof typeof categories;
type Section = React.ReactElement<React.ComponentProps<typeof SettingsGroup>>;

function matches(child: React.ReactNode, query: string): boolean {
  if (!React.isValidElement<{label?: string}>(child)) return false;
  const label = child.props.label;
  return typeof label === 'string' && label.toLowerCase().includes(query);
}

export function SettingsLayout({children, pal, zh, guest}: {
  children: React.ReactNode; pal: Palette; zh: boolean; guest: boolean;
}) {
  const {fontScale, width: windowWidth} = useWindowDimensions();
  const [width, setWidth] = useState(windowWidth);
  const [query, setQuery] = useState('');
  const [active, setActive] = useState<Category>('connection');
  const wide = width >= 720 && fontScale <= 1.4;
  const term = query.trim().toLowerCase();
  const ordered: Section[] = [];
  const groups = new Map<Category, Section[]>();
  React.Children.forEach(children, child => {
    if (!React.isValidElement<Section['props']>(child) || child.type !== SettingsGroup) return;
    const key = child.props.category;
    if (!key) return;
    ordered.push(child);
    const items = groups.get(key) ?? [];
    items.push(child);
    groups.set(key, items);
  });
  const visible = Array.from(groups.keys()).filter(key => {
    if (!term) return true;
    const terms = categories[key].slice(1).join(' ') + (key === 'connection' && !guest ? ' route sharing pairing 线路 分享 配对' : '');
    return term.split(/\s+/).every(word => terms.toLowerCase().includes(word) || groups.get(key)?.some(({props}) =>
      props.title?.toLowerCase().includes(word) || React.Children.toArray(props.children).some(row => matches(row, word))));
  });
  const selected = visible.includes(active) ? active : visible[0];
  // Preserve the compact screen order, including the separate removal card at the bottom.
  const sections = wide && selected ? groups.get(selected) : ordered.filter(section =>
    section.props.category && visible.includes(section.props.category));
  const search = (
    <View style={[styles.search, {backgroundColor: pal.surface, borderColor: pal.divider}]}>
      <SearchIcon size={18} color={pal.fg2} />
      <TextInput value={query} onChangeText={setQuery} style={[styles.field, {color: pal.fg}]}
        testID="settings-search" placeholder={zh ? '搜索设置' : 'Search settings'}
        accessibilityLabel={zh ? '搜索设置' : 'Search settings'} placeholderTextColor={pal.fg2}
        autoCapitalize="none" autoCorrect={false} returnKeyType="search" />
      {!!query && <Pressable accessibilityRole="button" accessibilityLabel={zh ? '清除搜索' : 'Clear search'}
        style={styles.clear} onPress={() => setQuery('')}><CloseIcon color={pal.fg2} /></Pressable>}
    </View>
  );
  const details = (
    <ScrollView key={wide ? selected : 'compact'} keyboardShouldPersistTaps="handled"
      keyboardDismissMode="on-drag" style={styles.fill} contentContainerStyle={styles.detail}>
      <ContentColumn max={wide ? 720 : 600}>
        {!selected && <View style={styles.empty}>
          <SearchIcon size={32} color={pal.fg2} />
          <Text accessibilityLiveRegion="polite" style={[styles.heading, {color: pal.fg}]}>{zh ? '找不到相关设置' : 'No matching settings'}</Text>
          <Pressable accessibilityRole="button" style={styles.reset} onPress={() => setQuery('')}>
            <Text style={{color: pal.accentInk}}>{zh ? '显示全部设置' : 'Show all settings'}</Text>
          </Pressable>
        </View>}
        {sections?.map(section =>
          <React.Fragment key={section.props.category + '-' + ordered.indexOf(section)}>{section}</React.Fragment>)}
      </ContentColumn>
    </ScrollView>
  );
  return (
    <View style={[styles.fill, wide && styles.split]} onLayout={event => setWidth(event.nativeEvent.layout.width)}
      testID="settings-layout">
      {wide ? <View style={[styles.sidebar, {borderRightColor: pal.divider}]} testID="settings-sidebar">
        {search}
        <ScrollView keyboardShouldPersistTaps="handled" contentContainerStyle={styles.nav}>
          {visible.map(key => {
            const chosen = key === selected;
            const [icon, en, cn] = categories[key];
            return <Pressable key={key} testID={'settings-category-' + key} accessibilityRole="tab"
              accessibilityState={{selected: chosen}} onPress={() => {setActive(key); setQuery('');}}
              style={({pressed}) => [styles.item, {backgroundColor: pressed || chosen ? pal.rowSelected : 'transparent'}]}>
              <SIcon name={icon} size={20} color={chosen ? pal.accentInk : pal.fg2} />
              <Text style={[styles.label, {color: chosen ? pal.accentInk : pal.fg}, chosen && styles.selected]}>{zh ? cn : en}</Text>
            </Pressable>;
          })}
        </ScrollView>
      </View> : <ContentColumn>{search}</ContentColumn>}
      {details}
    </View>
  );
}

const styles = StyleSheet.create({
  fill: {flex: 1, minWidth: 0},
  split: {flexDirection: 'row', width: '100%', maxWidth: 1040, alignSelf: 'center'},
  sidebar: {width: '30%', minWidth: 220, maxWidth: 276, borderRightWidth: StyleSheet.hairlineWidth},
  search: {flexDirection: 'row', alignItems: 'center', gap: 8, borderRadius: 12, borderWidth: StyleSheet.hairlineWidth, paddingLeft: 12, marginHorizontal: 16, marginVertical: 8},
  field: {flex: 1, minHeight: 44, fontSize: 16, paddingVertical: 8, paddingRight: 8},
  clear: {width: 44, minHeight: 44, alignItems: 'center', justifyContent: 'center'},
  nav: {paddingHorizontal: 12, paddingVertical: 8, gap: 4},
  item: {flexDirection: 'row', gap: 12, alignItems: 'center', borderRadius: 12, minHeight: 48, padding: 12},
  label: {flex: 1, fontSize: 16},
  selected: {fontWeight: '600'},
  detail: {paddingHorizontal: 16, paddingTop: 12, paddingBottom: 28},
  empty: {alignItems: 'center', padding: 24, gap: 12},
  heading: {fontSize: 18, fontWeight: '600', textAlign: 'center'},
  reset: {justifyContent: 'center', minHeight: 44},
});
