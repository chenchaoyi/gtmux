// Contextual OS setup guide bar and inline copyable command card for onboarding sheets.

import React, {useEffect, useRef, useState} from 'react';
import {StyleSheet, Text, TouchableOpacity, View} from 'react-native';
import Clipboard from '@react-native-clipboard/clipboard';
import {useApp} from '../state/AppContext';
import {GuidePlatform, SETUP_GUIDES} from '../pairing/onboardingFlow';
import {TestIds} from '../constants/testIds';
import {BRAND, MONO_FONT, StatusColor} from '../ui/theme';
import {CheckIcon, CopyIcon, HelpCircleIcon, LaptopIcon, TerminalOsIcon} from '../ui/OnboardingIcons';

export function OnboardingSetupGuide({
  activePlatform,
  onSelectPlatform,
}: {
  activePlatform: GuidePlatform | null;
  onSelectPlatform: (platform: GuidePlatform | null) => void;
}) {
  const {lang, pal} = useApp();
  const [copiedCmd, setCopiedCmd] = useState<string | null>(null);
  const timerRef = useRef<ReturnType<typeof setTimeout> | null>(null);

  useEffect(() => {
    return () => {
      if (timerRef.current) clearTimeout(timerRef.current);
    };
  }, []);

  const toggle = (platform: GuidePlatform) => {
    onSelectPlatform(activePlatform === platform ? null : platform);
  };

  const copyCommand = (cmd: string) => {
    Clipboard.setString(cmd);
    setCopiedCmd(cmd);
    if (timerRef.current) clearTimeout(timerRef.current);
    timerRef.current = setTimeout(() => setCopiedCmd(null), 1800);
  };

  const guide = activePlatform ? SETUP_GUIDES[activePlatform] : null;

  return (
    <View style={[styles.wrap, {borderTopColor: pal.divider}]}>
      <View style={styles.footerRow}>
        <View style={styles.promptGroup}>
          <HelpCircleIcon size={16} color={pal.fg3} />
          <Text style={[styles.promptText, {color: pal.fg2}]}>
            {lang === 'zh' ? '获取配对码' : 'Instructions for'}
          </Text>
        </View>
        <View style={styles.pillGroup}>
          <TouchableOpacity
            testID={TestIds.pairing.guideMacos}
            accessibilityRole="button"
            accessibilityState={{selected: activePlatform === 'macos'}}
            accessibilityLabel={lang === 'zh' ? 'macOS 获取配对码说明' : 'macOS instructions'}
            onPress={() => toggle('macos')}
            activeOpacity={0.75}
            style={[
              styles.pill,
              {
                borderColor: activePlatform === 'macos' ? BRAND : pal.divider,
                backgroundColor: activePlatform === 'macos' ? pal.rowSelected : pal.raised,
              },
            ]}>
            <LaptopIcon size={16} color={activePlatform === 'macos' ? BRAND : pal.fg2} />
            <Text style={[styles.pillText, {color: activePlatform === 'macos' ? pal.fg : pal.fg2}]}>
              macOS
            </Text>
          </TouchableOpacity>
          <TouchableOpacity
            testID={TestIds.pairing.guideLinux}
            accessibilityRole="button"
            accessibilityState={{selected: activePlatform === 'linux'}}
            accessibilityLabel={lang === 'zh' ? 'Linux 获取配对码说明' : 'Linux instructions'}
            onPress={() => toggle('linux')}
            activeOpacity={0.75}
            style={[
              styles.pill,
              {
                borderColor: activePlatform === 'linux' ? BRAND : pal.divider,
                backgroundColor: activePlatform === 'linux' ? pal.rowSelected : pal.raised,
              },
            ]}>
            <TerminalOsIcon size={16} color={activePlatform === 'linux' ? BRAND : pal.fg2} />
            <Text style={[styles.pillText, {color: activePlatform === 'linux' ? pal.fg : pal.fg2}]}>
              Linux
            </Text>
          </TouchableOpacity>
        </View>
      </View>

      {guide && (
        <View
          testID={`pairing-guide-card-${guide.platform}`}
          style={[styles.card, {backgroundColor: pal.raised, borderColor: pal.divider}]}>
          <Text style={[styles.cardTitle, {color: pal.fg}]}>
            {guide.title[lang]}
          </Text>
          {guide.steps.map((step, index) => {
            const cmd = step.command;
            const isCopied = !!cmd && copiedCmd === cmd;
            return (
              <View key={`${guide.platform}-${index}`} style={styles.stepBlock}>
                <View style={styles.stepRow}>
                  <View style={[styles.stepNum, {backgroundColor: pal.surface, borderColor: pal.divider}]}>
                    <Text style={[styles.stepNumText, {color: pal.fg2}]}>{index + 1}</Text>
                  </View>
                  <Text style={[styles.stepText, {color: pal.fg2}]}>{step[lang]}</Text>
                </View>
                {cmd && (
                  <View style={[styles.cmdRow, {backgroundColor: pal.surface, borderColor: pal.divider}]}>
                    <Text
                      style={[styles.cmdText, {color: pal.fg}]}
                      selectable
                      numberOfLines={2}>
                      {cmd}
                    </Text>
                    <TouchableOpacity
                      testID={`pairing-guide-copy-${guide.platform}-${index}`}
                      accessibilityRole="button"
                      accessibilityLabel={isCopied ? (lang === 'zh' ? '已复制' : 'Copied') : (lang === 'zh' ? `复制 ${cmd}` : `Copy ${cmd}`)}
                      onPress={() => copyCommand(cmd)}
                      activeOpacity={0.7}
                      style={[styles.copyBtn, {borderColor: pal.divider, backgroundColor: pal.raised}]}>
                      {isCopied ? (
                        <CheckIcon size={16} color={StatusColor.idle} />
                      ) : (
                        <CopyIcon size={16} color={pal.fg2} />
                      )}
                      <Text style={[styles.copyBtnText, {color: isCopied ? StatusColor.idle : pal.fg2}]}>
                        {isCopied ? (lang === 'zh' ? '已复制' : 'Copied') : (lang === 'zh' ? '复制' : 'Copy')}
                      </Text>
                    </TouchableOpacity>
                  </View>
                )}
              </View>
            );
          })}
        </View>
      )}
    </View>
  );
}

