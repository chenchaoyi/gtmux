// AttachSheet — the composer's "+" attach picker, as a branded bottom sheet
// (mirrors SnippetsPicker/HistoryModal) replacing the bare native iOS action sheet.
// Grabber + big title + one CARD per action: an icon tile, a bold title, and a dim
// short description.

import React from 'react';
import {KeyboardAvoidingView} from './KeyboardAvoidingView';
import {Keyboard, ScrollView, Modal, StyleSheet, Text, TouchableOpacity, View} from 'react-native';
import {Lang} from '../i18n';
import {TestIds} from '../constants/testIds';
import {Palette} from './theme';
import {PhotoLibraryIcon, VideoIcon, CameraIcon, FileIcon, PasteIcon} from './Icons';
import {MODAL_ORIENTATIONS} from './modalOrientations';
import {useModalDismiss} from './useModalDismiss';
import {useModalEscape} from '../keys/useModalEscape';

type Row = {
  id: string;
  icon: React.ComponentType<{size?: number; color?: string}>;
  title: string;
  sub: string;
  onPress: () => void | Promise<void>;
};

export function AttachSheet({
  visible,
  pal,
  lang,
  onClose,
  onPhoto,
  onVideo,
  onCamera,
  onFile,
  onPaste,
}: {
  visible: boolean;
  pal: Palette;
  lang: Lang;
  onClose: () => void;
  onVideo?: () => void | Promise<void>;
  onPhoto: () => void | Promise<void>;
  onCamera: () => void | Promise<void>;
  onFile: () => void | Promise<void>;
  onPaste: () => void | Promise<void>;
}) {
  const zh = lang === 'zh';
  useModalEscape(visible, onClose);
  // Defer the chosen action until AFTER this sheet has fully dismissed. Presenting a
  // picker (photo library / camera / document) while this Modal is still animating out
  // silently fails on iOS ("attempt to present while being dismissed") — which is why
  // "+→ Photo Library" did nothing. onDismiss fires post-animation, so the picker
  // presents cleanly. A ref (not state) avoids an extra render on selection.
  const pendingRef = React.useRef<null | (() => void | Promise<void>)>(null);

  // Dismissing WITHOUT the slide, but only on the path that leads somewhere.
  //
  // That ordering is not negotiable — see above — but the animation in front of it is.
  // Sliding this sheet all the way back down took ~300ms during which the composer was
  // the whole screen, and only then did the system picker start its own slide up. Two
  // full sheet animations to choose one photo, with a pointless return to the input bar
  // in between, which is exactly what it looked like (user report, 2026-09-07). Closing
  // instantly hands those milliseconds to the picker and reads as one movement: this
  // sheet becomes that one. Dismissing by BACKDROP or back-gesture still slides, because
  // there the sheet going away IS the outcome and the motion is the feedback.
  const [instant, setInstant] = React.useState(false);
  const dismissed = useModalDismiss(visible, () => {
    const fn = pendingRef.current;
    pendingRef.current = null;
    setInstant(false);
    void fn?.();
  });
  const choose = (fn: () => void | Promise<void>) => {
    if (pendingRef.current) return;
    pendingRef.current = fn;
    setInstant(true);
    onClose();
  };

  // Photo Library first: it is what this sheet is opened for. The phone is a remote
  // control for a Mac, and what people send it is a screenshot they already took —
  // Camera led the list only because it was the first row written.
  const rows: Row[] = [
    {id: 'attach-0', icon: PhotoLibraryIcon, title: zh ? '相册' : 'Photo Library', sub: zh ? '从相册选择照片' : 'Choose from your library', onPress: onPhoto},
    {id: 'attach-1', icon: CameraIcon, title: zh ? '拍照' : 'Camera', sub: zh ? '拍一张新照片' : 'Take a new photo', onPress: onCamera},
    {id: 'attach-2', icon: FileIcon, title: zh ? '文件' : 'File', sub: zh ? '上传文件到主机' : 'Upload a file to the host', onPress: onFile},
    {id: 'attach-3', icon: PasteIcon, title: zh ? '粘贴' : 'Paste', sub: zh ? '粘贴剪贴板的内容' : 'Paste from the clipboard', onPress: onPaste},
  ];
  if (onVideo) {
    rows.splice(1, 0, {
      id: 'attach-video', icon: VideoIcon, title: zh ? '视频' : 'Video',
      sub: zh ? '限 30 MB，分析时可能传到云端' : 'Up to 30 MB. Your agent may use cloud services.',
      onPress: onVideo,
    });
  }
  return (
    <Modal
      supportedOrientations={MODAL_ORIENTATIONS}
      visible={visible}
      transparent
      animationType={instant ? 'none' : 'slide'}
      onRequestClose={onClose}
      onShow={() => {if (visible && !pendingRef.current) Keyboard.dismiss();}}
      onDismiss={dismissed}>
      <KeyboardAvoidingView style={styles.avoider}>
        <TouchableOpacity accessible={false} style={styles.backdrop} activeOpacity={1} onPress={onClose}>
          <View
            testID={TestIds.composer.attachSheet}
            onStartShouldSetResponder={() => true}
            style={[styles.sheet, {backgroundColor: pal.surface, borderColor: pal.divLoud}]}>
            <View style={[styles.grabber, {backgroundColor: pal.divider}]} />
            <Text style={[styles.title, {color: pal.fg}]}>{zh ? '添加附件' : 'Add attachment'}</Text>
            <ScrollView keyboardShouldPersistTaps="always" style={styles.options}>
              {rows.map(r => (
                <TouchableOpacity
                  key={r.id}
                  testID={r.id}
                  accessibilityRole="button"
                  accessibilityLabel={r.title}
                  accessibilityHint={r.sub}
                  activeOpacity={0.6}
                  onPress={() => choose(r.onPress)} // runs after dismissal (iOS present-race)
                  style={[styles.card, {backgroundColor: pal.raised, borderColor: pal.divider}]}>
                  <View style={[styles.tile, {backgroundColor: pal.bg, borderColor: pal.divider}]}>
                    <r.icon size={22} color={pal.fg2} />
                  </View>
                  <View style={styles.textCol}>
                    <Text style={[styles.cardTitle, {color: pal.fg}]}>{r.title}</Text>
                    <Text style={[styles.cardSub, {color: pal.fg3}]}>
                      {r.sub}
                    </Text>
                  </View>
                </TouchableOpacity>
              ))}
            </ScrollView>
          </View>
        </TouchableOpacity>
      </KeyboardAvoidingView>
    </Modal>
  );
}

