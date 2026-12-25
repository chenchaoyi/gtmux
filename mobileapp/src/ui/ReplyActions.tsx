import {replyInsets} from './chatLayout';
import {useReadingPalette} from './ReadingPalette';
import type {Palette} from './theme';
// Each action receives the Markdown source of just one bubble.
import React, {useEffect, useState} from 'react';
import {AccessibilityInfo, Alert, Share, StyleSheet, TouchableOpacity, View} from 'react-native';
import {ChromeText as Text} from './ChromeText';
import Clipboard from '@react-native-clipboard/clipboard';
import {CheckIcon, CopyIcon, ShareIcon, Chevron} from './Icons';
import type {Lang} from '../i18n';

type ActionProps = {text: string; lang: Lang; open?: boolean; onToggle?: () => void};

export function ReplyActions(props: ActionProps) {
  return <MessageActions {...props} />;
}

export function MessageActions({text, lang, outgoing, open = true, onToggle}: ActionProps & {outgoing?: boolean}) {
  const pal = useReadingPalette();
  const styles = React.useMemo(() => makeStyles(pal), [pal]);
  const [copied, setCopied] = useState<string | null>(null);
  const zh = lang === 'zh';
  const done = copied === text;
  useEffect(() => {
    if (copied === null) return;
    const timer = setTimeout(() => setCopied(null), 1800);
    return () => clearTimeout(timer);
  }, [copied]);
  if (!text) return null;
  const copyLabel = done ? zh ? '已复制' : 'Copied' : zh ? '复制这条消息' : 'Copy message';
  return (
    <View style={[styles.row, outgoing && styles.outgoing]}>
      <TouchableOpacity accessibilityRole="button" accessibilityLabel={copyLabel}
        style={styles.button} activeOpacity={0.6} onPress={() => {
          Clipboard.setString(text);
          setCopied(text);
          AccessibilityInfo.announceForAccessibility(zh ? '已复制这条消息' : 'Message copied');
        }}>
        {done ? <CheckIcon size={17} color={pal.fg} /> : <CopyIcon size={17} color={pal.fg2} />}
      </TouchableOpacity>
      <TouchableOpacity accessibilityRole="button" accessibilityLabel={zh ? '分享这条消息' : 'Share message'}
        style={styles.button} activeOpacity={0.6} onPress={() => {
          Share.share({message: text}).catch(() => Alert.alert(zh ? '无法打开分享' : 'Could not open sharing',
            zh ? '请复制这条消息后分享。' : 'Copy the message to share it.'));
        }}>
        <ShareIcon size={17} color={pal.fg2} />
      </TouchableOpacity>
      {onToggle && <TouchableOpacity testID="reply-fold" accessibilityRole="button" accessibilityState={{expanded: open}}
        accessibilityLabel={open ? (zh ? '收起本轮' : 'Collapse this reply') : (zh ? '展开本轮' : 'Expand this reply')}
        style={styles.fold} activeOpacity={0.6} onPress={onToggle}>
        <View style={{transform: [{rotate: open ? '-90deg' : '90deg'}]}}><Chevron size={16} color={pal.fg2} /></View>
        <Text style={styles.foldLabel}>{open ? (zh ? '收起本轮' : 'Collapse reply') : (zh ? '展开本轮' : 'Expand reply')}</Text>
      </TouchableOpacity>}
    </View>
  );
}
const makeStyles = (pal: Palette) => StyleSheet.create({
  row: {flexDirection: 'row', flexWrap: 'wrap', alignItems: 'flex-start', ...replyInsets, gap: 4},
  outgoing: {justifyContent: 'flex-end'},
  fold: {marginLeft: 'auto', minHeight: 44, paddingTop: 8, paddingHorizontal: 10, flexDirection: 'row', gap: 6, alignItems: 'flex-start'},
  foldLabel: {fontSize: 12, color: pal.fg2},
  button: {minHeight: 44, minWidth: 44, paddingTop: 8, alignItems: 'center', justifyContent: 'flex-start'},
});
