import {CHROME_MAX_SCALE} from '../ui/textScale';

export interface RadarTitleLayout {
  fontSize: number;
  lineHeight: number;
  numberOfLines: 1 | 2;
  adjustsFontSizeToFit: boolean;
  minimumFontScale: number;
  ellipsizeMode: 'middle';
}

export interface RadarTitleLayoutOptions {
  sidebar?: boolean;
  reconnecting?: boolean;
  windowWidth?: number;
  fontScale?: number;
}

/**
 * Estimates horizontal visual width in em units for a machine display name.
 * CJK/fullwidth glyphs count as ~1.0 em while narrow Latin/punctuation glyphs
 * count less so medium names like "ccy Office MBP2025" size accurately on both
 * iOS and Android (where React Native's adjustsFontSizeToFit is unsupported).
 */
export function estimateTitleEmWidth(name: string): number {
  let em = 0;
  for (const ch of name) {
    const code = ch.codePointAt(0) ?? 0;
    if (
      (code >= 0x2e80 && code <= 0x9fff) ||
      (code >= 0xac00 && code <= 0xd7af) ||
      (code >= 0xf900 && code <= 0xfaff) ||
      (code >= 0xff00 && code <= 0xffef) ||
      code >= 0x20000
    ) {
      em += 1.02;
    } else if (ch === ' ' || ch === 'i' || ch === 'l' || ch === 'I' || ch === '1' || ch === '.' || ch === ':' || ch === '-') {
      em += 0.34;
    } else if (code >= 0x41 && code <= 0x5a) {
      em += 0.68;
    } else {
      em += 0.56;
    }
  }
  return em;
}

/**
 * Picks adaptive single-line sizing first (stepping down gently so medium-long
 * machine names fit completely without ellipsis), then switches to a compact
 * two-line layout (2 * 18pt = 36pt <= 40pt action button height, adding zero
 * vertical header height) with middle-ellipsis fallback so distinguishing
 * suffixes such as "MBP2025" or "-prod-02" stay visible.
 */
export function radarTitleLayout(name: string, opts: RadarTitleLayoutOptions = {}): RadarTitleLayout {
  const sidebar = !!opts.sidebar;
  const reconnecting = !!opts.reconnecting;
  const width = typeof opts.windowWidth === 'number' && opts.windowWidth > 0 ? opts.windowWidth : 390;
  const rawScale = typeof opts.fontScale === 'number' && opts.fontScale > 0 ? opts.fontScale : 1;
  const scale = Math.min(Math.max(1, rawScale), CHROME_MAX_SCALE);

  // Horizontal budget: phone subtracts outer padding (28pt), three right-side
  // buttons (132pt), and left dot + chevron + gap (~34pt). Sidebar owns a full
  // stacked row (~286pt inside the 320pt column).
  const baseBudget = sidebar ? 286 : Math.max(132, width - 194);
  const availableWidth = Math.max(96, baseBudget - (reconnecting ? 74 : 0));
  const em = estimateTitleEmWidth(name.trim());

  const candidates = sidebar ? [18, 16.5, 15.5] : [20, 18, 16.5];
  for (const fontSize of candidates) {
    if (em * fontSize * scale <= availableWidth) {
      return {
        fontSize,
        lineHeight: Math.round(fontSize * 1.25),
        numberOfLines: 1,
        adjustsFontSizeToFit: true,
        minimumFontScale: Math.max(0.78, Number((14.5 / fontSize).toFixed(2))),
        ellipsizeMode: 'middle',
      };
    }
  }

  return {
    fontSize: 15,
    lineHeight: 18,
    numberOfLines: 2,
    adjustsFontSizeToFit: false,
    minimumFontScale: 1,
    ellipsizeMode: 'middle',
  };
}