const styles = StyleSheet.create({
  avoider: {flex: 1, backgroundColor: 'rgba(0,0,0,0.55)'},
  backdrop: {flex: 1, justifyContent: 'flex-end', alignItems: 'center'},
  options: {flexGrow: 0, flexShrink: 1},
  sheet: {maxHeight: '95%', width: '100%', maxWidth: 520, borderTopLeftRadius: 18, borderTopRightRadius: 18, borderWidth: StyleSheet.hairlineWidth, paddingHorizontal: 16, paddingTop: 8, paddingBottom: 30},
  grabber: {width: 38, height: 5, borderRadius: 3, alignSelf: 'center', marginBottom: 14, opacity: 0.9},
  title: {fontSize: 22, fontWeight: '700', marginBottom: 14, marginLeft: 2},
  card: {flexDirection: 'row', alignItems: 'center', padding: 12, borderRadius: 14, borderWidth: StyleSheet.hairlineWidth, marginBottom: 10},
  tile: {width: 46, height: 46, borderRadius: 12, borderWidth: StyleSheet.hairlineWidth, alignItems: 'center', justifyContent: 'center', marginRight: 14},
  textCol: {flex: 1},
  cardTitle: {fontSize: 16.5, fontWeight: '600'},
  cardSub: {fontSize: 13, marginTop: 2},
});
