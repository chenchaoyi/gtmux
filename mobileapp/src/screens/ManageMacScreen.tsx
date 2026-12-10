// ManageMacScreen — the OWNER-only remote management surface for the connected Mac
// (owner-remote-admin, decision B). A paired phone (isGuest=false) manages SHARING
// here exactly like the menu-bar Preferences: the consent switch, per-link See/Type
// scope, minting + copying + revoking links, plus a READ-ONLY paired-device roster.
// Revoking a device and toggling the remote door stay Mac-only (a lost phone must
// not be able to re-key the machine) — so this screen never offers those, and the
// server 403s them anyway. A guest never reaches this screen (Settings hides it).

import React, {useCallback, useEffect, useRef, useState} from 'react';
import {AccessibilityInfo, Alert, ScrollView, StyleSheet, Switch, Text, TouchableOpacity, View, Platform} from 'react-native';
import {LoadingMark} from '../ui/LoadingMark';
import {SafeAreaView} from 'react-native-safe-area-context';
import {useApp} from '../state/AppContext';
import {useAgents} from '../state/AgentsContext';
import {primary} from '../api/types';
import type {Agent} from '../api/types';
import type {GuestLink, PairedDevice, ShareConfig} from '../api/client';
import type {ServerMode} from '../api/types';
import {serverModeNeedsAttention, serverModeUnreadable} from '../api/types';
import {displayDeviceName} from '../pairing/deviceName';
import {SettingsGroup, SettingsRow} from '../ui/SettingsRow';
import {SIcon, IconName} from '../ui/SettingsIcons';
import {ShareDeliverySheet} from '../ui/ShareDeliverySheet';
import {TextPromptModal} from '../ui/TextPromptModal';
import {ContentColumn} from '../ui/ContentColumn';
import {StatusColor} from '../ui/theme';
import {nextLinkScope} from '../state/shareScope';
import {classifyShareWriteFailure, shareWriteFailureText} from './shareWriteFailure';
import type {ShareWriteFailure} from './shareWriteFailure';

// The paired-device subtitle: platform (e.g. "iOS 17.5", "Safari · macOS") joined
// with a relative last-seen ("2m ago"). Either half may be missing on an older Mac
// serve (no platform capture) or a device that never checked in.
function relSeen(unixSec: number, zh: boolean): string {
  const s = Math.max(0, Math.floor(Date.now() / 1000) - unixSec);
  if (s < 60) return zh ? '刚刚在线' : 'just now';
  if (s < 3600) return zh ? `${Math.floor(s / 60)} 分钟前` : `${Math.floor(s / 60)}m ago`;
  if (s < 86400) return zh ? `${Math.floor(s / 3600)} 小时前` : `${Math.floor(s / 3600)}h ago`;
  return zh ? `${Math.floor(s / 86400)} 天前` : `${Math.floor(s / 86400)}d ago`;
}

// Same three parts, same order, as the menu bar's PairedDevice.subtitle: what it IS,
// where from, when last seen. The address is shown plainly — this is the user's own Mac,
// and "who is connected to it" is only a real answer if an address that should not be
// there can be spotted.
export function deviceSub(
  platform: string | undefined,
  lastIP: string | undefined,
  lastSeen: number | undefined,
  zh: boolean,
): string | undefined {
  const parts: string[] = [];
  parts.push(platform || (zh ? '暂无客户端信息' : 'Client details unavailable'));
  if (lastIP) parts.push(lastIP);
  if (lastSeen) parts.push(relSeen(lastSeen, zh));
  else parts.push(zh ? '从未连接' : 'never connected');
  return parts.length ? parts.join(' · ') : undefined;
}

// linkUsage is deviceSub's twin for a share link: what walked through it, from where,
// when. Not-yet-used is stated rather than left blank — "nobody has used this link" is a
// useful answer, and an empty line is not.
export function linkUsage(
  g: {platform?: string; lastIP?: string; lastSeen?: number},
  zh: boolean,
): string {
  if (!g.lastSeen && !g.platform) return zh ? '暂无访问记录' : 'No access recorded';
  const parts: string[] = [];
  if (g.platform) parts.push(g.platform);
  if (g.lastIP) parts.push(g.lastIP);
  if (g.lastSeen) parts.push((zh ? '上次使用 ' : 'last used ') + relSeen(g.lastSeen, zh));
  return parts.join(' · ');
}

