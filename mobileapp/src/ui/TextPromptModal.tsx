import React, {useEffect, useState} from 'react';
import {
  KeyboardAvoidingView,
  Modal,
  Platform,
  Pressable,
  StyleSheet,
  Text,
  TextInput,
  TouchableOpacity,
  View,
} from 'react-native';
import {MODAL_ORIENTATIONS} from './modalOrientations';
import {BRAND, Palette} from './theme';
import {useModalEscape} from '../keys/useModalEscape';

export interface TextPromptModalProps {
  visible: boolean;
  title: string;
  message?: string;
  placeholder?: string;
  defaultValue?: string;
  cancelLabel: string;
  confirmLabel: string;
  pal: Palette;
  onCancel: () => void;
  onConfirm: (value: string) => void;
  testID?: string;
}

export function TextPromptModal({
  visible,
  title,
  message,
  placeholder,
  defaultValue = '',
  cancelLabel,
  confirmLabel,
  pal,
  onCancel,
  onConfirm,
  testID = 'text-prompt-modal',
}: TextPromptModalProps) {
  const [value, setValue] = useState(defaultValue);
  useModalEscape(visible, onCancel);

  useEffect(() => {
    if (visible) {
      setValue(defaultValue);
    }
  }, [visible, defaultValue]);

  const submit = () => {
    onConfirm(value);
  };

  return (
    <Modal
      visible={visible}
      transparent
      animationType="fade"
      supportedOrientations={MODAL_ORIENTATIONS}
      onRequestClose={onCancel}>
      <KeyboardAvoidingView
        behavior={Platform.OS === 'ios' ? 'padding' : undefined}
        style={styles.flex}>
        <Pressable
          accessible={false}
          style={styles.backdrop}
          onPress={onCancel}>
          <View
            testID={testID}
            accessibilityViewIsModal
            onAccessibilityEscape={onCancel}
            onStartShouldSetResponder={() => true}
            style={[
              styles.card,
              {backgroundColor: pal.surface, borderColor: pal.divLoud},
            ]}>
            <Text style={[styles.title, {color: pal.fg}]}>{title}</Text>
            {!!message && (
              <Text style={[styles.message, {color: pal.fg2}]}>{message}</Text>
            )}
            <TextInput
              testID={`${testID}-input`}
              value={value}
              onChangeText={setValue}
              placeholder={placeholder}
              placeholderTextColor={pal.fg3}
              autoFocus
              returnKeyType="done"
              onSubmitEditing={submit}
              accessibilityLabel={title}
              style={[
                styles.input,
                {
                  color: pal.fg,
                  backgroundColor: pal.raised,
                  borderColor: pal.divider,
                },
              ]}
            />
            <View style={styles.actions}>
              <TouchableOpacity
                testID={`${testID}-cancel`}
                accessibilityRole="button"
                accessibilityLabel={cancelLabel}
                onPress={onCancel}
                style={[styles.button, {borderColor: pal.divider}]}>
                <Text style={[styles.buttonText, {color: pal.fg2}]}>
                  {cancelLabel}
                </Text>
              </TouchableOpacity>
              <TouchableOpacity
                testID={`${testID}-confirm`}
                accessibilityRole="button"
                accessibilityLabel={confirmLabel}
                onPress={submit}
                style={[styles.button, styles.confirmButton]}>
                <Text style={[styles.buttonText, styles.confirmText]}>
                  {confirmLabel}
                </Text>
              </TouchableOpacity>
            </View>
          </View>
        </Pressable>
      </KeyboardAvoidingView>
    </Modal>
  );
}

const styles = StyleSheet.create({
  flex: {flex: 1},
  backdrop: {
    flex: 1,
    backgroundColor: 'rgba(0,0,0,0.55)',
    justifyContent: 'center',
    alignItems: 'center',
    paddingHorizontal: 24,
  },
  card: {
    width: '100%',
    maxWidth: 360,
    borderRadius: 14,
    borderWidth: StyleSheet.hairlineWidth,
    padding: 18,
    gap: 10,
  },
  title: {fontSize: 16, fontWeight: '600'},
  message: {fontSize: 13, lineHeight: 18},
  input: {
    borderWidth: StyleSheet.hairlineWidth,
    borderRadius: 9,
    paddingHorizontal: 12,
    paddingVertical: 10,
    fontSize: 15,
    marginTop: 2,
  },
  actions: {
    flexDirection: 'row',
    justifyContent: 'flex-end',
    gap: 8,
    marginTop: 4,
  },
  button: {
    minHeight: 40,
    paddingHorizontal: 16,
    borderRadius: 9,
    borderWidth: StyleSheet.hairlineWidth,
    alignItems: 'center',
    justifyContent: 'center',
  },
  confirmButton: {
    backgroundColor: BRAND,
    borderColor: BRAND,
  },
  buttonText: {fontSize: 14, fontWeight: '600'},
  confirmText: {color: '#FFFFFF'},
});
