import React from 'react';
import {StyleSheet, TouchableOpacity} from 'react-native';
import {SafeAreaInsetsContext} from 'react-native-safe-area-context';
import {Alert} from '../api/types';
import {alertBannerColorKey, formatAlertBannerText} from '../push/deepLink';
import {ChromeText} from './ChromeText';
import {ERRORED_COLOR, StatusColor} from './theme';

const ZERO_INSETS = {top: 0, right: 0, bottom: 0, left: 0};

export function AlertBanner({
  alert,
  t,
  onPress,
  onDismiss,
}: {
  alert: Alert;
  t: (key: 'alertWaiting' | 'alertDone' | 'alertError' | 'anAgent') => string;
  onPress?: (alert: Alert) => void;
  onDismiss: () => void;
}) {
  // Read the context directly with a zero fallback so an alert arriving outside or
  // before SafeAreaProvider can never throw an uncaught fatal render exception.
  const insets = React.useContext(SafeAreaInsetsContext) ?? ZERO_INSETS;
  const colorKey = alertBannerColorKey(alert.kind);
  const bg =
    colorKey === 'waiting'
      ? StatusColor.waiting
      : colorKey === 'error'
      ? ERRORED_COLOR
      : StatusColor.idle;

  return (
    <TouchableOpacity
      onPress={() => {
        onDismiss();
        onPress?.(alert);
      }}
      activeOpacity={0.9}
      accessibilityRole="button"
      style={[styles.banner, {backgroundColor: bg, top: insets.top + 6}]}>
      <ChromeText style={styles.text} numberOfLines={2}>
        {formatAlertBannerText(alert, t)}
      </ChromeText>
    </TouchableOpacity>
  );
}

const styles = StyleSheet.create({
  banner: {
    position: 'absolute',
    left: 12,
    right: 12,
    zIndex: 40,
    borderRadius: 12,
    paddingHorizontal: 14,
    paddingVertical: 10,
    shadowColor: '#000',
    shadowOpacity: 0.25,
    shadowRadius: 8,
    shadowOffset: {width: 0, height: 3},
    elevation: 6,
  },
  text: {
    color: '#FFFFFF',
    fontSize: 13.5,
    fontWeight: '600',
  },
});