// grantSummary counts what a link can actually reach, not what its record still lists.
//
// A grant stores PANE IDS, and a pane can close. The header counted the stored ids while
// the rows below could only show the live ones, so a link read "sees 9" with six rows to
// toggle — measured on a real roster: 9 stored, 3 of them (%26 %37 %52) long gone. The
// dead ones are named in the count rather than dropped silently, because a grant the owner
// made is worth telling them has expired.
export function grantSummary(
  g: {viewPanes: string[]; inputPanes: string[]},
  live: Set<string>,
  zh: boolean,
): string {
  const v = g.viewPanes.filter(p => live.has(p)).length;
  const i = g.inputPanes.filter(p => live.has(p)).length;
  const gone = g.viewPanes.length - v;
  if (v === 0 && gone === 0) return zh ? '无查看权限' : 'No view access';
  const head = v === 0
    ? (zh ? '无查看权限' : 'No view access')
    : (zh ? `可查看 ${v} · 可输入 ${i}` : `view ${v} · input ${i}`);
  return gone > 0 ? head + (zh ? ` · ${gone} 项已失效` : ` · ${gone} gone`) : head;
}

/** One session's panes, in the order the radar gave them. */
export interface PaneGroup {
  session: string;
  panes: Agent[];
}

/**
 * paneGroups groups the pickable panes by session, first-seen order preserved.
 *
 * The picker listed panes flat, labelled only by task — and two panes in different
 * sessions running the same project truncate to the same words, so the list offered two
 * identical-looking rows and no way to tell which was which. Grouping by session and
 * leading each row with its %N is the shape every other pane list in gtmux already uses.
 */
export function paneGroups(panes: Agent[]): PaneGroup[] {
  const order: string[] = [];
  const by = new Map<string, Agent[]>();
  for (const a of panes) {
    const k = a.session || '';
    if (!by.has(k)) {
      by.set(k, []);
      order.push(k);
    }
    by.get(k)!.push(a);
  }
  return order.map(k => ({session: k, panes: by.get(k)!}));
}

// deviceIcon picks a leading glyph matching what the device IS, so the roster reads at a
// glance: a phone, a browser, or a Mac/other. Prefers the platform tag ("iOS 17.5",
// "Safari · macOS"); falls back to the name for a device that hasn't reported one yet.
function deviceIcon(name: string, platform: string | undefined): IconName {
  const p = (platform ?? '').toLowerCase();
  const n = (name ?? '').toLowerCase();
  if (/^(ios|ipados|android)/.test(p)) return 'phone';
  if (p.includes(' · ') || /safari|chrome|firefox|edge/.test(p) || n === 'browser') return 'globe';
  if (/iphone|ipad|android/.test(n)) return 'phone';
  return 'server';
}

