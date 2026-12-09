import {useReadingPalette} from './ReadingPalette';
import {BRAND, MONO_FONT, StatusColor, type Palette} from './theme';
import React, {useEffect, useRef, useState} from 'react';
import {executionGroups} from './executionChain';
import {AccessibilityInfo, ScrollView, StyleSheet, Text, TouchableOpacity, View} from 'react-native';
import {LoadingMark} from './LoadingMark';
import {ReadFeedback} from './ReadFeedback';
import Clipboard from '@react-native-clipboard/clipboard';
import type {GtmuxClient} from '../api/client';
import type {Lang} from '../i18n';
import {Chevron, CopyIcon} from './Icons';
import {SIcon} from './SettingsIcons';
import type {ProfileTarget} from './participantProfile';
import {currentChainRequest, ProfileRead, useParticipantProfile} from './useParticipantProfile';

function pad2(n: number): string {
  return n < 10 ? `0${n}` : String(n);
}

/** Formats observation timestamps cleanly with tabular 24h time. */
export function formatObservedTimestamp(ms: number): string {
  const d = new Date(ms);
  if (Number.isNaN(d.getTime())) return '';
  const now = new Date();
  const time = `${pad2(d.getHours())}:${pad2(d.getMinutes())}:${pad2(d.getSeconds())}`;
  if (
    d.getFullYear() === now.getFullYear() &&
    d.getMonth() === now.getMonth() &&
    d.getDate() === now.getDate()
  ) {
    return time;
  }
  return `${d.getFullYear()}-${pad2(d.getMonth() + 1)}-${pad2(d.getDate())} ${pad2(d.getHours())}:${pad2(d.getMinutes())}`;
}

export function ProfileExecutionChain({target, client, lang, primary}: {target: ProfileTarget; client?: GtmuxClient; lang: Lang; primary: ProfileRead}) {
  const pal = useReadingPalette();
  const styles = React.useMemo(() => makeStyles(pal), [pal]);
  const zh = lang === 'zh';
  const [open, setOpen] = useState(false);
  const [requested, setRequested] = useState(false);
  const [copiedIndex, setCopiedIndex] = useState<number | null>(null);
  const copiedTimer = useRef<ReturnType<typeof setTimeout> | null>(null);
  useEffect(() => () => {
    if (copiedTimer.current !== null) clearTimeout(copiedTimer.current);
  }, []);
  const request = currentChainRequest(target);
  const historical = !!target.turn;
  // A timestamp-less message cannot read historical facts. Its explicitly
  // recorded agent can still verify a separate same-session process read.
  const sourceAgent = primary.profile?.agent || target.turn?.agent;
  const canRead = !!client && (!historical || !!request && !!sourceAgent);
  const current = useParticipantProfile(client, request, requested && canRead);
  const read = historical ? current : primary;
  const matches = !historical || read.profile?.historical === false && read.profile.session_id === target.turn?.session_id && read.profile.agent === sourceAgent;
  const chain = matches ? read.profile?.execution_chain ?? [] : [];
  const groups = executionGroups(chain);
  const problem = read.status === 'failed' || read.status === 'ready' && (!matches || !!read.profile?.unavailable && chain.length === 0);
  if (!canRead) return <View style={styles.section}>
    <Text style={styles.heading}>{zh ? '启动进程' : 'Launch processes'}</Text>
    <Text style={styles.note}>{zh ? '暂无进程信息。' : 'No process details available.'}</Text>
  </View>;
  return <View style={styles.section}>
    <TouchableOpacity testID="profile-chain-toggle" accessibilityRole="button" accessibilityState={{expanded: open}}
      accessibilityLabel={zh ? '查看启动进程' : 'View launch processes'}
      onPress={() => {setOpen(v => !v); setRequested(true);}} style={styles.disclosure}>
      <View style={styles.flex}>
        <Text style={styles.heading}>{zh ? '启动进程' : 'Launch processes'}</Text>
        <Text style={styles.chainPreview} numberOfLines={1}>{chain.length ? groups.map(p => p.name + (p.count > 1 ? ` ×${p.count}` : '')).join(' → ') : (zh ? '查看启动进程' : 'View launch processes')}</Text>
      </View>
      <Chevron open={open} size={14} color={pal.fg2} />
    </TouchableOpacity>
    {open && <View testID="profile-chain-content" style={styles.chainBody}>
      {read.status === 'loading' ? <View testID="profile-chain-loading" accessibilityRole="progressbar" accessibilityLabel={zh ? '正在读取进程信息' : 'Loading process details'} style={styles.loading}><LoadingMark size="small" color={BRAND} accessible={false} /><Text style={styles.note}>{zh ? '正在读取…' : 'Loading…'}</Text></View>
        : problem ? <ReadFeedback compact testID="profile-chain-failed" retryTestID="profile-chain-retry" zh={zh} retryAccessibilityLabel={zh ? '重新读取进程信息' : 'Reload process details'} onRetry={read.retry} label={read.timedOut ? (zh ? '读取超时，请重试。' : 'The request timed out. Try again.') : (zh ? '暂时无法读取进程信息。' : 'Could not load process details.')} />
          : chain.length === 0 ? <Text testID="profile-chain-unrecorded" style={styles.note}>{zh ? '暂无进程信息。' : 'No process details available.'}</Text> : <>
            <Text style={styles.observedLine}>{zh ? '最近采集' : 'Last observed'}{read.profile?.chain_observed_at ? ` · ${formatObservedTimestamp(read.profile.chain_observed_at)}` : ''}</Text>
            <View testID="profile-chain-card" style={styles.chainCard}>
              {groups.map((p, i) => {
                const command = [p.path || p.name, ...(p.arguments ?? [])].join(' ');
                const hasDistinctCommand = command !== p.name;
                const displayName = p.name + (p.count > 1 ? ` ×${p.count}` : '');
                return <View key={`${i}:${p.name}`} style={[styles.processRow, i > 0 && styles.rowDivider]}>
                  <View style={styles.processMain}>
                    {hasDistinctCommand ? <>
                      <Text style={styles.processName}>{displayName}</Text>
                      <ScrollView horizontal showsHorizontalScrollIndicator={false} style={styles.commandScroll}>
                        <Text selectable numberOfLines={1} style={styles.command}>{command}</Text>
                      </ScrollView>
                    </> : (
                      <Text selectable numberOfLines={1} style={styles.processNameMono}>{displayName}</Text>
                    )}
                  </View>
                  <TouchableOpacity
                    testID={`profile-copy-${i}`}
                    accessibilityRole="button"
                    accessibilityLabel={zh ? '复制进程信息' : 'Copy process details'}
                    hitSlop={{top: 6, bottom: 6, left: 6, right: 6}}
                    style={styles.copy}
                    onPress={() => {
                      Clipboard.setString(command);
                      AccessibilityInfo.announceForAccessibility(zh ? '已复制' : 'Copied');
                      setCopiedIndex(i);
                      if (copiedTimer.current !== null) clearTimeout(copiedTimer.current);
                      copiedTimer.current = setTimeout(() => {
                        copiedTimer.current = null;
                        setCopiedIndex(null);
                      }, 1500);
                    }}>
                    {copiedIndex === i ? <SIcon name="check" size={15} color={StatusColor.idle} /> : <CopyIcon size={15} color={pal.fg2} />}
                  </TouchableOpacity>
                </View>;
              })}
            </View>
          </>}
      {read.status !== 'loading' && !problem && chain.length === 0 && <TouchableOpacity testID="profile-chain-retry" accessibilityRole="button" onPress={read.retry} style={styles.retry}><Text style={styles.retryText}>{zh ? '重新读取' : 'Try again'}</Text></TouchableOpacity>}
    </View>}
  </View>;
}

