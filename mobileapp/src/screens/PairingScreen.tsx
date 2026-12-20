// PairingScreen — progressive onboarding and host pairing.
// First run starts on a calm Welcome Hero (Get Started, View demo, quick prefs).
// Returning users adding another host jump directly to Step 2 (Connect to Host)
// inside a bottom-docked rounded sheet (portrait phone) or centered floating card
// (iPad / wide / compact landscape).

import React, {useCallback, useEffect, useRef, useState} from 'react';
import {
  BackHandler,
  KeyboardAvoidingView,
  Platform,
  ScrollView,
  StyleSheet,
  Text,
  TextInput,
  TouchableOpacity,
  useWindowDimensions,
  View,
} from 'react-native';
import {SafeAreaView} from 'react-native-safe-area-context';
import {GtmuxClient} from '../api/client';
import {ThemePref, useApp} from '../state/AppContext';
import {LangPref} from '../i18n';
import {
  EnrollError,
  PairedMac,
  enrollAndSave,
  normalizeHost,
  parsePairingQR,
  redeemShareCodeAndSave,
} from '../pairing/qr';
import {
  GuidePlatform,
  OnboardingStep,
  canSubmitManual,
  detectPastedLink,
  initialOnboardingStep,
  stepBack,
} from '../pairing/onboardingFlow';
import {checkServer} from '../pairing/deadline';
import {deviceLabel} from '../pairing/deviceName';
import {BrandMark} from '../ui/BrandMark';
import {LoadingMark} from '../ui/LoadingMark';
import {BRAND, StatusColor} from '../ui/theme';
import {
  CheckIcon,
  ChevronLeftIcon,
  CloseIcon,
  GearIcon,
  PlayCircleIcon,
  QrIcon,
  ServerIcon,
} from '../ui/OnboardingIcons';
import {ScanScreen} from './ScanScreen';
import {OnboardingSetupGuide} from './OnboardingSetupGuide';
import {TestIds} from '../constants/testIds';

// A share link's code as `gtmux share new` prints it: eight letters and digits in two
// groups of four, with or without the dash (internal/server/sharecode.go). A token may
// have this shape too (`serve --token` takes any text), so it only decides what to try
// after the token is refused.
const SHARE_CODE = /^[0-9a-z]{4}-?[0-9a-z]{4}$/i;

// thisDeviceLabel names this phone in the server's device roster (so you can tell devices
// apart and revoke the right one). The rule lives in pairing/deviceName so it can be
// tested off-device; here we only read what the platform knows about itself.
function thisDeviceLabel(): string {
  const c = Platform.constants as any;
  return deviceLabel(Platform.OS, c?.interfaceIdiom);
}

