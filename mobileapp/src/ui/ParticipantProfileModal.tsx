import {useReadingPalette} from './ReadingPalette';
import {BRAND, type Palette} from './theme';
import {useModalEscape} from '../keys/useModalEscape';
import presentation from './participantPresentation.json';
import React, {useEffect, useState} from 'react';
import {Modal, ScrollView, StyleSheet, Text, TouchableOpacity, View, useWindowDimensions} from 'react-native';
import {LoadingMark} from './LoadingMark';
import type {GtmuxClient} from '../api/client';
import type {Lang} from '../i18n';
import {AgentAvatar} from './AgentAvatar';
import {UserAvatar} from './UserAvatar';
import {SenderAvatar} from './SenderAvatar';
import {HQAvatar} from './HQAvatar';
import {Chevron} from './Icons';
import {MODAL_ORIENTATIONS} from './modalOrientations';
import {displayFacts, factLabel, factSourceLabel, factValue, ProfileTarget} from './participantProfile';
import {participantRequest, useParticipantProfile} from './useParticipantProfile';
import {ProfileExecutionChain, formatObservedTimestamp} from './ProfileExecutionChain';
import {HQProfileDetails} from './HQProfileDetails';

export function ParticipantProfileModal({target, client, lang, onClose}: {target: ProfileTarget; client?: GtmuxClient; lang: Lang; onClose: () => void}) {
  const pal = useReadingPalette();
  const styles = React.useMemo(() => makeStyles(pal), [pal]);
  useModalEscape(true, onClose);
  const zh = lang === 'zh';
  const {height, fontScale} = useWindowDimensions();
  const [sourcesOpen, setSourcesOpen] = useState(false);
  const request = participantRequest(target);
  const read = useParticipantProfile(client, request);
  const messageDetailsUnavailable = target.kind === 'agent' && !!target.turn && !request;
  const {profile} = read;
  useEffect(() => {
    setSourcesOpen(false);
  }, [client, target]);
  const human = target.kind === 'human';
  const hq = target.sender?.kind === 'hq' || target.kind === 'agent' && target.agent.role === 'supervisor';
  const name = human ? presentation.human.name[zh ? 1 : 0] : hq ? 'HQ' : target.sender?.label || profile?.name || target.agent.agent;
  const hqAgent = target.kind === 'sender' ? target.sender?.agent : profile?.name || (target.turn ? target.turn.agent : target.agent.agent);
  const subtitle = human
    ? presentation.human.subtitle[zh ? 1 : 0]
    : hq
      ? (zh ? 'gtmux 协调 Agent' : 'gtmux coordinating agent')
      : target.kind === 'sender' || target.turn
        ? (zh ? '这条消息的记录' : 'Recorded for this message')
        : (zh ? '当前会话' : 'Current conversation');
  const facts = displayFacts(profile);
  const missingEffort = target.kind === 'agent' && hqAgent?.toLowerCase() === 'codex'
    && facts.some(f => f.key === 'model') && !facts.some(f => f.key === 'effort');
  const closeButton = (
    <TouchableOpacity
      testID="profile-close"
      accessibilityRole="button"
      accessibilityLabel={zh ? '关闭资料' : 'Close profile'}
      onPress={onClose}
      style={styles.close}
    >
      <Text style={styles.closeText}>{zh ? '关闭' : 'Close'}</Text>
    </TouchableOpacity>
  );
  return <Modal visible transparent animationType="fade" supportedOrientations={MODAL_ORIENTATIONS} onRequestClose={onClose}>
    <View style={styles.backdrop}>
      <TouchableOpacity accessible={false} style={StyleSheet.absoluteFill} onPress={onClose} activeOpacity={1} />
      <View testID="participant-profile" accessibilityViewIsModal onAccessibilityEscape={onClose} style={[styles.panel, {maxHeight: Math.min(620, height - 96)}]}>
        {human ? (
          <View style={styles.humanBar}>{closeButton}</View>
        ) : (
          <View testID="profile-header" style={styles.headerBar}>
            {hq ? <HQAvatar size={36} /> : target.sender ? <SenderAvatar from={target.sender} size={36} /> : <AgentAvatar agent={target.agent} size={36} radius={9} bg={pal.raised} fg={pal.fg} />}
            <View style={styles.flex}>
              <Text accessibilityRole="header" numberOfLines={1} style={styles.agentTitle}>{name}</Text>
              <Text numberOfLines={1} style={styles.subtitle}>{subtitle}</Text>
            </View>
            {closeButton}
          </View>
        )}
        <ScrollView testID="profile-content" style={styles.scroller} contentContainerStyle={human ? styles.humanContent : styles.content} showsVerticalScrollIndicator>
          {human ? <>
            <View style={styles.identity}>
              <UserAvatar size={56} />
              <Text accessibilityRole="header" style={styles.title}>{name}</Text>
              <Text style={styles.subtitle}>{subtitle}</Text>
            </View>
            <View style={styles.quote}>
              <Text style={styles.quoteText}>{'“' + presentation.human.quote[zh ? 1 : 0] + '”'}</Text>
              <Text style={styles.attribution}>{presentation.human.attribution[zh ? 1 : 0]}</Text>
            </View>
          </> : <>
            {hq && <HQProfileDetails target={target} client={client} recordedAgent={hqAgent} zh={zh} />}
            {read.status === 'loading' ? <View testID="profile-loading" accessibilityRole="progressbar" accessibilityLabel={zh ? '正在读取已记录资料' : 'Loading recorded profile'} style={styles.loading}>
              <LoadingMark size="small" color={BRAND} accessible={false} /><Text style={styles.notice}>{zh ? '正在读取资料…' : 'Loading profile…'}</Text>
              <View accessible={false} style={styles.skeleton}>{[0, 1, 2, 3].map(i => <View key={i} style={styles.placeholder} />)}</View>
            </View> : facts.length > 0 ? <View testID="profile-facts-card" style={styles.factsCard}>
              {facts.map((f, i) => {
                const value = factValue(f, zh);
                const stacked = fontScale > 1.3 || value.length > 28;
                return <React.Fragment key={f.key}><View style={[styles.factRow, stacked && styles.factRowStacked, i > 0 && styles.rowDivider]}>
                  <Text style={styles.label}>{factLabel(f.key, zh)}</Text>
                  <Text selectable style={[styles.value, !stacked && styles.valueRight]}>{value}</Text>
                </View>
                {missingEffort && f.key === 'model' && <View style={[styles.factRow, fontScale > 1.3 && styles.factRowStacked, styles.rowDivider]}>
                  <Text style={styles.label}>{factLabel('effort', zh)}</Text>
                  <Text style={[styles.value, fontScale <= 1.3 && styles.valueRight]}>{zh ? '未提供' : 'Not reported'}</Text>
                </View>}
                </React.Fragment>;
              })}
            </View> : null}
            {read.status !== 'loading' && facts.length === 0 && !(hq && target.kind === 'sender') && <Text testID="profile-unrecorded" style={styles.notice}>{messageDetailsUnavailable ? (zh ? '暂无这条回复的资料。' : 'No details available for this reply.') : read.timedOut ? (zh ? '读取超时，请重试。' : 'The request timed out. Try again.') : read.status === 'failed' || profile?.unavailable ? (zh ? '暂时无法读取资料。' : 'Could not load profile.') : (zh ? '暂无更多资料。' : 'No additional details available.')}</Text>}
            {(read.status === 'failed' || profile?.unavailable) && <TouchableOpacity testID="profile-retry" accessibilityRole="button" onPress={read.retry} style={styles.retry}><Text style={styles.retryText}>{zh ? '重新读取' : 'Try again'}</Text></TouchableOpacity>}
            {read.status !== 'loading' && target.kind === 'agent' && <ProfileExecutionChain target={target} client={client} lang={lang} primary={read} />}
            {facts.length > 0 && <View style={styles.section}>
              <TouchableOpacity testID="profile-sources-toggle" accessibilityRole="button" accessibilityState={{expanded: sourcesOpen}} onPress={() => setSourcesOpen(v => !v)} style={styles.disclosure}>
                <Text style={[styles.sectionTitle, styles.flex]}>{zh ? '来源与记录时间' : 'Sources and observation times'}</Text>
                <Chevron open={sourcesOpen} size={14} color={pal.fg2} />
              </TouchableOpacity>
              {sourcesOpen && <View testID="profile-sources-card" style={styles.subCard}>
                {facts.map((f, i) => <View key={f.key} style={[styles.sourceRow, i > 0 && styles.rowDivider]}>
                  <Text style={styles.sourceLabel}>{factLabel(f.key, zh)}</Text>
                  <View style={styles.sourceMeta}>
                    <Text style={styles.sourceValue}>{factSourceLabel(f.source, zh)}</Text>
                    {!!f.observed_at && <Text style={styles.sourceTime}>{formatObservedTimestamp(f.observed_at)}</Text>}
                  </View>
                </View>)}
              </View>}
            </View>}
          </>}
        </ScrollView>
      </View>
    </View>
  </Modal>;
}

