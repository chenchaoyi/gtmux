import {RecoveryPanel} from '../ui/RecoveryPanel';
import React from 'react';
import {Linking, StyleSheet, Text, TouchableOpacity, View} from 'react-native';
import type {AgentListReadState, ConnState} from '../state/AgentsContext';
import type {Lang} from '../i18n';
import {BrandLoader} from '../ui/BrandLoader';
import {BrandMark} from '../ui/BrandMark';
import {NewSessionAction} from '../ui/NewSessionAction';
import type {Palette} from '../ui/theme';

const SOURCE = 'https://sites.prh.com/dune/read-an-excerpt';

/** Empty is a successful data state, never an interpretation of an open stream. */
export function RadarReadState({read, conn, isGuest, staleShare, filtered, lang, pal, demo, hasSessions = false, showQuote = true, onRetry, onConnections, onShowAll}: {
  read: AgentListReadState; conn: ConnState; isGuest: boolean; staleShare: boolean; filtered: boolean;
  lang: Lang; pal: Palette; demo: boolean; onRetry: () => void;
  hasSessions?: boolean; showQuote?: boolean;
  onConnections?: () => void; onShowAll: () => void;
}) {
  const t = (en: string, zh: string) => lang === 'zh' ? zh : en;
  const panel = (id: string, content: React.ReactNode) => <View testID={id} style={styles.panel}>{content}</View>;
  if (staleShare) return panel('radar-access-state', <RecoveryPanel pal={pal} icon="access"
    title={t('Shared sessions unavailable', '无法查看分享的会话')}
    body={t('Share access has expired. Ask the owner to grant access again.', '分享授权已失效，请联系所有者重新授权。')} />);
  if (!read.hasValue && (read.refreshing || (!read.error && conn !== 'offline' && conn !== 'unauthorized'))) return <View testID="radar-loading" style={styles.state}>
    <BrandLoader size={42} neutral={pal.fg3} label={t('Loading sessions…', '正在加载会话…')} labelColor={pal.fg2} />
  </View>;
  if (!read.hasValue || read.error || conn === 'offline' || conn === 'unauthorized') {
    const access = read.error === 'access' || conn === 'unauthorized';
    const timeout = read.error === 'timeout';
    const settings = !isGuest && onConnections ? {label: t('Connections', '连接设置'), onPress: onConnections} : undefined;
    const retry = {label: read.refreshing ? t('Loading…', '加载中…') : t('Try again', '重新加载'), onPress: onRetry, retry: true};
    const guidance = access
      ? isGuest ? t('Ask the owner to restore access.', '请联系所有者恢复访问。')
        : t('Check the selected server and pair this device again if needed.', '请检查当前服务器，必要时重新配对此设备。')
      : timeout ? t('The server took too long to respond. Retry to refresh the session list.', '服务器响应较慢，请重试以刷新会话列表。')
      : conn === 'offline' ? t('Check your network and make sure the server is online.', '请检查网络，并确认服务器在线。')
      : t('Retry to refresh the list. If this continues, check the server connection.', '请重新加载列表。若仍无法加载，请检查服务器连接。');
    return panel('radar-read-failed', <RecoveryPanel pal={pal} icon={access ? 'access' : timeout ? 'time' : conn === 'offline' ? 'connection' : 'sessions'}
      title={access ? t('Access is unavailable', '暂时无法访问') : timeout ? t('Loading timed out', '加载超时') : t('Could not load sessions', '暂时无法加载会话')}
      body={guidance} busy={read.refreshing} primary={access && settings ? settings : retry} secondary={access ? undefined : settings} />);
  }
  if (filtered) return panel('radar-filter-empty', <RecoveryPanel pal={pal} icon="sessions" alert={false}
    title={t('No sessions need input', '暂无需要输入的会话')} body={t('Show all sessions to see work in progress.', '显示全部会话，查看进行中的任务。')}
    primary={{label: t('Show all sessions', '显示全部会话'), onPress: onShowAll}} />);
  if (hasSessions) return panel('radar-select-session', <RecoveryPanel pal={pal} icon="sessions" alert={false}
    title={t('Select a session', '选择一个会话')} body={t('Choose a session in the sidebar to see its conversation.', '在侧栏选择会话，查看对话内容。')} />);
  return <View testID="radar-confirmed-empty" style={styles.state}>
    <BrandMark size={42} neutral={pal.fg3} />
    <Text style={[styles.title, {color: pal.fg}]}>{isGuest ? t('No shared agents to view yet.', '还没有可查看的共享 agent。') : t('Start with a session', '从一个会话开始')}</Text>
    {!demo && <NewSessionAction labelled />}
    {showQuote && <View testID="radar-empty-quote" style={[styles.quote, {borderTopColor: pal.divider}]}>
      <Text style={[styles.quotation, {color: pal.fg2}]}>{t('“A beginning is the time for taking the most delicate care…”', '“初始之际，尤须审慎……”')}</Text>
      <TouchableOpacity accessibilityRole="link" accessibilityLabel={t('Read the Dune excerpt', '阅读《沙丘》摘录')} onPress={() => {void Linking.openURL(SOURCE);}} style={styles.source}>
        <Text style={[styles.attribution, {color: pal.fg3}]}>{t('Frank Herbert · Dune · opening epigraph (excerpt)', '弗兰克·赫伯特 ·《沙丘》开篇题记（节译）')}</Text>
      </TouchableOpacity>
    </View>}
  </View>;
}
const styles = StyleSheet.create({
  state: {flex: 1, alignItems: 'center', justifyContent: 'center', paddingHorizontal: 28, paddingTop: 48, paddingBottom: 36, gap: 16},
  title: {fontSize: 20, lineHeight: 28, fontWeight: '600', textAlign: 'center', maxWidth: 360},
  panel: {width: '100%', padding: 16},
  quote: {maxWidth: 360, width: '100%', borderTopWidth: StyleSheet.hairlineWidth, paddingTop: 24, marginTop: 12},
  quotation: {fontSize: 14, lineHeight: 22, textAlign: 'center'},
  source: {minHeight: 44, paddingVertical: 12, justifyContent: 'center'},
  attribution: {fontSize: 11, lineHeight: 17, textAlign: 'center'},
});
