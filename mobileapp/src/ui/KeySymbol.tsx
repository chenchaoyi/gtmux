import React from 'react';
import Svg, {Path} from 'react-native-svg';

// Key legends use one stroke system even when the OS keyboard font is missing.
const symbols = {
  control: 'M4 16l8-8 8 8',
  alt: 'M2 5h5l9 14h6M14 5h8',
  shift: 'M3 12l9-9 9 9h-5v8H8v-8z',
  interrupt: 'M8 3h8l5 5v8l-5 5H8l-5-5V8z M9 9h6v6H9z',
  eof: 'M10 4H5a1 1 0 0 0-1 1v14a1 1 0 0 0 1 1h5M10 12h11m-5-5 5 5-5 5',
  clear: 'M9 19H6l-4-4L14 3l7 7-9 9H9zM7 10l7 7M12 19h10',
  ArrowUp: 'M12 20V4m-7 7 7-7 7 7',
  ArrowDown: 'M12 4v16m-7-7 7 7 7-7',
  ArrowLeft: 'M20 12H4m7-7-7 7 7 7',
  ArrowRight: 'M4 12h16m-7-7 7 7-7 7',
  Home: 'M4 5v14m16-7H8m6-6-6 6 6 6',
  End: 'M20 5v14M4 12h12m-6-6 6 6-6 6',
  PageUp: 'M5 4h14M12 21V8m-6 6 6-6 6 6',
  PageDown: 'M5 20h14M12 3v13m-6-6 6 6 6-6',
  Insert: 'M5 20h14M12 4v12m-6-6h12',
  Delete: 'M3 5h12l7 7-7 7H3zM8 9l6 6m0-6-6 6',
  Backspace: 'M21 5H9l-7 7 7 7h12zM16 9l-6 6m0-6 6 6',
  Tab: 'M3 12h14m-6-6 6 6-6 6M21 5v14',
  Escape: 'M19 19v-5a9 9 0 0 0-9-9H4m5-3L4 5l4 5',
  Enter: 'M21 5v9H3m6-6-6 6 6 6',
  Space: 'M3 9v6h18V9',
  prompt: 'M4 6l6 6-6 6m9 0h7',
  alert: 'M12 3 2 21h20zM12 10v4m0 3v.2',
};

export type KeySymbolName = keyof typeof symbols;

export function hasKeySymbol(key: string): key is KeySymbolName {
  return Object.prototype.hasOwnProperty.call(symbols, key);
}

export function KeySymbol({name, size = 20, color}: {
  name: KeySymbolName;
  size?: number;
  color: string;
}) {
  return (
    <Svg width={size} height={size} viewBox="0 0 24 24" fill="none" accessible={false}>
      <Path d={symbols[name]} stroke={color} strokeWidth={1.8}
        strokeLinecap="round" strokeLinejoin="round" />
    </Svg>
  );
}
