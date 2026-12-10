import React, {useCallback, useEffect, useRef, useState} from 'react';
import {Modal, ScrollView, StyleSheet, Text, TouchableOpacity, View} from 'react-native';
import {SafeAreaProvider, SafeAreaView} from 'react-native-safe-area-context';
import type {GtmuxClient, SendPayload} from '../api/client';
import type {PaneResponse} from '../api/types';
import type {Lang} from '../i18n';
import {useModalEscape} from '../keys/useModalEscape';
import {createReadTask, startReadPolling} from '../state/readTask';
import {MODAL_ORIENTATIONS} from './modalOrientations';
import {NativeTerm, TERM_BG} from './NativeTerm';
import type {KeyResult, TerminalKeyController} from './terminalKeys';
import {BRAND, MONO_FONT, type Palette} from './theme';

const LIVE_TERMINAL_POLL_MS = 1500;
const KEY_REFRESH_DELAY_MS = 250;

interface RecoveryKey {
  id: string;
  label: string;
  a11yEn: string;
  a11yZh: string;
  send: (control: TerminalKeyController, onSendKey?: (payload: SendPayload) => Promise<KeyResult>) => void;
}

const RECOVERY_KEYS: RecoveryKey[] = [
  {id: 'esc', label: 'Esc', a11yEn: 'Send Escape', a11yZh: '发送 Esc', send: c => c.legacy('Escape')},
  {
    id: 'ctrl-u',
    label: 'Ctrl+U',
    a11yEn: 'Clear current input line with Ctrl+U',
    a11yZh: '发送 Ctrl+U 清空当前输入行',
    send: c => {
      if (c.cap) c.fire({key: 'u', modifiers: ['control']});
      else c.legacy('C-u');
    },
  },
  {id: 'ctrl-c', label: 'Ctrl+C', a11yEn: 'Send Ctrl+C', a11yZh: '发送 Ctrl+C', send: c => c.legacy('C-c')},
  {id: '0', label: '0', a11yEn: 'Send digit 0', a11yZh: '发送数字 0', send: c => c.digit(0)},
  {id: '1', label: '1', a11yEn: 'Send digit 1', a11yZh: '发送数字 1', send: c => c.digit(1)},
  {id: 'up', label: '↑', a11yEn: 'Send Up arrow', a11yZh: '发送上方向键', send: c => c.legacy('Up')},
  {id: 'down', label: '↓', a11yEn: 'Send Down arrow', a11yZh: '发送下方向键', send: c => c.legacy('Down')},
  {id: 'enter', label: 'Enter', a11yEn: 'Send Enter', a11yZh: '发送回车', send: c => c.legacy('Enter')},
  {
    id: 'q',
    label: 'q',
    a11yEn: 'Send q to exit copy mode',
    a11yZh: '发送 q 退出浏览模式',
    send: (c, onSendKey) => {
      if (c.cap) c.fire({key: 'q', modifiers: []});
      else if (onSendKey) void onSendKey({text: 'q', send_id: `key-${Date.now()}-${Math.random().toString(36).slice(2)}`});
    },
  },
];

