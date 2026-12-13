// Pure onboarding flow state machine, smart pasted-link detection, and bilingual
// OS setup guides for progressive mobile pairing.

import {PairResult, labelFromUrl, normalizeHost, parsePairLink, parsePairingQR, parseShareLink} from './qr';

export type OnboardingStep = 'welcome' | 'choose' | 'qr' | 'manual';
export type GuidePlatform = 'macos' | 'linux';

export interface StepBackResult {
  nextStep: OnboardingStep | null;
  closeGuide: boolean;
  dismiss: boolean;
}

export interface DetectedPastedLink {
  kind: PairResult['kind'];
  parsed: PairResult;
}

export interface SetupGuideStep {
  en: string;
  zh: string;
  command?: string;
}

export interface SetupGuideSpec {
  platform: GuidePlatform;
  label: string;
  title: {en: string; zh: string};
  steps: SetupGuideStep[];
}

// First-run launches begin at the Welcome Hero; returning users adding another
// server jump straight to the Connect choices sheet.
export function initialOnboardingStep(firstRun: boolean): OnboardingStep {
  return firstRun ? 'welcome' : 'choose';
}

// Back unwinds an expanded contextual OS guide first, then returns from qr or
// manual to choose, then returns from choose to welcome (first run) or signals
// dismissal (returning modal).
export function stepBack(
  step: OnboardingStep,
  firstRun: boolean,
  showingGuide: boolean,
): StepBackResult {
  if (showingGuide) {
    return {nextStep: step, closeGuide: true, dismiss: false};
  }
  if (step === 'qr' || step === 'manual') {
    return {nextStep: 'choose', closeGuide: false, dismiss: false};
  }
  if (step === 'choose') {
    if (firstRun) {
      return {nextStep: 'welcome', closeGuide: false, dismiss: false};
    }
    return {nextStep: null, closeGuide: false, dismiss: true};
  }
  return {nextStep: null, closeGuide: false, dismiss: true};
}

// Parse gtmux:// deep links into standard PairResult shapes so pasted custom
// scheme links work identically to https://.../#c=... and #code=... links.
function parseGtmuxSchemeLink(raw: string): PairResult | null {
  if (!/^gtmux:\/\//i.test(raw)) return null;
  const rest = raw.slice('gtmux://'.length).trim();
  if (!rest) return null;

  if (/^https?:\/\//i.test(rest)) {
    return parseShareLink(rest) ?? parsePairLink(rest);
  }

  const hashIdx = rest.indexOf('#');
  const beforeHash = hashIdx >= 0 ? rest.slice(0, hashIdx) : rest;
  const frag = hashIdx >= 0 ? rest.slice(hashIdx + 1) : '';
  const queryIdx = beforeHash.indexOf('?');
  const hostPath = (queryIdx >= 0 ? beforeHash.slice(0, queryIdx) : beforeHash).replace(/\/+$/, '');
  const query = queryIdx >= 0 ? beforeHash.slice(queryIdx + 1) : '';
  const combinedParams = [query, frag].filter(Boolean).join('&');

  const param = (name: string): string => {
    const m = new RegExp(`(?:^|&)${name}=([^&]+)`).exec(combinedParams);
    if (!m) return '';
    try {
      return decodeURIComponent(m[1]).trim();
    } catch {
      return m[1].trim();
    }
  };

  const explicitUrl = param('url');
  let base = '';
  if (explicitUrl) {
    base = normalizeHost(explicitUrl);
  } else if (hostPath && !/^(pair|connect|share)$/i.test(hostPath)) {
    const isLocal = /^(localhost|127\.|10\.|192\.168\.|172\.(1[6-9]|2\d|3[01])\.|[^/]+\.local(?::|$))/i.test(hostPath);
    base = normalizeHost(`${isLocal ? 'http' : 'https'}://${hostPath}`);
  }
  if (!base) return null;

  const shareCode = param('code');
  if (shareCode) {
    return {kind: 'guestCode', url: base, code: shareCode, name: labelFromUrl(base)};
  }
  const guestToken = param('g') || param('t');
  if (guestToken) {
    return {kind: 'guest', url: base, token: guestToken, name: labelFromUrl(base)};
  }
  const enrollCode = param('c') || param('enrollCode');
  if (enrollCode) {
    return {kind: 'enroll', url: base, enrollCode, name: labelFromUrl(base)};
  }
  return null;
}

// Detect complete pasted owner pairing links (#c=..., gtmux://..., pairing JSON)
// and guest share links (#code=..., #g=..., #t=...). Plain host addresses return null.
export function detectPastedLink(raw: string): DetectedPastedLink | null {
  const trimmed = raw.trim();
  if (!trimmed) return null;

  const guest = parseShareLink(trimmed);
  if (guest) return {kind: guest.kind, parsed: guest};

  const pair = parsePairLink(trimmed);
  if (pair) return {kind: pair.kind, parsed: pair};

  if (/^gtmux:\/\//i.test(trimmed)) {
    const custom = parseGtmuxSchemeLink(trimmed);
    if (custom) return {kind: custom.kind, parsed: custom};
    return null;
  }

  if (trimmed.startsWith('{') && trimmed.endsWith('}')) {
    try {
      const parsed = parsePairingQR(trimmed);
      return {kind: parsed.kind, parsed};
    } catch {
      return null;
    }
  }

  return null;
}

// True when the manual form has enough credentials to submit: either a complete
// pasted pairing/share link or both a normalized host address and a token/code.
export function canSubmitManual(host: string, token: string): boolean {
  if (detectPastedLink(host)) return true;
  return Boolean(normalizeHost(host) && token.trim());
}

export const SETUP_GUIDES: Record<GuidePlatform, SetupGuideSpec> = {
  macos: {
    platform: 'macos',
    label: 'macOS',
    title: {
      en: 'Pair from macOS',
      zh: '在 macOS 上获取配对码',
    },
    steps: [
      {
        en: 'Open Gtmux.app in the menu bar → Pair a device',
        zh: '打开菜单栏 Gtmux.app →「配对设备」',
      },
      {
        en: 'Or run in Terminal to show a QR code and pairing link:',
        zh: '或在终端运行命令生成二维码与配对链接：',
        command: 'gtmux pair',
      },
      {
        en: 'Not installed yet? Install with Homebrew:',
        zh: '尚未安装？使用 Homebrew 安装：',
        command: 'brew install chenchaoyi/tap/gtmux',
      },
    ],
  },
  linux: {
    platform: 'linux',
    label: 'Linux',
    title: {
      en: 'Pair from Linux',
      zh: '在 Linux 上获取配对码',
    },
    steps: [
      {
        en: 'Run on your Linux server to print a QR code and pairing link:',
        zh: '在 Linux 服务器运行命令生成二维码与配对链接：',
        command: 'gtmux pair',
      },
      {
        en: 'Not installed yet? Install gtmux first:',
        zh: '尚未安装？先安装 gtmux：',
        command: 'curl -fsSL https://downloads.gtmux.ccy.dev/install.sh | sh',
      },
    ],
  },
};
