// SettingsScreen — Moshi-style grouped preferences. Each multi-option setting is
// one row showing its current value + a chevron that opens a PickerSheet (instead
// of a long inline radio list); booleans are inline toggles; sections are labelled
// cards with leading outline icons. Removing the server clears the Keychain and the
// app falls back to Pairing automatically.

import React, {useEffect, useState} from 'react';
import {Alert, AppState, Linking, NativeModules, Platform, ScrollView, StyleSheet, Text, TouchableOpacity, View} from 'react-native';
import {SafeAreaView} from 'react-native-safe-area-context';
import {APP_VERSION as appVersion} from '../version';
import {TestIds} from '../constants/testIds';
import {LangPref} from '../i18n';
import {LiveActivity} from '../native/liveActivity';
import {useApp} from '../state/AppContext';
import {connectionHeading, routeSetting, showRouteRow, statusConnectionDetail} from './connectionGroup';
import {useRouteChoices} from './useRouteChoices';
import {MemoryCopy, describeCopy, fetchCopy, readCopy, shareCopy} from '../state/hqMemory';
import {useAgents} from '../state/AgentsContext';
import {SettingsGroup, SettingsRow, PickerSheet, InfoSheet} from '../ui/SettingsRow';
import {ContentColumn} from '../ui/ContentColumn';
import {WhatsNewModal} from '../ui/WhatsNewModal';
import {MOBILE_RELEASE_NOTES as RELEASE_NOTES} from '../platformReleaseNotes';
import {diagBuffer} from '../diag';
import {countProblems, describeRecord} from '../diag/lines';

type PickerKind = 'lang' | 'theme' | 'mode' | null;

