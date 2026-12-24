import React from 'react';
import {StyleSheet, View} from 'react-native';
import {RecoveryPanel} from './RecoveryPanel';
import {useReadingPalette} from './ReadingPalette';

/** Presentation only. The parent retains request identity and retry ownership. */
export function ReadFeedback({title, label, zh, onRetry, busy = false, retryFailed = false, retryLabel, retryFailedLabel, secondary, compact = false,
  testID = 'read-feedback', retryTestID = 'chat-read-retry', retryAccessibilityLabel}: {
  title?: string; label: string; zh: boolean; onRetry?: () => void; busy?: boolean; retryFailed?: boolean; retryLabel?: string; retryFailedLabel?: string; compact?: boolean;
  secondary?: {label: string; onPress: () => void; testID?: string}; testID?: string; retryTestID?: string; retryAccessibilityLabel?: string;
}) {
  const pal = useReadingPalette();
  const message = retryFailed && !busy
    ? retryFailedLabel ?? (zh ? '仍无法加载，请稍后重试。' : 'Still unable to load. Try again shortly.')
    : label;
  return <View testID={testID} style={compact ? styles.compact : styles.card} accessibilityLiveRegion={retryFailed ? 'polite' : undefined}>
    <RecoveryPanel inline pal={pal} busy={busy} icon={compact ? 'document' : 'sessions'} alert={!retryFailedLabel}
      title={title ?? (compact ? (zh ? '进程信息' : 'Process details') : (zh ? '对话' : 'Conversation'))} body={message}
      primary={onRetry ? {
        id: retryTestID, retry: true, onPress: onRetry,
        accessibleName: retryAccessibilityLabel ?? (zh ? '重新加载对话' : 'Reload conversation'),
        label: busy ? (zh ? '正在重新加载…' : 'Reloading…') : retryLabel ?? (zh ? '重试' : 'Retry'),
      } : undefined}
      secondary={secondary && {...secondary, id: secondary.testID}} />
  </View>;
}
const styles = StyleSheet.create({
  card: {width: '100%', padding: 16},
  compact: {width: '100%', paddingVertical: 8},
});