const styles = StyleSheet.create({
  wrap: {
    marginTop: 20,
    paddingTop: 16,
    borderTopWidth: StyleSheet.hairlineWidth,
  },
  footerRow: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    flexWrap: 'wrap',
    gap: 8,
  },
  promptGroup: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 6,
  },
  promptText: {
    fontSize: 13,
    fontWeight: '500',
  },
  pillGroup: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 8,
  },
  pill: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 6,
    minHeight: 36,
    paddingHorizontal: 12,
    paddingVertical: 6,
    borderRadius: 18,
    borderWidth: 1,
  },
  pillText: {
    fontSize: 13,
    fontWeight: '600',
  },
  card: {
    marginTop: 12,
    padding: 14,
    borderRadius: 16,
    borderWidth: StyleSheet.hairlineWidth,
    gap: 12,
  },
  cardTitle: {
    fontSize: 13.5,
    fontWeight: '600',
  },
  stepBlock: {
    gap: 8,
  },
  stepRow: {
    flexDirection: 'row',
    alignItems: 'flex-start',
    gap: 8,
  },
  stepNum: {
    width: 20,
    height: 20,
    borderRadius: 10,
    borderWidth: StyleSheet.hairlineWidth,
    alignItems: 'center',
    justifyContent: 'center',
    marginTop: 1,
  },
  stepNumText: {
    fontSize: 11,
    fontWeight: '700',
  },
  stepText: {
    flex: 1,
    fontSize: 13,
    lineHeight: 18,
  },
  cmdRow: {
    marginLeft: 28,
    flexDirection: 'row',
    alignItems: 'center',
    gap: 8,
    paddingLeft: 10,
    paddingRight: 6,
    paddingVertical: 6,
    borderRadius: 10,
    borderWidth: StyleSheet.hairlineWidth,
  },
  cmdText: {
    flex: 1,
    fontFamily: MONO_FONT,
    fontSize: 12,
    lineHeight: 16,
  },
  copyBtn: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 4,
    paddingHorizontal: 10,
    paddingVertical: 6,
    borderRadius: 8,
    borderWidth: StyleSheet.hairlineWidth,
  },
  copyBtnText: {
    fontSize: 12,
    fontWeight: '600',
  },
});