export function SettingsScreen({navigation}: any) {
  const {t, lang, pal, langPref, setLangPref, mac, servers, removeServer, pushEnabled, setPushEnabled, pushKinds, setPushKinds, returnSends, setReturnSends, defaultDetailMode, setDefaultDetailMode, themePref, setThemePref} =
    useApp();
  const {isGuest, conn, client} = useAgents();
  const {routes, loading: routesLoading, error: routesError, load: refreshRoutes} = useRouteChoices(client, conn === 'live' && !isGuest);
  useEffect(() => navigation.addListener?.('focus', () => void refreshRoutes()), [navigation, refreshRoutes]);
  // The phone's copy of HQ's memory. Read on mount so the row states a fact rather than
  // a spinner, and re-read after every act.
  const [memCopy, setMemCopy] = useState<MemoryCopy | null>(null);
  const [memBusy, setMemBusy] = useState(false);
  useEffect(() => {
    readCopy().then(setMemCopy);
  }, []);
  const fetchMemory = async () => {
    if (!mac) return;
    setMemBusy(true);
    const {copy, error} = await fetchCopy(mac.url, mac.token, lang === 'zh');
    setMemBusy(false);
    if (error) {
      // Loudly. A silent failure on a backup screen would leave you believing you have
      // a copy you do not have, which is worse than having none.
      Alert.alert(
        lang === 'zh' ? '没能取回' : 'Could not fetch it',
        error,
      );
      return;
    }
    setMemCopy(copy ?? null);
  };
  const shareMemory = () => {
    if (!memCopy) return;
    shareCopy(memCopy).catch(() => Alert.alert(lang === 'zh' ? '导出失败' : 'Export failed', lang === 'zh' ? '请重试。' : 'Please try again.'));
  };

  const [liveActivityOn, setLiveActivityOn] = useState<boolean | null>(null);
  useEffect(() => {
    if (Platform.OS !== 'ios') return;
    let live = true;
    const refresh = () => {
      void LiveActivity.areEnabled().then(enabled => {
        if (live) setLiveActivityOn(enabled);
      }).catch(() => {
        if (live) setLiveActivityOn(false);
      });
    };
    refresh();
    const sub = AppState.addEventListener('change', state => {if (state === 'active') refresh();});
    return () => {live = false; sub.remove();};
  }, []);

  const [androidPush, setAndroidPush] = useState('loading');
  useEffect(() => {
    if (Platform.OS !== 'android') return;
    let live = true;
    const refresh = () => {void NativeModules.PushNotifications?.status().then((value: {reason?: string}) => {
      if (live) setAndroidPush(value.reason ?? 'not-configured');
    }).catch(() => {if (live) setAndroidPush('not-configured');});};
    refresh();
    const sub = AppState.addEventListener('change', state => {if (state === 'active') refresh();});
    return () => {live = false; sub.remove();};
  }, []);
  const pushUnavailable = Platform.OS === 'android' && androidPush !== 'loading' && androidPush !== 'ready';
  const pushAllKindsOff = pushEnabled && !pushUnavailable && !pushKinds.waiting && !pushKinds.done;
  const pushExplanation = androidPush === 'not-configured'
    ? (lang === 'zh' ? '此安装包尚未配置 Android 推送' : 'Android push is not configured in this build')
    : androidPush === 'google-services-unavailable'
    ? (lang === 'zh' ? '此设备没有可用的 Google Play 服务' : 'Google Play services are unavailable on this device')
    : (lang === 'zh' ? '请在系统设置中允许 gtmux 通知' : 'Allow gtmux notifications in System Settings');

  // The diagnostics buffer (src/diag) is a PAGE now, not three rows here. This screen
  // keeps only what the row has to say: how much is in there, and whether any of it is a
  // problem, which is the one thing that should pull the eye down to it.
  const [diagStats, setDiagStats] = useState(diagBuffer.stats());
  const [diagProblems, setDiagProblems] = useState(0);
  const refreshDiag = () => {
    setDiagStats(diagBuffer.stats());
    setDiagProblems(countProblems(diagBuffer.entries()));
  };
  // Re-read on every focus: the record grows while you are elsewhere in the app, and
  // coming back from the page itself may have cleared it.
  useEffect(() => {
    refreshDiag();
    return navigation.addListener?.('focus', refreshDiag);
  }, [navigation]);

  const [picker, setPicker] = useState<PickerKind>(null);
  const [whatsNew, setWhatsNew] = useState(false);
  const [hqInfo, setHqInfo] = useState(false);

  const routeDisplay = routeSetting(routes, mac?.route, routesLoading, routesError, conn === 'live', lang === 'zh');

  const langs: {key: LangPref; label: string}[] = [
    {key: 'system', label: t('system')},
    {key: 'en', label: 'English'},
    {key: 'zh', label: '中文'},
  ];
  const themes: {key: 'system' | 'light' | 'dark'; label: string}[] = [
    {key: 'system', label: t('system')},
    {key: 'light', label: lang === 'zh' ? '浅色' : 'Light'},
    {key: 'dark', label: lang === 'zh' ? '深色' : 'Dark'},
  ];
  const detailModes: {key: 'chat' | 'terminal'; label: string; sub?: string}[] = [
    {key: 'terminal', label: lang === 'zh' ? '终端' : 'Terminal', sub: lang === 'zh' ? '完整 TUI' : 'Full TUI'},
    {key: 'chat', label: lang === 'zh' ? '对话' : 'Chat', sub: lang === 'zh' ? '当前屏幕概览 + 审批卡' : 'Glance + approval card'},
  ];

  const labelOf = <T extends string>(arr: {key: T; label: string}[], k: T) => arr.find(o => o.key === k)?.label ?? '';

  // What the connection row says under the server's name: the state first, then where it
  // is reached, because "connected" and "offline" are the two words that decide whether
  // anything else on this screen matters.
  const connWord =
    conn === 'live'
      ? lang === 'zh'
        ? '已连接'
        : 'Connected'
      : conn === 'connecting'
      ? lang === 'zh'
        ? '连接中'
        : 'Connecting'
      : conn === 'unauthorized'
      ? lang === 'zh'
        ? '没有权限'
        : 'Not authorized'
      : lang === 'zh'
      ? '离线'
      : 'Offline';

  // The row's right-hand value is a VALUE: how big and how old, or a word when there is
  // no copy. The sentence explaining what to do stays in the subtitle, where a sentence
  // belongs — in the value slot it ran into the label on both languages.
  const copyValue = memCopy
    ? describeCopy(memCopy, Math.floor(Date.now() / 1000), lang === 'zh')
    : lang === 'zh'
    ? '还没有'
    : 'None yet';

  const confirmRemove = () =>
    mac &&
    Alert.alert(mac.name, t('removeServerQ'), [
      {text: t('cancel'), style: 'cancel'},
      {text: t('removeMac'), style: 'destructive', onPress: () => {
        removeServer(mac.url).catch(() => Alert.alert(t('removeServerFailed')));
      }},
    ]);

  return (
    <SafeAreaView style={[styles.safe, {backgroundColor: pal.bg}]} edges={['top', 'bottom', 'left', 'right']}>
      {/* The title rides in the same column as the rows: on iPad the page is centred,
          and a header outside the column sits alone at the far left of the screen. */}
      <ContentColumn>
        <View style={styles.header}>
          <TouchableOpacity
            style={styles.backBtn}
            onPress={() => navigation.goBack()}
            hitSlop={hit}
            accessibilityRole="button"
            accessibilityLabel={lang === 'zh' ? '返回' : 'Back'}>
            <Text style={[styles.back, {color: pal.fg2}]}>‹</Text>
          </TouchableOpacity>
          <Text style={[styles.title, {color: pal.fg}]}>{t('settings')}</Text>
        </View>
      </ContentColumn>

      <ScrollView contentContainerStyle={styles.body}>
        <ContentColumn>
        {/* CONNECTION */}
        <SettingsGroup title={connectionHeading(mac, lang === 'zh')} pal={pal}>
          {/* The group IS the connection now: the server's name heads it and these rows are
              its properties. "MacBook Pro · Connected · Shanghai" beside "Route ·
              Shanghai" read as siblings while they are two different questions — which
              Mac, and how I reach it (openspec/changes/phone-moves-the-route). */}
          <SettingsRow
            icon="info"
            label={lang === 'zh' ? '状态' : 'Status'}
            value={connWord}
            sub={statusConnectionDetail(mac?.route, mac?.url, isGuest, lang === 'zh')}
            pal={pal}
            divider={!isGuest}
          />
          {/* Owners always have a route entry: loading or failure must not hide a setting. */}
          {showRouteRow(isGuest) && (
            <SettingsRow
              icon="globe"
              label={lang === 'zh' ? '线路' : 'Route'}
              value={routeDisplay.value}
              sub={routeDisplay.hint}
              pal={pal}
              chevron={conn === 'live'}
              divider
              onPress={conn === 'live' ? () => navigation.navigate('Route') : undefined}
            />
          )}
          {/* Manage THIS Mac's sharing (owner-remote-admin, decision B): owner-only,
              hidden for a guest connection so no control ever 403s. */}
          {!isGuest && (
            <SettingsRow
              icon="share"
              label={lang === 'zh' ? '分享与配对' : 'Sharing & pairing'}
              sub={lang === 'zh' ? '分享链接、已配对设备' : 'Share links and paired devices'}
              pal={pal}
              chevron
              onPress={() => navigation.navigate('ManageMac')}
            />
          )}
        </SettingsGroup>

        {/* WHICH Mac is a different question from how this connection reaches it, so it
            lives in its own group rather than as a fourth row above. */}
        <SettingsGroup title={lang === 'zh' ? '我的服务器' : 'My servers'} pal={pal}>
          <SettingsRow
            icon="swap"
            label={lang === 'zh' ? '换一台服务器' : 'Switch server'}
            value={servers.length > 1 ? String(servers.length) : undefined}
            pal={pal}
            chevron
            onPress={() => navigation.navigate('Servers')}
          />
        </SettingsGroup>

        <SettingsGroup title={lang === 'zh' ? '外观' : 'Appearance'} pal={pal}>
          <SettingsRow testID={TestIds.settings.appearance} icon="palette" label={lang === 'zh' ? '配色模式' : 'Color scheme'}
            sub={lang === 'zh' ? '用于应用和对话界面' : 'Used throughout the app and chat'}
            value={labelOf(themes, themePref)} pal={pal} chevron onPress={() => setPicker('theme')} />
        </SettingsGroup>

        {/* TERMINAL */}
        <SettingsGroup title={lang === 'zh' ? '终端' : 'Terminal'} pal={pal}>
          <SettingsRow
            testID={TestIds.settings.defaultMode}
            icon="layout"
            label={lang === 'zh' ? '默认模式' : 'Default mode'}
            value={labelOf(detailModes, defaultDetailMode)}
            pal={pal}
            chevron
            divider
            onPress={() => setPicker('mode')}
          />
          <SettingsRow
            icon="return"
            label={lang === 'zh' ? '回车发送' : Platform.OS === 'android' ? 'Send on Enter' : 'Send on Return'}
            sub={lang === 'zh'
              ? '关闭后回车换行，使用发送按钮提交'
              : Platform.OS === 'android'
              ? 'Off: Enter inserts a newline; use the Send button'
              : 'Off: Return inserts a newline; use the Send button'}
            pal={pal}
            toggle={returnSends}
            onToggle={setReturnSends}
          />
        </SettingsGroup>

        {/* NOTIFICATIONS — owner-only: a guest doesn't receive the host's alerts. */}
        {!isGuest && (
        <SettingsGroup title={lang === 'zh' ? '通知' : 'Notifications'} pal={pal}>
          <SettingsRow icon="bell" label={t('push')}
            sub={
              pushUnavailable
                ? pushExplanation
                : pushAllKindsOff
                ? (lang === 'zh' ? '所有提醒分类已关闭，当前不会推送通知' : 'All alert types are off; no notifications will be sent')
                : lang === 'zh'
                ? '可在服务器列表选择通知来源'
                : 'Choose notification sources in Servers'
            }
            pal={pal} toggle={pushEnabled && !pushUnavailable} toggleDisabled={pushUnavailable} onToggle={setPushEnabled} divider />
          <SettingsRow
            inset
            label={lang === 'zh' ? '待处理提醒' : 'Input requests'}
            sub={lang === 'zh' ? '会话需要输入、确认或出错时通知' : 'Notify when a session needs input, confirmation, or errors'}
            pal={pal}
            toggle={pushEnabled && !pushUnavailable && pushKinds.waiting}
            toggleDisabled={!pushEnabled || pushUnavailable}
            disabledReason={pushUnavailable ? pushExplanation : lang === 'zh' ? '先开启推送通知' : 'Enable push notifications first'}
            onToggle={v => setPushKinds({...pushKinds, waiting: v})}
            divider
          />
          <SettingsRow
            inset
            label={lang === 'zh' ? '本轮结束' : 'Turn completion'}
            sub={lang === 'zh' ? '会话本轮成功结束时通知' : 'Notify when a session completes a turn successfully'}
            pal={pal}
            toggle={pushEnabled && !pushUnavailable && pushKinds.done}
            toggleDisabled={!pushEnabled || pushUnavailable}
            disabledReason={pushUnavailable ? pushExplanation : lang === 'zh' ? '先开启推送通知' : 'Enable push notifications first'}
            onToggle={v => setPushKinds({...pushKinds, done: v})}
            divider={Platform.OS === 'ios' || (Platform.OS === 'android' && (androidPush === 'permission-denied' || androidPush === 'ready'))}
          />
          {Platform.OS === 'ios' && (
            <SettingsRow
              testID={TestIds.settings.liveActivity}
              icon="sparkle"
              label={lang === 'zh' ? '实时活动' : 'Live Activity'}
              value={
                liveActivityOn === null
                  ? undefined
                  : liveActivityOn
                  ? (lang === 'zh' ? '已开启' : 'On')
                  : (lang === 'zh' ? '系统设置中已关闭' : 'Off in System Settings')
              }
              sub={lang === 'zh' ? '在锁屏与灵动岛显示会话进展，前往系统设置管理' : 'Show live session progress on Lock Screen & Dynamic Island in System Settings'}
              pal={pal}
              chevron
              onPress={() => { void Linking.openSettings(); }}
            />
          )}
          {Platform.OS === 'android' && (androidPush === 'permission-denied' || androidPush === 'ready') && (
            <SettingsRow
              testID={TestIds.settings.androidNotifSettings}
              icon="info"
              label={
                androidPush === 'permission-denied'
                  ? (lang === 'zh' ? '系统通知设置' : 'System notification settings')
                  : (lang === 'zh' ? '通知渠道与常驻状态' : 'Notification channels & live status')
              }
              sub={
                androidPush === 'permission-denied'
                  ? (lang === 'zh' ? '前往系统设置开启通知权限' : 'Open System Settings to allow notifications')
                  : (lang === 'zh' ? '在系统设置中调整渠道声音、横幅与常驻通知' : 'Manage channels, alerts, and live status in System Settings')
              }
              pal={pal}
              chevron
              onPress={() => { void Linking.openSettings(); }}
            />
          )}
        </SettingsGroup>
        )}

        {/* GENERAL */}
        <SettingsGroup title={lang === 'zh' ? '通用' : 'General'} pal={pal}>
          <SettingsRow testID={TestIds.settings.language} icon="globe" label={t('language')} value={labelOf(langs, langPref)} pal={pal} chevron onPress={() => setPicker('lang')} />
        </SettingsGroup>

        {/* THE SUPERVISOR'S MEMORY — owner only. It is the board, the knowledge base and
            the operator's LOCAL.md in one file; a guest link is for watching a pane. */}
        {!isGuest && mac && (
          <SettingsGroup
            title={lang === 'zh' ? '备份与迁移' : 'Backup and migration'}
            pal={pal}
            onInfo={() => setHqInfo(true)}
            infoLabel={lang === 'zh' ? '备份与迁移说明' : 'About backup and migration'}>
            <SettingsRow
              icon="copy"
              label={lang === 'zh' ? '本地副本' : 'Local copy'}
              sub={
                memBusy
                  ? lang === 'zh'
                    ? '正在下载…'
                    : 'Downloading…'
                  : memCopy
                  ? lang === 'zh'
                    ? '更新本地副本'
                    : 'Update the local copy'
                  : lang === 'zh'
                  ? '从服务器下载副本'
                  : 'Download a copy from the server'
              }
              value={copyValue}
              pal={pal}
              divider
              onPress={memBusy ? undefined : fetchMemory}
            />
            {/* Said out loud, because iOS will not let the app verify it: the file is
                included in the iPhone's backup, and there is no API for whether that
                backup ran. Sharing it somewhere yourself is the version you can check. */}
            <SettingsRow
              icon="share"
              label={lang === 'zh' ? '导出副本' : 'Export copy'}
              sub={
                memCopy
                  ? lang === 'zh'
                    ? '导出的文件未加密，请妥善保存'
                    : 'The exported file is unencrypted; store it securely'
                  : lang === 'zh'
                  ? '请先下载本地副本'
                  : 'Download a local copy first'
              }
              pal={pal}
              chevron={!!memCopy}
              onPress={memCopy ? shareMemory : undefined}
            />
          </SettingsGroup>
        )}

        {/* ABOUT AND DIAGNOSTICS — version, changelog, and local diagnostic record. */}
        <SettingsGroup title={lang === 'zh' ? '关于与诊断' : 'About & diagnostics'} pal={pal}>
          <SettingsRow icon="info" label={t('version')} value={appVersion} pal={pal} divider />
          {/* The same notes the update popup showed, on demand — `gtmux whatsnew` has
              always been readable again after the fact, and a changelog you can only
              see once is a changelog you cannot go back to. */}
          <SettingsRow
            icon="sparkle"
            label={lang === 'zh' ? '更新内容' : "What's new"}
            pal={pal}
            chevron
            divider
            onPress={() => setWhatsNew(true)}
          />
          <SettingsRow
            testID={TestIds.settings.diag}
            icon="phone"
            label={lang === 'zh' ? '诊断记录' : 'Diagnostic record'}
            value={describeRecord(diagStats, diagProblems, lang === 'zh')}
            pal={pal}
            chevron
            onPress={() => navigation.navigate('Diag')}
          />
        </SettingsGroup>

        {/* DESTRUCTIVE — isolated in its own bottom card naming the active server so an
            accidental tap near diagnostics is impossible. */}
        {mac && (
          <SettingsGroup pal={pal}>
            <SettingsRow
              testID={TestIds.settings.removeServer}
              icon="trash"
              label={lang === 'zh' ? `移除 ${mac.name}` : `Remove ${mac.name}`}
              danger
              pal={pal}
              onPress={confirmRemove}
            />
          </SettingsGroup>
        )}

        </ContentColumn>
      </ScrollView>

      {/* Settings opens the FULL history expanded — someone who navigated here asked for
          it, so folding it behind another tap would only be in the way. */}
      <WhatsNewModal
        visible={whatsNew}
        entries={RELEASE_NOTES}
        pal={pal}
        lang={lang}

        onClose={() => setWhatsNew(false)}
      />

      <InfoSheet
        visible={hqInfo}
        pal={pal}
        onClose={() => setHqInfo(false)}
        doneLabel={lang === 'zh' ? '好' : 'Done'}
        title={lang === 'zh' ? 'HQ 保存的内容' : 'What HQ saves'}
        lead={
          lang === 'zh'
            ? '这些内容保存在服务器上，供 HQ 持续使用。它们的用途和更新方式各不相同。'
            : 'These live on your server for HQ to use across conversations. Each has a different purpose and owner.'
        }
        items={
          lang === 'zh'
            ? [
                {label: '当前进展', body: 'HQ 汇总这台服务器的会话和待办，随进展更新。'},
                {label: '知识库', body: 'HQ 保存的事实、经验及其来源。'},
                {label: '你的要求', body: '你给 HQ 的长期偏好和边界，保存在 LOCAL.md；升级不会覆盖。'},
                {label: 'gtmux 的规则', body: 'HQ 默认的工作方式，保存在 AGENTS.md，随 gtmux 更新；你的要求优先。'},
              ]
            : [
                {label: 'Current work', body: 'HQ’s view of sessions and open tasks on this server, updated as work changes.'},
                {label: 'Saved knowledge', body: 'Facts and lessons HQ has kept, with their sources.'},
                {label: 'Your instructions', body: 'Your lasting preferences and limits, kept in LOCAL.md. Updates do not overwrite them.'},
                {label: 'gtmux instructions', body: 'How HQ works by default, kept in AGENTS.md and updated with gtmux. Your instructions take priority.'},
              ]
        }
        note={
          lang === 'zh'
            ? '当前设备保存的是上次获取的副本。App 无法确认系统备份是否完成。你也可以导出副本；导出的档案未加密，请妥善保存。'
            : 'This device keeps the last copy you fetched. The app cannot confirm that a device backup ran. You can export the copy; the exported archive is unencrypted, so store it securely.'
        }
      />

      <PickerSheet visible={picker === 'lang'} title={t('language')} options={langs} selected={langPref} pal={pal} onSelect={setLangPref} onClose={() => setPicker(null)} />
      <PickerSheet visible={picker === 'theme'} title={lang === 'zh' ? '外观' : 'Appearance'} options={themes} selected={themePref} pal={pal} onSelect={setThemePref} onClose={() => setPicker(null)} />
      <PickerSheet visible={picker === 'mode'} title={lang === 'zh' ? '默认模式' : 'Default mode'} options={detailModes} selected={defaultDetailMode} pal={pal} onSelect={setDefaultDetailMode} onClose={() => setPicker(null)} />
    </SafeAreaView>
  );
}

const hit = {top: 10, bottom: 10, left: 10, right: 10};

const styles = StyleSheet.create({
  safe: {flex: 1},
  header: {flexDirection: 'row', alignItems: 'center', paddingHorizontal: 12, paddingVertical: 6},
  backBtn: {minWidth: 44, minHeight: 44, justifyContent: 'center', alignItems: 'flex-start', paddingLeft: 4},
  back: {fontSize: 28, fontWeight: '300', lineHeight: 30},
  title: {fontSize: 20, fontWeight: '700'},
  body: {paddingHorizontal: 16, paddingTop: 12, paddingBottom: 28},
});