const makeStyles = (pal: Palette) => StyleSheet.create({
  backdrop: {flex: 1, backgroundColor: 'rgba(0,0,0,0.64)', alignItems: 'center', justifyContent: 'center', padding: 20},
  panel: {width: '100%', maxWidth: 430, backgroundColor: pal.surface, borderRadius: 20, borderWidth: StyleSheet.hairlineWidth, borderColor: pal.divider, overflow: 'hidden'},
  headerBar: {flexDirection: 'row', alignItems: 'center', gap: 12, paddingLeft: 18, paddingRight: 10, paddingVertical: 14, borderBottomWidth: StyleSheet.hairlineWidth, borderBottomColor: pal.divider, backgroundColor: pal.surface},
  humanBar: {flexDirection: 'row', justifyContent: 'flex-end', paddingHorizontal: 10, paddingTop: 8},
  scroller: {flexGrow: 0, flexShrink: 1},
  close: {minWidth: 48, minHeight: 44, paddingHorizontal: 10, alignItems: 'center', justifyContent: 'center', borderRadius: 10},
  closeText: {color: pal.fg2, fontSize: 13, fontWeight: '500'},
  content: {paddingHorizontal: 18, paddingVertical: 16},
  humanContent: {paddingHorizontal: 24, paddingTop: 4, paddingBottom: 24},
  identity: {alignItems: 'center', gap: 10, marginBottom: 20},
  agentTitle: {fontSize: 16, fontWeight: '600', color: pal.fg, lineHeight: 20},
  title: {fontSize: 22, fontWeight: '700', color: pal.fg, textAlign: 'center'},
  subtitle: {fontSize: 12, lineHeight: 16, color: pal.fg2, marginTop: 2},
  factsCard: {backgroundColor: pal.raised, borderRadius: 12, borderWidth: StyleSheet.hairlineWidth, borderColor: pal.divider, overflow: 'hidden'},
  factRow: {flexDirection: 'row', alignItems: 'center', justifyContent: 'space-between', gap: 12, paddingHorizontal: 14, paddingVertical: 12},
  factRowStacked: {flexDirection: 'column', alignItems: 'flex-start', gap: 4},
  rowDivider: {borderTopWidth: StyleSheet.hairlineWidth, borderTopColor: pal.divider},
  label: {color: pal.fg2, fontSize: 13, lineHeight: 18},
  value: {color: pal.fg, fontSize: 14, fontWeight: '500', lineHeight: 20, flexShrink: 1},
  valueRight: {textAlign: 'right'},
  loading: {minHeight: 180},
  skeleton: {gap: 20, paddingTop: 24},
  placeholder: {height: 16, width: '78%', backgroundColor: pal.raised, borderRadius: 4},
  section: {borderTopWidth: StyleSheet.hairlineWidth, borderTopColor: pal.divider, marginTop: 16, paddingTop: 4},
  disclosure: {minHeight: 44, flexDirection: 'row', alignItems: 'center', gap: 12},
  sectionTitle: {fontSize: 13, fontWeight: '500', color: pal.fg},
  flex: {flex: 1, minWidth: 0},
  subCard: {backgroundColor: pal.raised, borderRadius: 10, borderWidth: StyleSheet.hairlineWidth, borderColor: pal.divider, overflow: 'hidden', marginTop: 4, marginBottom: 4},
  retryText: {fontSize: 13, fontWeight: '600', color: pal.fg},
  retry: {minHeight: 44, justifyContent: 'center', alignSelf: 'flex-start', paddingHorizontal: 12, marginTop: 8, borderWidth: StyleSheet.hairlineWidth, borderColor: BRAND, borderRadius: 8},
  sourceRow: {flexDirection: 'row', alignItems: 'flex-start', justifyContent: 'space-between', gap: 12, paddingHorizontal: 12, paddingVertical: 10},
  sourceLabel: {fontSize: 12, lineHeight: 18, color: pal.fg2},
  sourceMeta: {flex: 1, minWidth: 0, alignItems: 'flex-end'},
  sourceValue: {fontSize: 12, fontWeight: '500', lineHeight: 18, color: pal.fg, textAlign: 'right'},
  sourceTime: {fontSize: 11, lineHeight: 16, color: pal.fg2, textAlign: 'right', fontVariant: ['tabular-nums'], marginTop: 2},
  notice: {fontSize: 12, lineHeight: 19, color: pal.fg2, marginTop: 6},
  quote: {borderTopWidth: StyleSheet.hairlineWidth, borderTopColor: pal.divider, paddingTop: 20, paddingBottom: 4},
  quoteText: {color: pal.fg2, fontSize: 16, lineHeight: 26},
  attribution: {color: pal.fg2, fontSize: 13, marginTop: 16, textAlign: 'center'},
});