export function ManageMacScreen({navigation}: any) {
  const {lang, pal, mac} = useApp();
  const {client, agents, serverModeRev = 0} = useAgents();
  const zh = lang === 'zh';

  const [cfg, setCfg] = useState<ShareConfig | null>(null);
  const [guests, setGuests] = useState<GuestLink[]>([]);
  const [devices, setDevices] = useState<PairedDevice[]>([]);
  const [srv, setSrv] = useState<ServerMode | null>(null);
  const [busy, setBusy] = useState(false);
  const [expanded, setExpanded] = useState<string>('');

  // The tmux panes a link can be scoped to (native sessions can't be shared).
  const panes: Agent[] = agents.filter(a => a.source === 'tmux' && a.pane_id);

  // Server mode is read from two places — the page load and the server's change signal — and
  // only the LATEST read may land. Without this, a page load still in flight when the
  // signal's re-read came back would answer last with the older state: "on" again after
  // the server said "off" (%12, review of 63378c95). Changing Mac or leaving the page voids
  // every read in flight, so another Mac's answer never shows here either.
  const srvSeq = useRef(0);
  useEffect(
    () => () => {
      srvSeq.current++;
    },
    [client],
  );
  const mountedRef = useRef(true);
  const busyRef = useRef(false);
  const loadSeq = useRef(0);
  useEffect(() => {
    mountedRef.current = true;
    return () => {
      mountedRef.current = false;
    };
  }, []);

  const readServerMode = useCallback(() => {
    const n = ++srvSeq.current;
    return client.serverMode().then(
      sm => {
        if (mountedRef.current && n === srvSeq.current) setSrv(sm);
      },
      () => {}, // a failed read leaves the last-known state, as the page's other reads do
    );
  }, [client]);

  const [loadErr, setLoadErr] = useState(false);
  const [loadedOnce, setLoadedOnce] = useState(false);
  const load = useCallback(async () => {
    const seq = ++loadSeq.current;
    const sm = readServerMode();
    try {
      const [c, d] = await Promise.all([client.shareConfig(), client.devices()]);
      if (!mountedRef.current || seq !== loadSeq.current) return;
      setCfg(c);
      setGuests(d.guests);
      setDevices(d.devices);
      setLoadErr(false);
      setLoadedOnce(true);
    } catch {
      if (!mountedRef.current || seq !== loadSeq.current) return;
      setLoadErr(true);
    }
    await sm;
  }, [client, readServerMode]);

  useEffect(() => {
    load();
  }, [load]);

  // The Mac said its server mode changed, or the stream came back: re-read that one
  // document, not the whole page. The first render already read it in load().
  useEffect(() => {
    if (!serverModeRev) return;
    readServerMode();
  }, [serverModeRev, readServerMode]);

  // Generic in what it runs, and it HANDS BACK the result: creating a share link needs
  // the link it just made, so the delivery panel can open on it without a second fetch.
  // A write that did not take says so, and why (shareWriteFailure). The page is re-read
  // after every write, failed or not, so the switches and the list show what the server holds
  // rather than what was asked for; `again` re-runs the same write for the one failure a
  // retry can fix.
  const [writeFail, setWriteFail] = useState<{kind: ShareWriteFailure; again: () => void} | null>(null);
  const run = async <T,>(fn: () => Promise<T>): Promise<T | undefined> => {
    if (busyRef.current) return undefined;
    busyRef.current = true;
    if (mountedRef.current) {
      setBusy(true);
      setWriteFail(null);
    }
    try {
      return await fn();
    } catch (e) {
      if (mountedRef.current) {
        const kind = classifyShareWriteFailure(e);
        setWriteFail({kind, again: () => { run(fn); }});
        AccessibilityInfo.announceForAccessibility(shareWriteFailureText(kind, zh).text);
      }
      return undefined;
    } finally {
      if (mountedRef.current) await load();
      busyRef.current = false;
      if (mountedRef.current) setBusy(false);
    }
  };

  const setEnabled = (on: boolean) => run(() => client.setShareEnabled(on));

  // The delivery panel: one link and the ways to move it (share-delivery-parity). It
  // opens the moment a link exists, the way the server's does, and again from the link's own
  // row. Creating one used to end at a row in a list, which is the gap the commander
  // named 「app里创建share link的体验跟menubar差得比较远」.
  const [deliver, setDeliver] = useState<{label: string; url: string} | null>(null);
  const [newLinkOpen, setNewLinkOpen] = useState(false);

  const linkURL = (code: string, token: string): string => {
    const base = (mac?.url ?? '').replace(/\/+$/, '');
    return code ? `${base}#code=${code}` : `${base}/#g=${token}`;
  };

  const newLink = () => {
    setNewLinkOpen(true);
  };

  const confirmNewLink = async (label: string) => {
    setNewLinkOpen(false);
    // Inherit the current global template so a fresh link isn't wide-open;
    // the owner then tailors it per-pane below.
    const made = await run(() => client.shareNew(label, cfg?.view_panes ?? [], cfg?.panes ?? []));
    if (made && mac) setDeliver({label, url: linkURL(made.code, made.token)});
  };

  // openDelivery re-fetches the link and opens the panel on it. A Mac on a serve from
  // before codes existed answers with the 64-character token instead, and that link
  // opens the same page, so the panel works either way.
  const openDelivery = async (g: GuestLink) => {
    if (busy) return;
    setBusy(true);
    try {
      const got = await client.shareLink(g.id);
      if (!got || !mac) {
        Alert.alert(zh ? '分享链接' : 'Share link', zh ? '无法获取链接。' : "Couldn't fetch the link.");
        return;
      }
      setDeliver({label: g.label, url: linkURL(got.code, got.token)});
    } catch {
      Alert.alert(zh ? '分享链接' : 'Share link', zh ? '无法获取链接。' : "Couldn't fetch the link.");
    } finally {
      setBusy(false);
    }
  };

  const revoke = (g: GuestLink) =>
    Alert.alert(
      g.label || (zh ? '分享链接' : 'Share link'),
      zh ? '撤销后此链接立即失效。' : 'Revoking disables this link immediately.',
      [
        {text: zh ? '取消' : 'Cancel', style: 'cancel'},
        {text: zh ? '撤销' : 'Revoke', style: 'destructive', onPress: () => run(() => client.revokeShare(g.id))},
      ],
    );

  // Toggle one pane's See/Type on a link (Type ⊆ See enforced by nextLinkScope),
  // then persist the whole per-link scope via share/set.
  const toggleScope = (g: GuestLink, pane: string, facet: 'see' | 'type', on: boolean) => {
    const {view, input} = nextLinkScope(g.viewPanes, g.inputPanes, pane, facet, on);
    run(() => client.shareSet(g.id, view, input));
  };

  const scopeSummary = (g: GuestLink) => grantSummary(g, new Set(panes.map(p => p.pane_id)), zh);

  return (
    <SafeAreaView style={[styles.safe, {backgroundColor: pal.bg}]} edges={['top', 'bottom', 'left', 'right']}>
      <ContentColumn>
        <View style={styles.header}>
          <TouchableOpacity
            onPress={() => navigation.goBack()}
            hitSlop={hit}
            accessibilityRole="button"
            accessibilityLabel={zh ? '返回' : 'Back'}>
            <Text style={[styles.back, {color: pal.fg2}]}>‹ </Text>
          </TouchableOpacity>
          <Text style={[styles.title, {color: pal.fg}]}>{zh ? '分享与配对' : 'Sharing & pairing'}</Text>
          {busy && <LoadingMark style={styles.spinner} color={pal.fg3} />}
        </View>
        {/* Under the title, outside the scroll: a switch far down the page fails where the
            reader can still see it said. */}
        {writeFail && (
          <View testID="share-write-failure" accessibilityRole="alert" style={[styles.failBar, {borderColor: pal.divider}]}>
            <Text style={[styles.failText, {color: StatusColor.waiting}]}>{shareWriteFailureText(writeFail.kind, zh).text}</Text>
            {shareWriteFailureText(writeFail.kind, zh).retry && (
              <TouchableOpacity onPress={writeFail.again} disabled={busy} hitSlop={hit} accessibilityRole="button">
                <Text style={[styles.failRetry, {color: pal.fg}]}>{zh ? '重试' : 'Retry'}</Text>
              </TouchableOpacity>
            )}
          </View>
        )}
        {loadErr && !loadedOnce && (
          <View testID="manage-mac-load-error" accessibilityRole="alert" style={[styles.failBar, {borderColor: pal.divider}]}>
            <Text style={[styles.failText, {color: StatusColor.waiting}]}>
              {zh ? '无法加载分享与设备配置。' : 'Could not load sharing and device settings.'}
            </Text>
            <TouchableOpacity testID="manage-mac-retry" onPress={() => void load()} disabled={busy} hitSlop={hit} accessibilityRole="button">
              <Text style={[styles.failRetry, {color: pal.fg}]}>{zh ? '重试' : 'Retry'}</Text>
            </TouchableOpacity>
          </View>
        )}
      </ContentColumn>

      <ScrollView contentContainerStyle={styles.body}>
        <ContentColumn>
          {/* Server mode: SHOWN, never controlled. Enabling needs an administrator
              password typed at the server, so a remote switch that can only turn it off
              would send you back to the laptop anyway. The radar carries the ambient
              signal (a ring on the connection dot); this states it in words for
              someone who came here to check on the machine. */}
          {srv && (srv.system_disablesleep || srv.state === 'lapsed' || serverModeUnreadable(srv)) && (
            <SettingsGroup title={zh ? '服务器模式' : 'Server mode'} pal={pal}>
              <SettingsRow
                icon="server"
                label={
                  srv.state === 'lapsed'
                    ? zh ? '已失效，合盖将休眠' : 'Lapsed · sleep enabled'
                    : serverModeUnreadable(srv)
                    ? zh ? '无法读取睡眠设置，状态未知' : "Sleep setting unavailable · status unknown"
                    : zh ? '已开启，合盖保持运行' : 'On · lid-closed operation'
                }
                sub={serverModeSub(srv, zh)}
                pal={pal}
                danger={serverModeNeedsAttention(srv)}
              />
            </SettingsGroup>
          )}


          {/* CONSENT — the typing master switch. */}
          <SettingsGroup title={zh ? '分享' : 'Sharing'} pal={pal}>
            <SettingsRow
              icon="share"
              label={zh ? '协作输入' : 'Collaborator input'}
              sub={zh ? '关闭后仅保留已授予的查看权限' : 'Off: existing view permissions remain; input is disabled'}
              pal={pal}
              toggle={!!cfg?.enabled}
              onToggle={setEnabled}
            />
          </SettingsGroup>

          {/* SHARE LINKS — mint, scope, copy, revoke. */}
          <SettingsGroup title={zh ? '分享链接' : 'Share links'} pal={pal}>
            {/* A refusal nobody can see reads as a broken app. The server has always
                turned away a stale grant — the pane ids were made against a tmux that
                has since restarted, so they no longer mean what was picked — but the
                owner's screens showed the scope as if it still worked. */}
            {cfg?.stale && (
              <View style={[styles.staleBar, {borderBottomColor: pal.divider}]}>
                <Text style={[styles.staleText, {color: StatusColor.waiting}]}>
                  {zh
                    ? 'tmux 重启过，这些授权都失效了，链接现在一律被拒。重新勾选一次就能恢复。'
                    : 'tmux restarted, so these grants no longer apply and links are being refused. Re-pick the panes to restore them.'}
                </Text>
              </View>
            )}
            <SettingsRow
              icon="share"
              label={zh ? '新建链接…' : 'New link…'}
              pal={pal}
              chevron
              divider={guests.length > 0}
              onPress={newLink}
            />
            {guests.length === 0 ? (
              <Text style={[styles.empty, {color: pal.fg3}]}>
                {zh ? '暂无分享链接。创建链接以授予访问权限。' : 'No share links. Create a link to grant access.'}
              </Text>
            ) : (
              guests.map((g, idx) => (
                <View key={g.id} style={idx < guests.length - 1 ? {borderBottomColor: pal.divider, borderBottomWidth: StyleSheet.hairlineWidth} : undefined}>
                  <TouchableOpacity style={styles.linkHead} onPress={() => setExpanded(expanded === g.id ? '' : g.id)}>
                    <View style={styles.iconWrap}>
                      <SIcon name="person" size={21} color={pal.fg2} />
                    </View>
                    <View style={styles.flex1}>
                      <Text style={[styles.linkLabel, {color: pal.fg}]} numberOfLines={1}>
                        {g.label || (zh ? '分享链接' : 'Share link')}
                      </Text>
                      <Text style={[styles.linkSub, {color: pal.fg3}]} numberOfLines={1}>
                        {scopeSummary(g)}
                      </Text>
                      {/* WHO used it. The line above says what the link permits; this one
                          says whether anyone walked through it, and from where — the
                          question a grant handed to someone else actually raises. */}
                      <Text style={[styles.linkSub, {color: pal.fg3}]} numberOfLines={1}>
                        {linkUsage(g, zh)}
                      </Text>
                    </View>
                    <Text style={[styles.chev, {color: pal.fg3}]}>{expanded === g.id ? '⌄' : '›'}</Text>
                  </TouchableOpacity>

                  {expanded === g.id && (
                    <View style={styles.editor}>
                      {panes.length === 0 ? (
                        <Text style={[styles.hint, {color: pal.fg3}]}>{zh ? '没有可分享的 tmux 窗格。' : 'No tmux panes to share.'}</Text>
                      ) : (
                        paneGroups(panes).map(grp => [
                          // A SESSION band, the same shape the pane browser uses. Two panes
                          // running the same project truncate to the same words ("api-service
                          // -companion…" twice, indistinguishable) — the session and the id
                          // are what tell them apart, so both are on screen before you grant
                          // anything.
                          <View key={'s:' + grp.session} style={[styles.paneSess, {borderBottomColor: pal.divider}]}>
                            <Text style={[styles.paneSessText, {color: pal.fg2}]} numberOfLines={1}>{grp.session}</Text>
                          </View>,
                          ...grp.panes.map(a => {
                          const see = g.viewPanes.includes(a.pane_id);
                          const type = g.inputPanes.includes(a.pane_id);
                          return (
                            <View key={a.pane_id} style={styles.paneRow}>
                              {/* The id LEADS — the one stable, unique token on the row,
                                  and the only thing that survives a truncated label. */}
                              <Text style={[styles.paneId, {color: pal.fg3}]}>{a.pane_id}</Text>
                              <Text style={[styles.paneName, {color: pal.fg2}]} numberOfLines={1}>
                                {primary(a)}
                              </Text>
                              <View style={styles.facet}>
                                <Text style={[styles.facetLabel, {color: pal.fg3}]}>{zh ? '查看' : 'View'}</Text>
                                <Switch value={see} onValueChange={v => toggleScope(g, a.pane_id, 'see', v)} disabled={busy} />
                              </View>
                              <View style={styles.facet}>
                                <Text style={[styles.facetLabel, {color: pal.fg3}]}>{zh ? '输入' : 'Type'}</Text>
                                <Switch value={type} onValueChange={v => toggleScope(g, a.pane_id, 'type', v)} disabled={busy || !see} />
                              </View>
                            </View>
                          );
                        }),
                        ])
                      )}
                      <View style={styles.linkActions}>
                        {/* One entry, not a menu of hand-off verbs: the panel holds the
                            ways, and which one to use is the owner's call. */}
                        <TouchableOpacity onPress={() => openDelivery(g)} hitSlop={hit}>
                          <Text style={[styles.actionLink, {color: pal.fg}]}>{zh ? '分享链接…' : 'Share link…'}</Text>
                        </TouchableOpacity>
                        <TouchableOpacity onPress={() => revoke(g)} hitSlop={hit}>
                          <Text style={[styles.actionLink, styles.actionDanger]}>{zh ? '撤销' : 'Revoke'}</Text>
                        </TouchableOpacity>
                      </View>
                    </View>
                  )}
                </View>
              ))
            )}
          </SettingsGroup>

          <SettingsGroup title={zh ? '访问记录' : 'Access'} pal={pal}>
            <SettingsRow icon="history" label={zh ? '访问历史' : 'Access history'}
              sub={zh ? '设备、浏览器及其操作记录' : 'Devices, browsers and their requests'}
              pal={pal} chevron onPress={() => navigation.navigate('AccessHistory')} />
          </SettingsGroup>

          {/* PAIRED DEVICES — read-only. Revoking one is a Mac-only operation (B). */}
          <SettingsGroup title={zh ? '已配对设备' : 'Paired devices'} pal={pal}>
            {devices.length === 0 ? (
              <Text style={[styles.empty, {color: pal.fg3}]}>{zh ? '还没有配对设备。' : 'No paired devices yet.'}</Text>
            ) : (
              devices.map((d, idx) => (
                <SettingsRow
                  key={d.id}
                  icon={deviceIcon(d.name, d.platform)}
                  label={displayDeviceName(d.name, d.nameIsCustom)}
                  sub={deviceSub(d.platform, d.lastIP, d.lastSeen, zh)}
                  pal={pal}
                  divider={idx < devices.length - 1}
                />
              ))
            )}
            <Text style={[styles.note, {color: pal.fg3}]}>
              {zh
                ? '配对撤销和远程访问设置仅可在服务器上管理。'
                : 'Manage device revocation and remote access on the server.'}
            </Text>
          </SettingsGroup>
      </ContentColumn>
      </ScrollView>
      <ShareDeliverySheet
        visible={!!deliver}
        label={deliver?.label ?? ''}
        url={deliver?.url ?? ''}
        pal={pal}
        lang={lang}
        onClose={() => setDeliver(null)}
      />
      <TextPromptModal
        visible={newLinkOpen}
        title={zh ? '新建分享链接' : 'New share link'}
        message={zh ? '链接名称（可选）' : 'Link name (optional)'}
        cancelLabel={zh ? '取消' : 'Cancel'}
        confirmLabel={zh ? '创建' : 'Create'}
        pal={pal}
        onCancel={() => setNewLinkOpen(false)}
        onConfirm={confirmNewLink}
        testID="manage-new-link-prompt"
      />
    </SafeAreaView>
  );
}

