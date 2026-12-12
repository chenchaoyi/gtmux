// AgentAvatar — the agent's OFFICIAL tool icon, fetched over /api/icon (the Mac's gtmux
// serves the copy built into the CLI, assets/agent-icons, first, else the installed
// app's icon), falling back to a neutral monogram mark when there's no icon hint or the
// fetch 404s. The phone app itself bundles no third-party logo; the CLI's copies identify
// the agent only (DESIGN §6, assets/agent-icons/SOURCES.md). Color is never identity.
//
// Colors are passed in explicitly so it's safe on ANY surface — including the
// Chat reading surface. Match foreground and background from the same palette.
// Shared by the radar row and the chat view.

import React, {useEffect, useRef, useState} from 'react';
import {Image, Platform, StyleSheet, Text, View} from 'react-native';
import {Agent} from '../api/types';
import {agentMark} from './agentMark';
import {useAgentsOptional} from '../state/AgentsContext';

// A failed icon request must not be a permanent verdict. Every row for an agent asks
// for the SAME icon URI, so one row showing the monogram while its neighbours show the
// icon is never "this agent has no icon" — it is one request that did not land.
// Measured 2026-08-29 over 4G: 14 Claude rows, identical `icon` hints from the Mac, one
// monogram. The latch was per component instance and never reset, so that row stayed
// wrong for as long as it stayed mounted.
//
// Backoff, not a loop: an icon that is genuinely unreachable stops asking after these,
// and the monogram shows throughout the waiting so nothing flickers into a blank box.
const RETRY_MS = [800, 2500, 6000];

export function AgentAvatar({
  agent,
  size,
  radius,
  bg,
  fg,
  border,
}: {
  agent: Agent;
  size: number;
  radius: number;
  bg: string;
  fg: string;
  border?: string; // omit for no border (e.g. the dark chat surface)
}) {
  // Optional: the Demo screen renders this OUTSIDE an AgentsProvider. No client →
  // no icon fetch → the neutral monogram fallback (which is what Demo wants anyway).
  const client = useAgentsOptional()?.client ?? null;
  const icon = agent.icon && client ? client.iconUri(agent.agent) : null;
  const uri = icon?.uri ?? '';
  const [tries, setTries] = useState(0); // also the <Image> key: a bump re-requests
  const [errored, setErrored] = useState(false); // this attempt failed; the mark stands in
  const [gaveUp, setGaveUp] = useState(false);
  const timer = useRef<ReturnType<typeof setTimeout> | null>(null);

  // A different icon is a fresh question — it must never inherit the previous one's verdict.
  // The uri is built from the agent's NAME, so the Mac's hint (agent.icon) is watched too:
  // a hint that changed for the same agent is a new icon (MOBILE §2; %12, 2026-10-06).
  useEffect(() => {
    if (timer.current) {
      clearTimeout(timer.current);
      timer.current = null;
    }
    setTries(0);
    setErrored(false);
    setGaveUp(false);
  }, [uri, agent.icon]);

  useEffect(
    () => () => {
      if (timer.current) {
        clearTimeout(timer.current);
      }
    },
    [],
  );

  const onError = () => {
    setErrored(true);
    if (timer.current) {
      clearTimeout(timer.current);
      timer.current = null;
    }
    if (tries >= RETRY_MS.length) {
      setGaveUp(true); // out of tries — the icon is unreachable, not slow
      return;
    }
    timer.current = setTimeout(() => {
      timer.current = null;
      setErrored(false);
      setTries(n => n + 1);
    }, RETRY_MS[tries]);
  };

  const source = !gaveUp && !errored ? icon : null;
  // The icon endpoint serves the built-in whale for these registry names. Its ink
  // fills 97% of the source canvas; match the Mac's 80% content size on a white tile.
  const whale = ['dsh', 'deepseek harness'].includes((agent.agent || '').trim().toLowerCase());
  return (
    <View
      style={[
        styles.wrap,
        {
          width: size,
          height: size,
          borderRadius: radius,
          backgroundColor: source && whale ? '#FFFFFF' : bg,
          borderWidth: border ? StyleSheet.hairlineWidth : 0,
          borderColor: border,
        },
      ]}>
      {source ? (
        // RN 0.86 Android forwards request headers from the source-array path.
        // Keep authentication in headers, never in the icon URL.
        <Image key={tries} source={Platform.OS === 'android' ? [source] : source} style={[styles.img, whale && styles.whale]} resizeMode="contain" onError={onError} />
      ) : (
        // The mark is drawn to the avatar's own size, like SenderAvatar's: an icon, not
        // text to read, so it does not follow the system text size out of its box.
        <Text style={[styles.mono, {color: fg, fontSize: Math.round(size * 0.42)}]} allowFontScaling={false}>
          {agentMark(agent.agent)}
        </Text>
      )}
    </View>
  );
}

const styles = StyleSheet.create({
  wrap: {alignItems: 'center', justifyContent: 'center', overflow: 'hidden'},
  img: {width: '100%', height: '100%'},
  whale: {width: '80%', height: '80%'},
  mono: {fontWeight: '700'},
});