/** Live terminal viewer + recovery key strip for panes whose primary screen is chat-only (e.g. HQ). */
export function LiveTerminalModal({
  visible,
  paneId,
  title,
  initialText = '',
  fontSize = 13,
  client,
  canInput,
  keyControl,
  onSendKey,
  onPaneText,
  pal,
  lang,
  onClose,
}: {
  visible: boolean;
  paneId: string;
  title?: string;
  initialText?: string;
  fontSize?: number;
  client: GtmuxClient;
  canInput: boolean;
  keyControl?: TerminalKeyController;
  onSendKey?: (payload: SendPayload) => Promise<KeyResult>;
  onPaneText?: (text: string) => void;
  pal: Palette;
  lang: Lang;
  onClose: () => void;
}) {
  useModalEscape(visible, onClose);
  const zh = lang === 'zh';
  const [text, setText] = useState(initialText);
  const [cols, setCols] = useState<number | undefined>();
  const [cursor, setCursor] = useState<PaneResponse['cursor']>();
  const [failed, setFailed] = useState(false);
  const initialTextRef = useRef(initialText);
  initialTextRef.current = initialText;
  const taskRef = useRef<ReturnType<typeof createReadTask> | null>(null);
  const refreshTimer = useRef<ReturnType<typeof setTimeout> | null>(null);

  useEffect(() => {
    if (!visible) return;
    setText(initialTextRef.current);
    setCols(undefined);
    setCursor(undefined);
    setFailed(false);
  }, [visible, paneId, client]);

  useEffect(() => {
    if (!visible || !paneId) return;
    const task = createReadTask(
      signal => client.pane(paneId, signal),
      pane => {
        const next = pane.text ?? '';
        setText(next);
        setCols(pane.cols);
        setCursor(pane.cursor);
        setFailed(false);
        onPaneText?.(next);
      },
      {onError: () => setFailed(true)},
    );
    taskRef.current = task;
    const stop = startReadPolling(task, LIVE_TERMINAL_POLL_MS);
    return () => {
      stop();
      if (taskRef.current === task) taskRef.current = null;
      if (refreshTimer.current !== null) {
        clearTimeout(refreshTimer.current);
        refreshTimer.current = null;
      }
    };
  }, [visible, paneId, client, onPaneText]);

  const refreshNow = useCallback(() => {
    taskRef.current?.invalidate();
    taskRef.current?.run();
  }, []);

  const pressKey = useCallback(
    (item: RecoveryKey) => {
      if (!canInput || !keyControl || keyControl.isBlocked()) return;
      item.send(keyControl, onSendKey);
      if (refreshTimer.current !== null) clearTimeout(refreshTimer.current);
      refreshTimer.current = setTimeout(() => {
        refreshTimer.current = null;
        refreshNow();
      }, KEY_REFRESH_DELAY_MS);
    },
    [canInput, keyControl, onSendKey, refreshNow],
  );

  const heading = title ? `${title} · ${paneId}` : paneId;
  const keyDisabled = !canInput || !keyControl || keyControl.busy || keyControl.uncertain || keyControl.cap?.can_input === false;

  return (
    <Modal
      visible={visible}
      presentationStyle="pageSheet"
      animationType="slide"
      supportedOrientations={MODAL_ORIENTATIONS}
      onRequestClose={onClose}>
      <SafeAreaProvider>
        <SafeAreaView testID="live-terminal-modal" style={styles.root} edges={['top', 'bottom', 'left', 'right']}>
          <View style={styles.header}>
            <View style={styles.titleWrap}>
              <Text style={styles.title} numberOfLines={1}>
                {zh ? '终端画面' : 'Live terminal'}
              </Text>
              <Text style={styles.subtitle} numberOfLines={1}>
                {heading}
              </Text>
            </View>
            <View style={styles.headerActions}>
              <TouchableOpacity
                testID="live-terminal-refresh"
                accessibilityRole="button"
                accessibilityLabel={zh ? '刷新终端画面' : 'Refresh terminal screen'}
                onPress={refreshNow}
                style={styles.headerBtn}>
                <Text style={styles.headerBtnText}>{zh ? '刷新' : 'Refresh'}</Text>
              </TouchableOpacity>
              <TouchableOpacity
                testID="live-terminal-close"
                accessibilityRole="button"
                accessibilityLabel={zh ? '关闭终端画面' : 'Close live terminal'}
                onPress={onClose}
                style={styles.headerBtn}>
                <Text style={[styles.headerBtnText, {color: BRAND, fontWeight: '600'}]}>{zh ? '完成' : 'Done'}</Text>
              </TouchableOpacity>
            </View>
          </View>

          <View style={styles.body}>
            {failed && !text ? (
              <View style={styles.empty}>
                <Text style={styles.emptyText}>
                  {zh ? '暂时无法读取终端画面，请重试。' : 'Could not load the terminal screen.'}
                </Text>
                <TouchableOpacity
                  testID="live-terminal-retry"
                  accessibilityRole="button"
                  onPress={refreshNow}
                  style={styles.retryBtn}>
                  <Text style={[styles.retryText, {color: BRAND}]}>{zh ? '重试' : 'Retry'}</Text>
                </TouchableOpacity>
              </View>
            ) : (
              <>
                {failed && (
                  <View testID="live-terminal-stale-error" style={styles.staleBanner}>
                    <Text style={styles.staleText} numberOfLines={2}>
                      {zh ? '终端刷新失败，当前显示上次画面。' : 'Refresh failed — showing previous screen.'}
                    </Text>
                    <TouchableOpacity
                      testID="live-terminal-retry"
                      accessibilityRole="button"
                      onPress={refreshNow}
                      style={styles.staleRetryBtn}>
                      <Text style={[styles.retryText, {color: BRAND}]}>{zh ? '重试' : 'Retry'}</Text>
                    </TouchableOpacity>
                  </View>
                )}
                <NativeTerm text={text} paneCols={cols} cursor={cursor} fontSize={fontSize} lang={lang} />
              </>
            )}
          </View>

          {canInput && keyControl && (
            <View style={styles.footer}>
              {keyControl.uncertain ? (
                <View testID="live-terminal-uncertain" style={styles.uncertainRow}>
                  <Text style={styles.uncertainText} numberOfLines={2}>
                    {zh
                      ? `按键「${keyControl.lastKey}」结果未确认。`
                      : `Key "${keyControl.lastKey}" status is unconfirmed.`}
                  </Text>
                  <View style={styles.uncertainActions}>
                    {keyControl.canRetry && (
                      <TouchableOpacity
                        testID="live-terminal-key-retry"
                        accessibilityRole="button"
                        onPress={() => keyControl.retry()}
                        style={styles.uncertainBtn}>
                        <Text style={[styles.uncertainBtnText, {color: BRAND}]}>{zh ? '重试' : 'Retry'}</Text>
                      </TouchableOpacity>
                    )}
                    <TouchableOpacity
                      testID="live-terminal-key-resume"
                      accessibilityRole="button"
                      onPress={() => keyControl.resume()}
                      style={styles.uncertainBtn}>
                      <Text style={styles.uncertainBtnText}>{zh ? '继续' : 'Continue'}</Text>
                    </TouchableOpacity>
                  </View>
                </View>
              ) : (
                <ScrollView
                  horizontal
                  showsHorizontalScrollIndicator={false}
                  keyboardShouldPersistTaps="handled"
                  contentContainerStyle={styles.keyRow}>
                  {RECOVERY_KEYS.map(item => (
                    <TouchableOpacity
                      key={item.id}
                      testID={`live-terminal-key-${item.id}`}
                      accessibilityRole="button"
                      accessibilityLabel={zh ? item.a11yZh : item.a11yEn}
                      accessibilityState={{disabled: keyDisabled}}
                      disabled={keyDisabled}
                      onPress={() => pressKey(item)}
                      style={[styles.keyBtn, keyDisabled && styles.keyBtnDisabled]}>
                      <Text style={styles.keyText}>{item.label}</Text>
                    </TouchableOpacity>
                  ))}
                </ScrollView>
              )}
              <Text style={styles.hint} numberOfLines={1}>
                {zh
                  ? '可直接发送 Esc / Ctrl+U / 0 / Enter 处理阻塞提示或草稿'
                  : 'Send Esc, Ctrl+U, 0, or Enter to resolve blocking prompts or drafts'}
              </Text>
            </View>
          )}
          {!canInput && (
            <View style={[styles.readOnlyBar, {borderTopColor: pal.divider}]}>
              <Text style={styles.hint}>{zh ? '当前会话为只读，无法发送按键。' : 'This session is read-only.'}</Text>
            </View>
          )}
        </SafeAreaView>
      </SafeAreaProvider>
    </Modal>
  );
}