const hit = {top: 10, bottom: 10, left: 10, right: 10};

const styles = StyleSheet.create({
  safe: {flex: 1},
  flex1: {flex: 1},
  spinner: {marginLeft: 8},
  header: {flexDirection: 'row', alignItems: 'center', paddingHorizontal: 12, paddingVertical: 10},
  back: {fontSize: 28, fontWeight: '300'},
  title: {fontSize: 20, fontWeight: '700'},
  body: {paddingHorizontal: 16, paddingTop: 12, paddingBottom: 28},
  empty: {fontSize: 13, paddingHorizontal: 14, paddingVertical: 12},
  note: {fontSize: 12, paddingHorizontal: 14, paddingVertical: 10, lineHeight: 17},
  hint: {fontSize: 12, paddingVertical: 6},
  linkHead: {flexDirection: 'row', alignItems: 'center', paddingHorizontal: 14, paddingVertical: 13, minHeight: 52},
  iconWrap: {width: 30, alignItems: 'center', marginRight: 8},
  linkLabel: {fontSize: 16},
  staleBar: {paddingHorizontal: 14, paddingVertical: 9, borderBottomWidth: StyleSheet.hairlineWidth},
  failBar: {flexDirection: 'row', alignItems: 'center', gap: 12, marginHorizontal: 16, marginBottom: 8, paddingHorizontal: 12, paddingVertical: 9, borderRadius: 10, borderWidth: StyleSheet.hairlineWidth},
  failText: {flex: 1, fontSize: 13, lineHeight: 18},
  failRetry: {fontSize: 14, fontWeight: '600'},
  staleText: {fontSize: 12, lineHeight: 17},
  linkSub: {fontSize: 12.5, marginTop: 2},
  chev: {fontSize: 20, fontWeight: '300', marginLeft: 8},
  editor: {paddingLeft: 52, paddingRight: 14, paddingBottom: 12},
  paneRow: {flexDirection: 'row', alignItems: 'center', paddingVertical: 6},
  paneId: {width: 34, fontSize: 11, fontFamily: Platform.OS === 'ios' ? 'Menlo' : 'monospace'},
  paneSess: {paddingHorizontal: 14, paddingTop: 9, paddingBottom: 5, borderBottomWidth: StyleSheet.hairlineWidth},
  paneSessText: {fontSize: 11, fontWeight: '700'},
  paneName: {flex: 1, fontSize: 13},
  facet: {flexDirection: 'row', alignItems: 'center', marginLeft: 10},
  facetLabel: {fontSize: 11, marginRight: 4},
  linkActions: {flexDirection: 'row', justifyContent: 'space-between', marginTop: 10, paddingHorizontal: 4},
  actionLink: {fontSize: 14, fontWeight: '500'},
  actionDanger: {color: '#EF4444'},
});