export function PairingScreen({
  onCancel,
  onDemo,
  onPaired,
  firstRun,
}: {
  onCancel?: () => void;
  onDemo?: () => void;
  onPaired?: () => void;
  firstRun?: boolean;
} = {}) {
  const app = useApp();
  const {t, pal, pair, lang, activeUrl} = app;
  const langPref: LangPref = app.langPref ?? 'system';
  const themePref: ThemePref = app.themePref ?? 'system';
  const setLangPref = app.setLangPref;
  const setThemePref = app.setThemePref;
  const isFirstRun = firstRun ?? !onCancel;

  const {width, height} = useWindowDimensions();
  const isCardLayout = width >= 600 || height < 500;

  const [step, setStep] = useState<OnboardingStep>(() => initialOnboardingStep(isFirstRun));
  const [guidePlatform, setGuidePlatform] = useState<GuidePlatform | null>(null);
  const [quickPrefsOpen, setQuickPrefsOpen] = useState(false);
  const [host, setHost] = useState('');
  const [token, setToken] = useState('');
  const [customName, setCustomName] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [saving, setSaving] = useState(false);

  const scanEpoch = useRef(0);
  const scanSession = scanEpoch.current;
  const operation = useRef(0);
  const running = useRef(false);
  const alive = useRef(true);
  const active = useRef(activeUrl);
  active.current = activeUrl;
  const pendingSave = useRef<PairedMac | null>(null);

  useEffect(() => {
    alive.current = true;
    return () => { alive.current = false; };
  }, []);

  useEffect(() => {
    // Even switching away and back cancels the original target's pending response.
    operation.current++;
    running.current = false;
    pendingSave.current = null;
    setBusy(false);
    setSaving(false);
  }, [activeUrl]);

  const cancel = useCallback(() => {
    scanEpoch.current++;
    operation.current++;
    running.current = false;
    pendingSave.current = null;
    onCancel?.();
  }, [onCancel]);

  const handleBack = useCallback((): boolean => {
    if (quickPrefsOpen) {
      setQuickPrefsOpen(false);
      return true;
    }
    if (saving) return true;
    const res = stepBack(step, isFirstRun, guidePlatform !== null);
    if (res.closeGuide) {
      setGuidePlatform(null);
      return true;
    }
    if (res.nextStep) {
      if (step === 'qr') scanEpoch.current++;
      setError('');
      setStep(res.nextStep);
      return true;
    }
    if (res.dismiss && onCancel) {
      cancel();
      return true;
    }
    return false;
  }, [quickPrefsOpen, saving, step, isFirstRun, guidePlatform, onCancel, cancel]);

  useEffect(() => {
    if (!BackHandler || typeof BackHandler.addEventListener !== 'function') return;
    const sub = BackHandler.addEventListener('hardwareBackPress', handleBack);
    return () => sub?.remove?.();
  }, [handleBack]);

  // One admission gate for camera callbacks, manual taps and retries. React state
  // alone cannot lock two callbacks delivered before the next render.
  const run = async (
    work: (save: (m: PairedMac) => Promise<void>, current: () => boolean) => Promise<void>,
    share = false,
  ) => {
    if (running.current || !alive.current) return;
    running.current = true;
    const id = ++operation.current;
    const origin = active.current;
    const current = () => alive.current && operation.current === id && active.current === origin;
    setBusy(true);
    setError('');
    const save = async (m: PairedMac) => {
      if (!current()) return;
      pendingSave.current = m;
      setSaving(true);
      try {
        // Check again when the serialized Keychain transaction starts. A previous
        // write may still be finishing when the user changes their target.
        await pair(m, current);
        pendingSave.current = null;
        if (alive.current && operation.current === id) onPaired?.();
      } catch {
        throw new Error('pairSaveFailed');
      } finally {
        if (alive.current && operation.current === id) setSaving(false);
      }
    };
    try {
      await work(save, current);
    } catch (e: any) {
      if (!current()) return;
      if (e?.message === 'pairSaveFailed') {
        setError(t('pairSaveFailed'));
      } else if (e instanceof EnrollError) {
        setError(t(e.kind === 'unreachable' ? 'enrollUnreachable'
          : e.kind === 'tunnelDown' ? (share ? 'shareMacDown' : 'enrollTunnelDown')
          : e.kind === 'noToken' ? (share ? 'shareNoToken' : 'enrollNoToken')
          : share ? (e.status === 429 ? 'shareTooMany' : 'shareRefused') : 'enrollCodeInvalid'));
      } else {
        setError(t('badToken'));
      }
    } finally {
      if (operation.current === id) {
        running.current = false;
        if (alive.current) setBusy(false);
      }
    }
  };

  const applyCustomName = (m: PairedMac, preferred: string): PairedMac => {
    const trimmed = preferred.trim();
    if (!trimmed) return m;
    const serverOwnName = m.macName || (m.name && m.name !== trimmed ? m.name : undefined);
    return {
      ...m,
      name: trimmed,
      ...(serverOwnName ? {macName: serverOwnName} : {}),
    };
  };

  const connectWith = (
    base: string,
    tok: string,
    name: string,
    scope: 'owner' | 'guest' = 'owner',
    maybeCode = false,
    preferredName = '',
  ) =>
    run(async (save, current) => {
      const found = await checkServer(new GtmuxClient(base, tok));
      if (!current()) return;
      if (found === 'ok') {
        await save(applyCustomName({url: base, token: tok, name, scope}, preferredName));
      } else if (found === 'rejected' && maybeCode) {
        await redeemShareCodeAndSave(
          {kind: 'guestCode', url: base, code: tok, name},
          thisDeviceLabel(),
          m => save(applyCustomName(m, preferredName)),
        );
      } else {
        setError(t(found === 'unreachable' ? 'cantReach' : 'badToken'));
      }
    }, maybeCode);

  const connect = () => {
    if (running.current) return;
    // A code already redeemed must never be submitted again merely because the
    // Keychain was locked. Retry saving the issued credential in this sheet.
    const pending = pendingSave.current;
    if (pending) {
      void run(save => save(pending));
      return;
    }
    const preferred = customName.trim();
    const detected = detectPastedLink(host);
    if (detected) {
      const parsed = detected.parsed;
      if (parsed.kind === 'guestCode') {
        void run(
          save => redeemShareCodeAndSave(parsed, thisDeviceLabel(), m => save(applyCustomName(m, preferred))),
          true,
        );
        return;
      }
      if (parsed.kind === 'guest') {
        void connectWith(parsed.url, parsed.token, parsed.name, 'guest', false, preferred);
        return;
      }
      if (parsed.kind === 'paired') {
        void connectWith(parsed.url, parsed.token, parsed.name, 'owner', false, preferred);
        return;
      }
      void run(
        save => enrollAndSave(parsed, thisDeviceLabel(), m => save(applyCustomName(m, preferred))),
      );
      return;
    }
    const base = normalizeHost(host);
    if (!base || !token.trim()) {
      setError(t(!base ? 'pairNeedAddress' : 'pairNeedToken'));
      return;
    }
    void connectWith(
      base,
      token.trim(),
      base.replace(/^https?:\/\//, ''),
      'owner',
      SHARE_CODE.test(token.trim()),
      preferred,
    );
  };

  const onScanned = (raw: string) => {
    if (running.current || !alive.current) return;
    setGuidePlatform(null);
    setStep('choose');
    let res;
    try {
      res = parsePairingQR(raw);
    } catch {
      setError(t('pairInvalidQR'));
      return;
    }
    // A deliberate new scan replaces a failed save's retry target.
    pendingSave.current = null;
    if (res.kind === 'paired' || res.kind === 'guest') {
      void connectWith(res.url, res.token, res.name, res.kind === 'guest' ? 'guest' : 'owner');
    } else if (res.kind === 'guestCode') {
      const shared = res;
      void run(save => redeemShareCodeAndSave(shared, thisDeviceLabel(), save), true);
    } else {
      const owner = res;
      void run(save => enrollAndSave(owner, thisDeviceLabel(), save));
    }
  };

  const openQr = () => {
    if (running.current) return;
    setError('');
    setGuidePlatform(null);
    scanEpoch.current++;
    setStep('qr');
  };

  const openManual = () => {
    if (running.current) return;
    if (step === 'qr') scanEpoch.current++;
    setError('');
    setGuidePlatform(null);
    setStep('manual');
  };

  const detected = detectPastedLink(host);
  const manualReady = canSubmitManual(host, token) || Boolean(pendingSave.current);

  const heroContent = (
    <View style={styles.heroCenter}>
      <BrandMark size={60} neutral={pal.fg3} />
      <Text style={[styles.heroBrand, {color: pal.fg3}]}>gtmux</Text>
      <Text style={[styles.heroTitle, {color: pal.fg}]}>
        {lang === 'zh' ? '你的 Agent 舰队，随时掌控。' : 'Your agents, anywhere.'}
      </Text>
      <Text style={[styles.heroSubtitle, {color: pal.fg2}]}>
        {lang === 'zh'
          ? '连接 gtmux 服务器，随时查看并调度你的 Agent 会话。'
          : 'Connect to a gtmux server to monitor and steer your sessions.'}
      </Text>

      {step === 'welcome' && (
        <View style={styles.heroActions}>
          <TouchableOpacity
            testID={TestIds.pairing.getStarted}
            accessibilityRole="button"
            accessibilityLabel={lang === 'zh' ? '开始连接' : 'Get Started'}
            activeOpacity={0.85}
            style={styles.primaryPill}
            onPress={() => {
              setQuickPrefsOpen(false);
              setError('');
              setStep('choose');
            }}>
            <Text style={styles.primaryPillText}>
              {lang === 'zh' ? '开始连接' : 'Get Started'}
            </Text>
          </TouchableOpacity>

          {onDemo && (
            <TouchableOpacity
              disabled={busy}
              onPress={() => { cancel(); onDemo(); }}
              activeOpacity={0.75}
              style={[styles.demoPill, {borderColor: pal.divider, backgroundColor: pal.surface}]}
              accessibilityRole="button"
              accessibilityLabel={lang === 'zh' ? '查看演示' : 'View demo'}>
              <PlayCircleIcon size={17} color={pal.fg2} />
              <Text style={[styles.demoPillText, {color: pal.fg}]}>
                {lang === 'zh' ? '查看演示' : 'View demo'}
              </Text>
            </TouchableOpacity>
          )}
        </View>
      )}
    </View>
  );

  const backButtonLabel =
    step === 'choose' && !isFirstRun
      ? (lang === 'zh' ? '关闭' : 'Close')
      : (lang === 'zh' ? '返回' : 'Back');

  const showCloseGlyph = step === 'choose' && !isFirstRun;

  return (
    <SafeAreaView style={[styles.safe, {backgroundColor: pal.bg}]} testID={TestIds.pairing.screen}>
      {/* Calm Welcome Hero layer — stays visible softly dimmed behind Steps 2 and 3. */}
      <View
        pointerEvents={step === 'welcome' ? 'auto' : 'none'}
        style={[styles.heroLayer, step !== 'welcome' && styles.heroDimmed]}>
        {heroContent}

        {step === 'welcome' && (
          <View style={styles.welcomeFooter}>
            {quickPrefsOpen && (
              <View
                testID="pairing-quick-prefs-sheet"
                style={[styles.quickPrefsCard, {backgroundColor: pal.surface, borderColor: pal.divider}]}>
                <Text style={[styles.quickPrefsLabel, {color: pal.fg2}]}>
                  {lang === 'zh' ? '语言' : 'Language'}
                </Text>
                <View style={styles.prefRow}>
                  {(
                    [
                      ['system', lang === 'zh' ? '跟随系统' : 'System'],
                      ['en', 'English'],
                      ['zh', '中文'],
                    ] as const
                  ).map(([val, label]) => {
                    const activeOpt = langPref === val;
                    return (
                      <TouchableOpacity
                        key={val}
                        testID={`pairing-pref-lang-${val}`}
                        accessibilityRole="button"
                        accessibilityState={{selected: activeOpt}}
                        onPress={() => setLangPref?.(val)}
                        style={[
                          styles.prefChip,
                          {
                            borderColor: activeOpt ? BRAND : pal.divider,
                            backgroundColor: activeOpt ? pal.rowSelected : pal.raised,
                          },
                        ]}>
                        <Text style={[styles.prefChipText, {color: activeOpt ? pal.fg : pal.fg2}]}>
                          {label}
                        </Text>
                      </TouchableOpacity>
                    );
                  })}
                </View>

                <Text style={[styles.quickPrefsLabel, styles.quickPrefsLabelGap, {color: pal.fg2}]}>
                  {lang === 'zh' ? '外观' : 'Appearance'}
                </Text>
                <View style={styles.prefRow}>
                  {(
                    [
                      ['system', lang === 'zh' ? '跟随系统' : 'System'],
                      ['light', lang === 'zh' ? '浅色' : 'Light'],
                      ['dark', lang === 'zh' ? '深色' : 'Dark'],
                    ] as const
                  ).map(([val, label]) => {
                    const activeOpt = themePref === val;
                    return (
                      <TouchableOpacity
                        key={val}
                        testID={`pairing-pref-theme-${val}`}
                        accessibilityRole="button"
                        accessibilityState={{selected: activeOpt}}
                        onPress={() => setThemePref?.(val)}
                        style={[
                          styles.prefChip,
                          {
                            borderColor: activeOpt ? BRAND : pal.divider,
                            backgroundColor: activeOpt ? pal.rowSelected : pal.raised,
                          },
                        ]}>
                        <Text style={[styles.prefChipText, {color: activeOpt ? pal.fg : pal.fg2}]}>
                          {label}
                        </Text>
                      </TouchableOpacity>
                    );
                  })}
                </View>
              </View>
            )}

            <TouchableOpacity
              testID={TestIds.pairing.quickPrefs}
              accessibilityRole="button"
              accessibilityLabel={lang === 'zh' ? '语言与外观' : 'Language and appearance'}
              accessibilityState={{expanded: quickPrefsOpen}}
              hitSlop={hitC}
              activeOpacity={0.75}
              onPress={() => setQuickPrefsOpen(v => !v)}
              style={[
                styles.gearBtn,
                {
                  backgroundColor: pal.surface,
                  borderColor: quickPrefsOpen ? BRAND : pal.divider,
                },
              ]}>
              <GearIcon size={18} color={quickPrefsOpen ? BRAND : pal.fg2} />
            </TouchableOpacity>
          </View>
        )}
      </View>

      {/* Progressive bottom sheet (portrait phone) or centered floating card (iPad / wide / landscape). */}
      {step !== 'welcome' && (
        <KeyboardAvoidingView
          behavior={Platform.OS === 'ios' ? 'padding' : 'height'}
          style={[
            styles.overlay,
            isCardLayout ? styles.overlayCard : styles.overlaySheet,
          ]}>
          <View
            testID="pairing-sheet-container"
            style={[
              styles.sheet,
              isCardLayout ? styles.sheetCard : styles.sheetDocked,
              {backgroundColor: pal.surface, borderColor: pal.divider},
            ]}>
            {!isCardLayout && (
              <View style={styles.grabberWrap}>
                <View style={[styles.grabber, {backgroundColor: pal.divLoud}]} />
              </View>
            )}

            <View style={styles.sheetHeader}>
              {(!showCloseGlyph || onCancel) ? (
                <TouchableOpacity
                  testID={TestIds.pairing.back}
                  onPress={() => { handleBack(); }}
                  disabled={saving}
                  hitSlop={hitC}
                  accessibilityRole="button"
                  accessibilityLabel={backButtonLabel}
                  style={[styles.circleBtn, {backgroundColor: pal.raised, borderColor: pal.divider}]}>
                  {showCloseGlyph ? (
                    <CloseIcon size={18} color={pal.fg2} />
                  ) : (
                    <ChevronLeftIcon size={18} color={pal.fg2} />
                  )}
                </TouchableOpacity>
              ) : (
                <View style={styles.headerSpacer} />
              )}

              <Text style={[styles.sheetTitle, {color: pal.fg}]} numberOfLines={1}>
                {step === 'choose'
                  ? (lang === 'zh' ? '连接主机' : 'Connect to Host')
                  : step === 'qr'
                    ? (lang === 'zh' ? '扫码配对' : 'Pair via QR Code')
                    : (lang === 'zh' ? '添加主机' : 'Add Host')}
              </Text>

              <View style={styles.headerSpacer} />
            </View>

            <ScrollView
              contentContainerStyle={styles.sheetScroll}
              keyboardShouldPersistTaps="handled"
              showsVerticalScrollIndicator={false}>
              {step === 'choose' && (
                <View style={styles.stepContent}>
                  <Text style={[styles.sheetSubtitle, {color: pal.fg2}]}>
                    {lang === 'zh'
                      ? '扫描主机配对码，或手动输入服务器地址。'
                      : 'Scan a pairing QR code or enter your server address.'}
                  </Text>

                  {!!error && (
                    <Text testID={TestIds.pairing.error} style={styles.error}>
                      {error}
                    </Text>
                  )}

                  {pendingSave.current && (
                    <TouchableOpacity
                      testID={TestIds.pairing.connect}
                      accessibilityRole="button"
                      accessibilityLabel={t('pairSaveRetry')}
                      style={[styles.primaryPill, busy && styles.pillBusy]}
                      onPress={connect}
                      disabled={busy}>
                      {busy ? (
                        <LoadingMark color="#fff" highlightColor="#fff" accessible={false} />
                      ) : (
                        <Text style={styles.primaryPillText}>{t('pairSaveRetry')}</Text>
                      )}
                    </TouchableOpacity>
                  )}

                  <TouchableOpacity
                    testID={TestIds.pairing.scan}
                    accessibilityRole="button"
                    accessibilityLabel={lang === 'zh' ? '扫码配对' : 'Pair via QR Code'}
                    activeOpacity={0.85}
                    style={[styles.primaryPill, styles.pillWithIcon, busy && styles.pillBusy]}
                    disabled={busy}
                    onPress={openQr}>
                    {busy && !pendingSave.current ? (
                      <LoadingMark color="#fff" highlightColor="#fff" accessible={false} />
                    ) : (
                      <>
                        <QrIcon size={18} color="#fff" />
                        <Text style={styles.primaryPillText}>
                          {lang === 'zh' ? '扫码配对' : 'Pair via QR Code'}
                        </Text>
                      </>
                    )}
                  </TouchableOpacity>

                  <TouchableOpacity
                    testID={TestIds.pairing.manual}
                    accessibilityRole="button"
                    accessibilityLabel={lang === 'zh' ? '手动输入' : 'Set Up Manually'}
                    activeOpacity={0.78}
                    disabled={busy}
                    onPress={openManual}
                    style={[
                      styles.secondaryPill,
                      {borderColor: pal.divider, backgroundColor: pal.raised},
                      busy && styles.pillBusy,
                    ]}>
                    <Text style={[styles.secondaryPillText, {color: pal.fg}]}>
                      {lang === 'zh' ? '手动输入' : 'Set Up Manually'}
                    </Text>
                  </TouchableOpacity>
                </View>
              )}

              {step === 'qr' && (
                <View style={styles.stepContent}>
                  <Text style={[styles.sheetSubtitle, {color: pal.fg2}]}>
                    {lang === 'zh'
                      ? '将镜头对准「配对设备」或 gtmux pair 显示的二维码。'
                      : 'Point your camera at the QR code from “Pair a device” or gtmux pair.'}
                  </Text>

                  <ScanScreen
                    embedded
                    onClose={() => {
                      scanEpoch.current++;
                      setGuidePlatform(null);
                      setStep('choose');
                    }}
                    onSwitchManual={openManual}
                    onScanned={raw => {
                      if (scanEpoch.current !== scanSession) return;
                      scanEpoch.current++;
                      onScanned(raw);
                    }}
                  />

                  {!!error && (
                    <Text testID={TestIds.pairing.error} style={styles.error}>
                      {error}
                    </Text>
                  )}

                  <OnboardingSetupGuide
                    activePlatform={guidePlatform}
                    onSelectPlatform={setGuidePlatform}
                  />
                </View>
              )}

              {step === 'manual' && (
                <View style={styles.stepContent}>
                  <Text style={[styles.sheetSubtitle, {color: pal.fg2}]}>
                    {lang === 'zh'
                      ? '粘贴完整配对链接，或填写服务器地址与凭证。'
                      : 'Paste a pairing link or enter your server address and token.'}
                  </Text>

                  <Text style={[styles.label, {color: pal.fg2}]}>
                    {lang === 'zh' ? '服务器地址或配对链接' : 'Server Address or Pairing Link'}
                  </Text>
                  <TextInput
                    testID={TestIds.pairing.host}
                    editable={!busy && !pendingSave.current}
                    value={host}
                    onChangeText={setHost}
                    placeholder="https://…/#c=…  or  studio.local:8765"
                    placeholderTextColor={pal.fg3}
                    autoCapitalize="none"
                    autoCorrect={false}
                    keyboardType="url"
                    style={[
                      styles.input,
                      {color: pal.fg, borderColor: pal.divider, backgroundColor: pal.raised},
                    ]}
                  />

                  {detected ? (
                    <View
                      testID="pairing-link-detected"
                      style={[
                        styles.detectedBadge,
                        {borderColor: pal.divider, backgroundColor: pal.raised},
                      ]}>
                      <CheckIcon size={16} color={StatusColor.idle} />
                      <Text style={[styles.detectedText, {color: pal.fg}]}>
                        {detected.kind === 'guest' || detected.kind === 'guestCode'
                          ? (lang === 'zh' ? '已识别分享链接' : 'Share link detected')
                          : (lang === 'zh' ? '已识别配对链接' : 'Pairing link detected')}
                      </Text>
                    </View>
                  ) : (
                    <>
                      <Text style={[styles.label, {color: pal.fg2}]}>
                        {lang === 'zh' ? 'Token 或分享码' : 'Token or Share Code'}
                      </Text>
                      <TextInput
                        testID={TestIds.pairing.token}
                        editable={!busy && !pendingSave.current}
                        value={token}
                        onChangeText={setToken}
                        placeholder="serve-token"
                        placeholderTextColor={pal.fg3}
                        autoCapitalize="none"
                        autoCorrect={false}
                        secureTextEntry
                        style={[
                          styles.input,
                          {color: pal.fg, borderColor: pal.divider, backgroundColor: pal.raised},
                        ]}
                      />
                    </>
                  )}

                  <Text style={[styles.label, {color: pal.fg2}]}>
                    {lang === 'zh' ? '主机名称（可选）' : 'Host Name'}
                  </Text>
                  <View
                    style={[
                      styles.nameInputWrap,
                      {borderColor: pal.divider, backgroundColor: pal.raised},
                    ]}>
                    <ServerIcon size={17} color={pal.fg3} />
                    <TextInput
                      testID={TestIds.pairing.name}
                      editable={!busy && !pendingSave.current}
                      value={customName}
                      onChangeText={setCustomName}
                      placeholder={lang === 'zh' ? '主机名称（可选）' : 'Name (optional)'}
                      placeholderTextColor={pal.fg3}
                      autoCapitalize="words"
                      autoCorrect={false}
                      style={[styles.nameInput, {color: pal.fg}]}
                    />
                  </View>

                  {!!error && (
                    <Text testID={TestIds.pairing.error} style={styles.error}>
                      {error}
                    </Text>
                  )}

                  <TouchableOpacity
                    testID={TestIds.pairing.connect}
                    accessibilityRole="button"
                    accessibilityLabel={t(pendingSave.current ? 'pairSaveRetry' : 'connect')}
                    accessibilityState={{disabled: busy || !manualReady, busy}}
                    style={[
                      styles.primaryPill,
                      {backgroundColor: pal.accentFill},
                      !manualReady && styles.pillDimmed,
                      busy && styles.pillBusy,
                    ]}
                    onPress={connect}
                    disabled={busy}>
                    {busy ? (
                      <LoadingMark color="#fff" highlightColor="#fff" accessible={false} />
                    ) : (
                      <Text style={styles.primaryPillText}>
                        {t(pendingSave.current ? 'pairSaveRetry' : 'connect')}
                      </Text>
                    )}
                  </TouchableOpacity>

                  <OnboardingSetupGuide
                    activePlatform={guidePlatform}
                    onSelectPlatform={setGuidePlatform}
                  />
                </View>
              )}
            </ScrollView>
          </View>
        </KeyboardAvoidingView>
      )}
    </SafeAreaView>
  );
}

const hitC = {top: 10, bottom: 10, left: 10, right: 10};

const styles = StyleSheet.create({
  safe: {flex: 1},
  heroLayer: {
    flex: 1,
    justifyContent: 'space-between',
    paddingHorizontal: 28,
    paddingTop: 32,
    paddingBottom: 20,
  },
  heroDimmed: {
    opacity: 0.3,
  },
  heroCenter: {
    flex: 1,
    alignItems: 'center',
    justifyContent: 'center',
    maxWidth: 420,
    width: '100%',
    alignSelf: 'center',
  },
  heroBrand: {
    fontSize: 14,
    fontWeight: '700',
    letterSpacing: 0.4,
    marginTop: 14,
  },
  heroTitle: {
    fontSize: 28,
    lineHeight: 34,
    fontWeight: '700',
    textAlign: 'center',
    marginTop: 12,
  },
  heroSubtitle: {
    fontSize: 15,
    lineHeight: 22,
    textAlign: 'center',
    marginTop: 10,
    maxWidth: 340,
  },
  heroActions: {
    width: '100%',
    maxWidth: 320,
    marginTop: 32,
    gap: 12,
  },
  primaryPill: {
    backgroundColor: '#0E7490',
    borderRadius: 24,
    minHeight: 50,
    paddingVertical: 14,
    paddingHorizontal: 20,
    alignItems: 'center',
    justifyContent: 'center',
  },
  pillWithIcon: {
    flexDirection: 'row',
    gap: 8,
  },
  primaryPillText: {
    color: '#fff',
    fontSize: 16,
    fontWeight: '700',
  },
  secondaryPill: {
    borderRadius: 24,
    borderWidth: StyleSheet.hairlineWidth,
    minHeight: 50,
    paddingVertical: 14,
    paddingHorizontal: 20,
    alignItems: 'center',
    justifyContent: 'center',
  },
  secondaryPillText: {
    fontSize: 15.5,
    fontWeight: '600',
  },
  demoPill: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'center',
    gap: 8,
    borderRadius: 24,
    borderWidth: StyleSheet.hairlineWidth,
    minHeight: 46,
    paddingVertical: 12,
    paddingHorizontal: 20,
  },
  demoPillText: {
    fontSize: 15,
    fontWeight: '600',
  },
  pillDimmed: {
    opacity: 0.55,
  },
  pillBusy: {
    opacity: 0.72,
  },
  welcomeFooter: {
    alignItems: 'flex-start',
    gap: 12,
  },
  gearBtn: {
    width: 44,
    height: 44,
    borderRadius: 22,
    borderWidth: StyleSheet.hairlineWidth,
    alignItems: 'center',
    justifyContent: 'center',
  },
  quickPrefsCard: {
    width: '100%',
    maxWidth: 320,
    borderRadius: 18,
    borderWidth: StyleSheet.hairlineWidth,
    padding: 14,
  },
  quickPrefsLabel: {
    fontSize: 12,
    fontWeight: '600',
    marginBottom: 8,
  },
  quickPrefsLabelGap: {
    marginTop: 12,
  },
  prefRow: {
    flexDirection: 'row',
    flexWrap: 'wrap',
    gap: 8,
  },
  prefChip: {
    paddingHorizontal: 12,
    paddingVertical: 7,
    borderRadius: 14,
    borderWidth: 1,
  },
  prefChipText: {
    fontSize: 13,
    fontWeight: '600',
  },
  overlay: {
    position: 'absolute',
    top: 0,
    right: 0,
    bottom: 0,
    left: 0,
    backgroundColor: 'rgba(0,0,0,0.34)',
  },
  overlaySheet: {
    justifyContent: 'flex-end',
  },
  overlayCard: {
    justifyContent: 'center',
    alignItems: 'center',
    padding: 20,
  },
  sheet: {
    borderWidth: StyleSheet.hairlineWidth,
    overflow: 'hidden',
  },
  sheetDocked: {
    width: '100%',
    maxHeight: '88%',
    borderTopLeftRadius: 28,
    borderTopRightRadius: 28,
    borderBottomWidth: 0,
  },
  sheetCard: {
    width: '100%',
    maxWidth: 440,
    maxHeight: '90%',
    borderRadius: 28,
  },
  grabberWrap: {
    alignItems: 'center',
    paddingTop: 10,
    paddingBottom: 2,
  },
  grabber: {
    width: 36,
    height: 4,
    borderRadius: 2,
  },
  sheetHeader: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    paddingHorizontal: 20,
    paddingVertical: 14,
  },
  circleBtn: {
    width: 36,
    height: 36,
    borderRadius: 18,
    borderWidth: StyleSheet.hairlineWidth,
    alignItems: 'center',
    justifyContent: 'center',
  },
  headerSpacer: {
    width: 36,
    height: 36,
  },
  sheetTitle: {
    flex: 1,
    fontSize: 18,
    fontWeight: '700',
    textAlign: 'center',
    paddingHorizontal: 8,
  },
  sheetScroll: {
    paddingHorizontal: 24,
    paddingBottom: 28,
  },
  stepContent: {
    gap: 12,
  },
  sheetSubtitle: {
    fontSize: 14,
    lineHeight: 20,
    textAlign: 'center',
    marginBottom: 8,
  },
  label: {
    fontSize: 12.5,
    fontWeight: '600',
    marginBottom: -4,
  },
  input: {
    borderWidth: StyleSheet.hairlineWidth,
    borderRadius: 12,
    paddingHorizontal: 14,
    paddingVertical: 12,
    fontSize: 15.5,
  },
  nameInputWrap: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 10,
    borderWidth: StyleSheet.hairlineWidth,
    borderRadius: 12,
    paddingHorizontal: 14,
    minHeight: 46,
  },
  nameInput: {
    flex: 1,
    paddingVertical: 11,
    fontSize: 15.5,
  },
  detectedBadge: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 8,
    borderWidth: StyleSheet.hairlineWidth,
    borderRadius: 12,
    paddingHorizontal: 12,
    paddingVertical: 10,
  },
  detectedText: {
    fontSize: 13.5,
    fontWeight: '600',
  },
  error: {
    color: StatusColor.waiting,
    fontSize: 13,
    lineHeight: 18,
  },
});