const styles = StyleSheet.create({
  root: {flex: 1, backgroundColor: TERM_BG},
  header: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    paddingLeft: 16,
    paddingRight: 8,
    paddingVertical: 10,
    borderBottomWidth: StyleSheet.hairlineWidth,
    borderBottomColor: 'rgba(255,255,255,0.12)',
  },
  titleWrap: {flex: 1, minWidth: 0, paddingRight: 8},
  title: {fontSize: 15, fontWeight: '600', color: '#F3F4F6'},
  subtitle: {fontSize: 11.5, color: 'rgba(235,235,245,0.62)', fontFamily: MONO_FONT, marginTop: 1},
  headerActions: {flexDirection: 'row', alignItems: 'center'},
  headerBtn: {minWidth: 44, minHeight: 44, paddingHorizontal: 10, justifyContent: 'center', alignItems: 'center'},
  headerBtnText: {fontSize: 14, color: 'rgba(235,235,245,0.85)'},
  body: {flex: 1, minHeight: 0, backgroundColor: TERM_BG},
  empty: {flex: 1, justifyContent: 'center', alignItems: 'center', padding: 24, gap: 12},
  emptyText: {fontSize: 13.5, color: 'rgba(235,235,245,0.75)', textAlign: 'center'},
  retryBtn: {minWidth: 64, minHeight: 44, justifyContent: 'center', alignItems: 'center', paddingHorizontal: 16},
  retryText: {fontSize: 14, fontWeight: '600'},
  staleBanner: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: 8,
    paddingHorizontal: 14,
    paddingVertical: 6,
    backgroundColor: 'rgba(245,158,11,0.16)',
    borderBottomWidth: StyleSheet.hairlineWidth,
    borderBottomColor: 'rgba(245,158,11,0.35)',
  },
  staleText: {flex: 1, fontSize: 12.5, color: '#FDE68A'},
  staleRetryBtn: {minWidth: 44, minHeight: 36, justifyContent: 'center', alignItems: 'center', paddingHorizontal: 10},
  footer: {
    borderTopWidth: StyleSheet.hairlineWidth,
    borderTopColor: 'rgba(255,255,255,0.12)',
    paddingTop: 8,
    paddingBottom: 6,
    gap: 6,
  },
  keyRow: {paddingHorizontal: 12, gap: 8, alignItems: 'center'},
  keyBtn: {
    minWidth: 44,
    minHeight: 44,
    paddingHorizontal: 12,
    borderRadius: 10,
    borderWidth: StyleSheet.hairlineWidth,
    borderColor: 'rgba(255,255,255,0.18)',
    backgroundColor: 'rgba(255,255,255,0.08)',
    justifyContent: 'center',
    alignItems: 'center',
  },
  keyBtnDisabled: {opacity: 0.45},
  keyText: {fontSize: 13, fontWeight: '600', fontFamily: MONO_FONT, color: '#F3F4F6'},
  uncertainRow: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    paddingHorizontal: 12,
    gap: 8,
  },
  uncertainText: {flex: 1, fontSize: 12.5, color: 'rgba(235,235,245,0.85)'},
  uncertainActions: {flexDirection: 'row', alignItems: 'center'},
  uncertainBtn: {minWidth: 44, minHeight: 44, paddingHorizontal: 10, justifyContent: 'center', alignItems: 'center'},
  uncertainBtnText: {fontSize: 13, fontWeight: '600', color: 'rgba(235,235,245,0.85)'},
  hint: {fontSize: 11.5, color: 'rgba(235,235,245,0.55)', paddingHorizontal: 14},
  readOnlyBar: {borderTopWidth: StyleSheet.hairlineWidth, paddingVertical: 10},
});