// serverModeSub carries what someone away from their Mac actually needs: how long it
// has been on, and — on battery — how much is left before sleep returns by itself.
function serverModeSub(m: ServerMode, zh: boolean): string {
  const parts: string[] = [];
  // "On for" is a claim only a reading can make.
  if (m.since && m.state !== 'unknown') {
    const mins = Math.max(0, Math.floor(Date.now() / 1000) - m.since) / 60;
    const dur = mins < 60 ? `${Math.floor(mins)}m` : `${Math.floor(mins / 60)}h${Math.floor(mins % 60)}m`;
    parts.push(zh ? `已开启 ${dur}` : `on for ${dur}`);
  }
  if (m.power === 'battery' && m.battery_pct != null) {
    parts.push(zh ? `电池 ${m.battery_pct}% · 到 20% 自动恢复睡眠`
                  : `battery ${m.battery_pct}% · sleep returns at 20%`);
  } else if (m.power === 'ac') {
    parts.push(zh ? '接通电源' : 'on power');
  }
  if (m.state === 'lapsed') parts.push(zh ? '设置已不再生效' : 'the setting is no longer in force');
  else if (!m.guard.healthy) parts.push(zh ? '⚠ 未设置自动恢复睡眠守护' : '⚠ sleep recovery guard is missing');
  return parts.join(' · ');
}
