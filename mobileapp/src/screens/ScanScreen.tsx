// ScanScreen — the camera QR scanner for pairing (MOBILE §6). Supports both
// an embedded rounded viewfinder inside the progressive onboarding sheet and
// the standalone full-screen modal mode for backwards compatibility.

import React, {useEffect, useRef, useState} from 'react';
import {Animated, AppState, Linking, Platform, StyleSheet, Text, TouchableOpacity, useWindowDimensions, View} from 'react-native';
import {SafeAreaView, useSafeAreaInsets} from 'react-native-safe-area-context';
import {Camera, CameraType} from 'react-native-camera-kit';
import {useApp} from '../state/AppContext';
import {cameraPermission} from '../native/cameraPermission';
import {paletteFor} from '../ui/theme';

const CYAN = '#06B6D4';

export function ScanScreen({
  onClose,
  onScanned,
  embedded = false,
  onSwitchManual,
}: {
  onClose: () => void;
  onScanned: (raw: string) => void;
  embedded?: boolean;
  onSwitchManual?: () => void;
}) {
  const app = useApp();
  const lang = app?.lang ?? 'en';
  const pal = app?.pal ?? paletteFor('dark');
  const {width, height} = useWindowDimensions();
  const insets = useSafeAreaInsets();
  const compact = height < 500;
  // Leave the title, cancel action and safe areas visible on a landscape phone.
  const win = Math.max(100, Math.min(256, width - insets.left - insets.right - 48,
    height - insets.top - insets.bottom - 136));
  const embeddedSize = Math.max(180, Math.min(256, width - 88, Math.floor(height * 0.34)));
  const frameSize = embedded ? embeddedSize : win;

  const [cameraAllowed, setCameraAllowed] = useState(Platform.OS !== 'android');
  const [cameraDenied, setCameraDenied] = useState(false);
  useEffect(() => {
    let live = true;
    const check = async (ask: boolean) => {
      const allowed = await cameraPermission(ask);
      if (live) {setCameraAllowed(allowed); setCameraDenied(!allowed);}
    };
    void check(true);
    const subscription = AppState.addEventListener('change', state => {if (state === 'active') void check(false);});
    return () => {live = false; subscription.remove();};
  }, []);
  const done = useRef(false);
  const scan = useRef(new Animated.Value(0)).current;

  useEffect(() => {
    const anim = Animated.loop(
      Animated.sequence([
        Animated.timing(scan, {toValue: 1, duration: 1700, useNativeDriver: true}),
        Animated.timing(scan, {toValue: 0, duration: 1700, useNativeDriver: true}),
      ]),
    );
    anim.start();
    return () => { done.current = true; anim.stop(); };
  }, [scan]);

  const translateY = scan.interpolate({inputRange: [0, 1], outputRange: [12, Math.max(24, frameSize - 12)]});

  if (embedded) {
    return (
      <View style={styles.embeddedWrap}>
        <View
          testID="pairing-qr-frame"
          style={[
            styles.embeddedFrame,
            {
              width: frameSize,
              height: frameSize,
              borderColor: pal.divider,
              backgroundColor: cameraDenied ? pal.raised : '#0B0C0F',
            },
          ]}>
          {cameraDenied ? (
            <View style={styles.embeddedDenied}>
              <Text style={[styles.deniedTitle, {color: pal.fg}]}>
                {lang === 'zh' ? '相机权限未开启' : 'Camera access is off'}
              </Text>
              <Text style={[styles.deniedSub, {color: pal.fg2}]}>
                {lang === 'zh'
                  ? '请开启相机权限以扫描配对二维码，或改用手动输入。'
                  : 'Allow camera access to scan a pairing QR code, or enter your host manually.'}
              </Text>
              <View style={styles.deniedActions}>
                <TouchableOpacity
                  testID="pairing-camera-settings"
                  accessibilityRole="button"
                  style={styles.deniedPrimary}
                  onPress={() => {void Linking.openSettings();}}>
                  <Text style={styles.deniedPrimaryText}>
                    {lang === 'zh' ? '前往设置' : 'Open Settings'}
                  </Text>
                </TouchableOpacity>
                {onSwitchManual && (
                  <TouchableOpacity
                    testID="pairing-camera-manual"
                    accessibilityRole="button"
                    style={[styles.deniedSecondary, {borderColor: pal.divider, backgroundColor: pal.surface}]}
                    onPress={() => {
                      done.current = true;
                      onSwitchManual();
                    }}>
                    <Text style={[styles.deniedSecondaryText, {color: pal.fg}]}>
                      {lang === 'zh' ? '改用手动输入' : 'Set Up Manually'}
                    </Text>
                  </TouchableOpacity>
                )}
              </View>
            </View>
          ) : (
            <>
              {cameraAllowed && (
                <Camera
                  style={StyleSheet.absoluteFill}
                  cameraType={CameraType.Back}
                  scanBarcode
                  onReadCode={(e: any) => {
                    if (done.current) return;
                    const v = e?.nativeEvent?.codeStringValue;
                    if (v) {
                      done.current = true;
                      onScanned(String(v));
                    }
                  }}
                />
              )}
              <View pointerEvents="none" style={styles.embeddedOverlay}>
                <View style={[styles.corner, styles.tlInset]} />
                <View style={[styles.corner, styles.trInset]} />
                <View style={[styles.corner, styles.blInset]} />
                <View style={[styles.corner, styles.brInset]} />
                <Animated.View style={[styles.scanLine, {transform: [{translateY}]}]} />
              </View>
            </>
          )}
        </View>
      </View>
    );
  }

  return (
    <View style={styles.root}>
      {cameraAllowed && <Camera
        style={StyleSheet.absoluteFill}
        cameraType={CameraType.Back}
        scanBarcode
        onReadCode={(e: any) => {
          if (done.current) return;
          const v = e?.nativeEvent?.codeStringValue;
          if (v) {
            done.current = true;
            onScanned(String(v));
          }
        }}
      />}

      {/* dim top + title */}
      <View style={styles.dimTop}>
        <SafeAreaView edges={['top']}>
          <Text style={styles.title}>{lang === 'zh' ? '扫描配对码' : 'Scan pairing code'}</Text>
          {!compact && <Text style={styles.subtitle}>
            {lang === 'zh'
              ? '对准服务器上「配对设备」或 gtmux pair 的二维码'
              : 'Point at the QR from “Pair a device” or gtmux pair'}
          </Text>}
        </SafeAreaView>
      </View>

      {cameraDenied && <TouchableOpacity accessibilityRole="button" style={styles.permission} onPress={() => {void Linking.openSettings();}}>
        <Text style={styles.cancelText}>{lang === 'zh' ? '相机权限未开启。前往设置，或取消后粘贴配对链接。' : 'Camera access is off. Open Settings, or cancel and paste a pairing link.'}</Text>
      </TouchableOpacity>}
      {/* middle: dim sides + clear window */}
      <View style={[styles.middle, {height: win}]}>
        <View style={styles.dimSide} />
        <View style={[styles.window, {width: win, height: win}]}>
          <View style={[styles.corner, styles.tl]} />
          <View style={[styles.corner, styles.tr]} />
          <View style={[styles.corner, styles.bl]} />
          <View style={[styles.corner, styles.br]} />
          <Animated.View style={[styles.scanLine, {transform: [{translateY}]}]} />
        </View>
        <View style={styles.dimSide} />
      </View>

      {/* dim bottom + cancel */}
      <View style={[styles.dimBottom, {paddingTop: compact ? 12 : 28, paddingBottom: insets.bottom}]}>
        <TouchableOpacity style={styles.cancel} onPress={() => { done.current = true; onClose(); }}>
          <Text style={styles.cancelText}>{lang === 'zh' ? '取消' : 'Cancel'}</Text>
        </TouchableOpacity>
      </View>
    </View>
  );
}