const makeStyles = (pal: Palette) => StyleSheet.create({
  section: {borderTopWidth: StyleSheet.hairlineWidth, borderTopColor: pal.divider, marginTop: 16, paddingTop: 4},
  disclosure: {minHeight: 48, flexDirection: 'row', alignItems: 'center', gap: 12, paddingVertical: 4},
  heading: {fontSize: 13, color: pal.fg, fontWeight: '500'},
  flex: {flex: 1, minWidth: 0},
  chainPreview: {fontFamily: MONO_FONT, fontSize: 11.5, lineHeight: 16, color: pal.fg2, marginTop: 3},
  chainBody: {paddingTop: 4, paddingBottom: 4},
  observedLine: {fontSize: 11, lineHeight: 16, color: pal.fg2, fontVariant: ['tabular-nums'], marginBottom: 8},
  chainCard: {backgroundColor: pal.raised, borderRadius: 10, borderWidth: StyleSheet.hairlineWidth, borderColor: pal.divider, overflow: 'hidden'},
  processRow: {flexDirection: 'row', alignItems: 'center', gap: 8, paddingLeft: 12, paddingRight: 6, paddingVertical: 9},
  rowDivider: {borderTopWidth: StyleSheet.hairlineWidth, borderTopColor: pal.divider},
  processMain: {flex: 1, minWidth: 0},
  processName: {fontSize: 12, fontWeight: '600', lineHeight: 16, color: pal.fg},
  processNameMono: {fontFamily: MONO_FONT, fontSize: 12, fontWeight: '600', lineHeight: 18, color: pal.fg},
  commandScroll: {marginTop: 2},
  command: {fontFamily: MONO_FONT, fontSize: 11.5, lineHeight: 17, color: pal.fg2},
  note: {fontSize: 12, lineHeight: 18, color: pal.fg2, marginTop: 4},
  loading: {flexDirection: 'row', alignItems: 'center', gap: 8, minHeight: 44},
  retryText: {fontSize: 13, fontWeight: '600', color: pal.fg},
  copy: {width: 32, height: 32, borderRadius: 8, justifyContent: 'center', alignItems: 'center'},
  retry: {alignSelf: 'flex-start', minHeight: 44, justifyContent: 'center', paddingHorizontal: 12, marginTop: 8, borderWidth: StyleSheet.hairlineWidth, borderColor: BRAND, borderRadius: 8},
});
