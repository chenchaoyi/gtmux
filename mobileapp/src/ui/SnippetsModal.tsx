// SnippetsModal — manage the composer's saved quick replies (常用语, MOBILE §4):
// add a new one, delete existing. A light bottom sheet; the parent persists the
// result. User-facing copy says "Quick replies" / 「常用语」 (2026-08 rename —
// "Snippets" is developer jargon); file/testID/internal names keep `snippets`.

import React, {useState} from 'react';
import {KeyboardAvoidingView, Modal, Platform, ScrollView, StyleSheet, Text, TextInput, TouchableOpacity, useWindowDimensions, View} from 'react-native';
import {Lang} from '../i18n';
import {Palette} from './theme';
import {addSnippet, removeSnippet} from '../state/snippets';
import {MODAL_ORIENTATIONS} from './modalOrientations';
import {useModalEscape} from '../keys/useModalEscape';

const ACCENT = '#06B6D4';
const hit = {top: 10, bottom: 10, left: 10, right: 10};

export function SnippetsModal({
  visible,
  snippets,
  pal,
  lang,
  onChange,
  onClose,
}: {
  visible: boolean;
  snippets: string[];
  pal: Palette;
  lang: Lang;
  onChange: (list: string[]) => void;
  onClose: () => void;
}) {
  const [draft, setDraft] = useState('');
  const {height: screenH} = useWindowDimensions();
  useModalEscape(visible, onClose);
  const add = () => {
    onChange(addSnippet(snippets, draft));
    setDraft('');
  };
  const canAdd = !!draft.trim();

  return (
    <Modal supportedOrientations={MODAL_ORIENTATIONS} visible={visible} transparent animationType="slide" onRequestClose={onClose}>
      <KeyboardAvoidingView behavior={Platform.OS === 'ios' ? 'padding' : undefined} style={{flex: 1}}>
        {/* accessible={false}: tap-catchers must not merge the sheet's children
            into one AX element (the PickerSheet a11y bug, same class). */}
        <TouchableOpacity accessible={false} style={styles.backdrop} activeOpacity={1} onPress={onClose}>
          <View
            onStartShouldSetResponder={() => true}
            style={[styles.sheet, {backgroundColor: pal.surface, borderColor: pal.divLoud, maxHeight: Math.round(screenH * 0.72)}]}>
            <View style={styles.headerRow}>
              <Text style={[styles.title, {color: pal.fg}]}>{lang === 'zh' ? '常用语' : 'Quick replies'}</Text>
              <TouchableOpacity onPress={onClose} hitSlop={hit} accessibilityRole="button">
                <Text style={styles.done}>{lang === 'zh' ? '完成' : 'Done'}</Text>
              </TouchableOpacity>
            </View>

            <View style={styles.addRow}>
              <TextInput
                value={draft}
                onChangeText={setDraft}
                placeholder={lang === 'zh' ? '新增常用语…' : 'New quick reply…'}
                placeholderTextColor={pal.fg3}
                autoCapitalize="none"
                returnKeyType="done"
                onSubmitEditing={add}
                style={[styles.input, {color: pal.fg, borderColor: pal.divider, backgroundColor: pal.raised}]}
              />
              <TouchableOpacity
                onPress={add}
                disabled={!canAdd}
                accessibilityRole="button"
                accessibilityLabel={lang === 'zh' ? '添加常用语' : 'Add quick reply'}
                accessibilityState={{disabled: !canAdd}}
                style={[styles.addBtn, {backgroundColor: canAdd ? ACCENT : pal.raised, borderColor: pal.divider}]}>
                <Text style={[styles.addText, {color: canAdd ? '#fff' : pal.fg3}]}>+</Text>
              </TouchableOpacity>
            </View>

            <ScrollView style={styles.list} keyboardShouldPersistTaps="always">
              {snippets.length === 0 && (
                <Text style={[styles.empty, {color: pal.fg3}]}>{lang === 'zh' ? '还没有常用语' : 'No quick replies yet'}</Text>
              )}
              {snippets.map(s => (
                <View key={s} style={[styles.item, {borderBottomColor: pal.divider}]}>
                  <Text style={[styles.itemText, {color: pal.fg}]} numberOfLines={1}>
                    {s}
                  </Text>
                  <TouchableOpacity onPress={() => onChange(removeSnippet(snippets, s))} hitSlop={hit} accessibilityRole="button">
                    <Text style={styles.del}>{lang === 'zh' ? '删除' : 'Delete'}</Text>
                  </TouchableOpacity>
                </View>
              ))}
            </ScrollView>
          </View>
        </TouchableOpacity>
      </KeyboardAvoidingView>
    </Modal>
  );
}

const styles = StyleSheet.create({
  backdrop: {flex: 1, justifyContent: 'flex-end', alignItems: 'center', backgroundColor: 'rgba(0,0,0,0.55)'},
  sheet: {
    width: '100%',
    maxWidth: 560,
    borderTopLeftRadius: 16,
    borderTopRightRadius: 16,
    borderWidth: StyleSheet.hairlineWidth,
    paddingHorizontal: 16,
    paddingTop: 14,
    paddingBottom: 28,
  },
  headerRow: {flexDirection: 'row', alignItems: 'center', justifyContent: 'space-between', marginBottom: 12},
  title: {fontSize: 17, fontWeight: '700'},
  done: {fontSize: 15, fontWeight: '700', color: ACCENT},
  addRow: {flexDirection: 'row', alignItems: 'center', marginBottom: 8},
  input: {flex: 1, height: 40, borderWidth: StyleSheet.hairlineWidth, borderRadius: 10, paddingHorizontal: 12, fontSize: 15},
  addBtn: {width: 40, height: 40, borderRadius: 10, borderWidth: StyleSheet.hairlineWidth, alignItems: 'center', justifyContent: 'center', marginLeft: 8},
  addText: {fontSize: 22, fontWeight: '500'},
  list: {marginTop: 4},
  empty: {fontSize: 13.5, textAlign: 'center', paddingVertical: 20},
  item: {flexDirection: 'row', alignItems: 'center', justifyContent: 'space-between', paddingVertical: 12, borderBottomWidth: StyleSheet.hairlineWidth},
  itemText: {fontSize: 15, flex: 1, marginRight: 12},
  del: {fontSize: 13.5, fontWeight: '600', color: '#EF4444'},
});