const DIM = 'rgba(0,0,0,0.6)';

const styles = StyleSheet.create({
  embeddedWrap: {
    alignItems: 'center',
    justifyContent: 'center',
    marginTop: 8,
    marginBottom: 4,
  },
  embeddedFrame: {
    borderRadius: 20,
    overflow: 'hidden',
    borderWidth: StyleSheet.hairlineWidth,
  },
  embeddedOverlay: {
    position: 'absolute',
    top: 0,
    right: 0,
    bottom: 0,
    left: 0,
  },
  embeddedDenied: {
    flex: 1,
    padding: 18,
    alignItems: 'center',
    justifyContent: 'center',
    gap: 8,
  },
  deniedTitle: {
    fontSize: 15,
    fontWeight: '700',
    textAlign: 'center',
  },
  deniedSub: {
    fontSize: 12.5,
    lineHeight: 17,
    textAlign: 'center',
  },
  deniedActions: {
    width: '100%',
    gap: 8,
    marginTop: 6,
  },
  deniedPrimary: {
    backgroundColor: '#0E7490',
    borderRadius: 12,
    paddingVertical: 10,
    alignItems: 'center',
  },
  deniedPrimaryText: {
    color: '#fff',
    fontSize: 13.5,
    fontWeight: '700',
  },
  deniedSecondary: {
    borderRadius: 12,
    borderWidth: StyleSheet.hairlineWidth,
    paddingVertical: 10,
    alignItems: 'center',
  },
  deniedSecondaryText: {
    fontSize: 13.5,
    fontWeight: '600',
  },
  permission: {padding: 24, backgroundColor: '#202027'},
  root: {flex: 1, backgroundColor: '#000'},
  dimTop: {flex: 1, backgroundColor: DIM, paddingHorizontal: 28},
  title: {color: '#fff', fontSize: 20, fontWeight: '700', marginTop: 8, textAlign: 'center'},
  subtitle: {color: 'rgba(255,255,255,0.75)', fontSize: 13, marginTop: 8, textAlign: 'center', lineHeight: 18},
  middle: {flexDirection: 'row'},
  dimSide: {flex: 1, backgroundColor: DIM},
  window: {},
  corner: {position: 'absolute', width: 28, height: 28, borderColor: CYAN},
  tl: {top: -2, left: -2, borderTopWidth: 3, borderLeftWidth: 3, borderTopLeftRadius: 10},
  tr: {top: -2, right: -2, borderTopWidth: 3, borderRightWidth: 3, borderTopRightRadius: 10},
  bl: {bottom: -2, left: -2, borderBottomWidth: 3, borderLeftWidth: 3, borderBottomLeftRadius: 10},
  br: {bottom: -2, right: -2, borderBottomWidth: 3, borderRightWidth: 3, borderBottomRightRadius: 10},
  tlInset: {top: 12, left: 12, borderTopWidth: 3, borderLeftWidth: 3, borderTopLeftRadius: 10},
  trInset: {top: 12, right: 12, borderTopWidth: 3, borderRightWidth: 3, borderTopRightRadius: 10},
  blInset: {bottom: 12, left: 12, borderBottomWidth: 3, borderLeftWidth: 3, borderBottomLeftRadius: 10},
  brInset: {bottom: 12, right: 12, borderBottomWidth: 3, borderRightWidth: 3, borderBottomRightRadius: 10},
  scanLine: {
    position: 'absolute',
    left: 14,
    right: 14,
    height: 2,
    backgroundColor: CYAN,
    borderRadius: 2,
    shadowColor: CYAN,
    shadowOpacity: 0.9,
    shadowRadius: 6,
    shadowOffset: {width: 0, height: 0},
  },
  dimBottom: {flex: 1, backgroundColor: DIM, alignItems: 'center', justifyContent: 'flex-start', paddingTop: 28},
  cancel: {paddingHorizontal: 24, paddingVertical: 11, borderRadius: 22, borderWidth: StyleSheet.hairlineWidth, borderColor: 'rgba(255,255,255,0.4)'},
  cancelText: {color: '#fff', fontSize: 15, fontWeight: '600'},
});
