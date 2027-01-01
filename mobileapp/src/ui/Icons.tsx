// Flat line icons for the composer toolbar (borrowed style from the reference set:
// thin stroke, rounded, monochrome — NOT skeuomorphic). react-native-svg.

import React from 'react';
import Svg, {Circle, Path, Rect} from 'react-native-svg';

export function ReloadIcon({size = 18, color = '#fff'}: {size?: number; color?: string}) {
  return <Svg width={size} height={size} viewBox="0 0 24 24" fill="none">
    <Path d="M20 10a8 8 0 1 0-1.8 7M20 4v6h-6" stroke={color} strokeWidth={1.6} strokeLinecap="round" strokeLinejoin="round" />
  </Svg>;
}

export function BookmarkIcon({size = 16, color = '#06B6D4', filled = false}: {size?: number; color?: string; filled?: boolean}) {
  return (
    <Svg width={size} height={size} viewBox="0 0 24 24" fill={filled ? color : 'none'}>
      <Path
        d="M19 21l-7-4-7 4V5a2 2 0 0 1 2-2h10a2 2 0 0 1 2 2z"
        stroke={color}
        strokeWidth={1.8}
        strokeLinecap="round"
        strokeLinejoin="round"
      />
    </Svg>
  );
}

export function InfoIcon({size = 20, color = '#fff'}: {size?: number; color?: string}) {
  return <Svg width={size} height={size} viewBox="0 0 24 24" fill="none">
    <Circle cx={12} cy={12} r={9} stroke={color} strokeWidth={1.5} />
    <Path d="M12 10.5v6M12 7.5h.01" stroke={color} strokeWidth={1.8} strokeLinecap="round" />
  </Svg>;
}

// A flat keyboard: rounded outline + key dots + a space bar (replaces the
// skeuomorphic ⌨ emoji glyph).
export function KeyboardIcon({size = 20, color = '#fff'}: {size?: number; color?: string}) {
  const s = size;
  return (
    <Svg width={s} height={s} viewBox="0 0 24 24" fill="none">
      <Rect x={2.5} y={6} width={19} height={12} rx={2.6} stroke={color} strokeWidth={1.5} />
      <Circle cx={6.5} cy={10} r={0.95} fill={color} />
      <Circle cx={10} cy={10} r={0.95} fill={color} />
      <Circle cx={13.5} cy={10} r={0.95} fill={color} />
      <Circle cx={17} cy={10} r={0.95} fill={color} />
      <Circle cx={6.5} cy={13.4} r={0.95} fill={color} />
      <Circle cx={17} cy={13.4} r={0.95} fill={color} />
      <Rect x={9} y={12.7} width={6} height={1.5} rx={0.75} fill={color} />
    </Svg>
  );
}

// Dismiss-keyboard: the keyboard outline with a down chevron below — the standard
// iOS "hide keyboard" glyph. Replaces the tiny "▾" that dismissed the composer.
export function KeyboardDismissIcon({size = 24, color = '#fff'}: {size?: number; color?: string}) {
  const s = size;
  return (
    <Svg width={s} height={s} viewBox="0 0 24 24" fill="none">
      <Rect x={2.5} y={3.5} width={19} height={11} rx={2.4} stroke={color} strokeWidth={1.5} />
      <Circle cx={6.5} cy={7} r={0.9} fill={color} />
      <Circle cx={10} cy={7} r={0.9} fill={color} />
      <Circle cx={13.5} cy={7} r={0.9} fill={color} />
      <Circle cx={17} cy={7} r={0.9} fill={color} />
      <Rect x={8.5} y={10} width={7} height={1.4} rx={0.7} fill={color} />
      <Path d="M8.5 18 L12 21 L15.5 18" stroke={color} strokeWidth={1.8} strokeLinecap="round" strokeLinejoin="round" />
    </Svg>
  );
}

// Photo library: a picture frame with a sun + a mountain ridge (the standard
// "photos" glyph). For the attach sheet.
export function PhotoLibraryIcon({size = 22, color = '#fff'}: {size?: number; color?: string}) {
  const s = size;
  return (
    <Svg width={s} height={s} viewBox="0 0 24 24" fill="none">
      <Rect x={3} y={5} width={18} height={14} rx={2.4} stroke={color} strokeWidth={1.6} />
      <Circle cx={8.3} cy={9.4} r={1.5} stroke={color} strokeWidth={1.4} />
      <Path d="M3.6 17.2 L9.4 11.8 L12.6 14.6 L15.6 12 L20.4 16.2" stroke={color} strokeWidth={1.6} strokeLinecap="round" strokeLinejoin="round" />
    </Svg>
  );
}

export function VideoIcon({size = 22, color = '#fff'}: {size?: number; color?: string}) {
  return (
    <Svg width={size} height={size} viewBox="0 0 24 24" fill="none">
      <Rect x={2} y={5} width={14} height={14} rx={3} stroke={color} strokeWidth={1.6} />
      <Path d="M16 10 L22 6.5 V17.5 L16 14" stroke={color} strokeWidth={1.6} strokeLinejoin="round" />
    </Svg>
  );
}

// Camera: a body with a top viewfinder bump + a lens. For "take photo".
export function CameraIcon({size = 22, color = '#fff'}: {size?: number; color?: string}) {
  const s = size;
  return (
    <Svg width={s} height={s} viewBox="0 0 24 24" fill="none">
      <Rect x={3} y={7.5} width={18} height={12} rx={2.4} stroke={color} strokeWidth={1.6} />
      <Path d="M8 7.5 L9.3 5.4 H14.7 L16 7.5" stroke={color} strokeWidth={1.6} strokeLinecap="round" strokeLinejoin="round" />
      <Circle cx={12} cy={13.5} r={3.1} stroke={color} strokeWidth={1.5} />
    </Svg>
  );
}

// Document with a folded corner. For "file".
export function FileIcon({size = 22, color = '#fff'}: {size?: number; color?: string}) {
  const s = size;
  return (
    <Svg width={s} height={s} viewBox="0 0 24 24" fill="none">
      <Path d="M6.8 3.2 H14 L18.6 7.8 V19.4 A1.6 1.6 0 0 1 17 21 H6.8 A1.6 1.6 0 0 1 5.2 19.4 V4.8 A1.6 1.6 0 0 1 6.8 3.2 Z" stroke={color} strokeWidth={1.6} strokeLinejoin="round" />
      <Path d="M13.8 3.4 V8 H18.4" stroke={color} strokeWidth={1.5} strokeLinecap="round" strokeLinejoin="round" />
    </Svg>
  );
}

// Clipboard. For "paste".
export function PasteIcon({size = 22, color = '#fff'}: {size?: number; color?: string}) {
  const s = size;
  return (
    <Svg width={s} height={s} viewBox="0 0 24 24" fill="none">
      <Rect x={4.8} y={4.6} width={14.4} height={16} rx={2.4} stroke={color} strokeWidth={1.6} />
      <Rect x={8.8} y={2.8} width={6.4} height={3.6} rx={1.4} stroke={color} strokeWidth={1.5} />
    </Svg>
  );
}

// Diagonal expand arrows (↗ ↙) — "open the full-screen compose editor". A crisp
// line icon in the composer's icon family (replaces the tiny, thin ⤢ glyph that
// read as an afterthought next to the + / ↑ buttons).
export function ExpandIcon({size = 20, color = '#fff'}: {size?: number; color?: string}) {
  const s = size;
  return (
    <Svg width={s} height={s} viewBox="0 0 24 24" fill="none">
      {/* top-right corner arrowhead */}
      <Path d="M14 5.5 H18.5 V10" stroke={color} strokeWidth={1.7} strokeLinecap="round" strokeLinejoin="round" />
      {/* bottom-left corner arrowhead */}
      <Path d="M10 18.5 H5.5 V14" stroke={color} strokeWidth={1.7} strokeLinecap="round" strokeLinejoin="round" />
      {/* the diagonal connecting the two corners */}
      <Path d="M17.8 6.2 L6.2 17.8" stroke={color} strokeWidth={1.7} strokeLinecap="round" strokeLinejoin="round" />
    </Svg>
  );
}

// Forward slash (/) — opens the Commands & Skills palette from the input row.
export function SlashCommandIcon({size = 18, color = '#fff'}: {size?: number; color?: string}) {
  const s = size;
  return (
    <Svg width={s} height={s} viewBox="0 0 24 24" fill="none">
      <Path d="M14.8 6.2 L9.2 17.8" stroke={color} strokeWidth={1.9} strokeLinecap="round" />
    </Svg>
  );
}

// A disclosure chevron for a collapsible section: points RIGHT when collapsed,
// rotates to point DOWN when open. Crisp at small sizes (the unicode ▸/▾ rendered
// tiny and faint). Same thin-stroke language as the rest of the set.
export function Chevron({size = 15, color = '#fff', open = false}: {size?: number; color?: string; open?: boolean}) {
  return (
    <Svg width={size} height={size} viewBox="0 0 24 24" fill="none" style={{transform: [{rotate: open ? '90deg' : '0deg'}]}}>
      <Path d="M9.5 6 L15.5 12 L9.5 18" stroke={color} strokeWidth={2} strokeLinecap="round" strokeLinejoin="round" />
    </Svg>
  );
}

// Same vertical expand/compress metaphor as the Mac pane browser's SF Symbols.
export function FoldAllIcon({size = 22, color = '#fff', collapsed = false}: {size?: number; color?: string; collapsed?: boolean}) {
  const arrows = collapsed
    ? 'M12 8V2 M9 5L12 2L15 5 M12 16V22 M9 19L12 22L15 19'
    : 'M12 2V8 M9 5L12 8L15 5 M12 22V16 M9 19L12 16L15 19';
  return <Svg width={size} height={size} viewBox="0 0 24 24" fill="none" accessible={false}>
    <Rect x={4} y={10} width={16} height={4} rx={1.3} stroke={color} strokeWidth={1.7} />
    <Path d={arrows} stroke={color} strokeWidth={1.7} strokeLinecap="round" strokeLinejoin="round" />
  </Svg>;
}

export function SearchIcon({size = 20, color = '#fff'}: {size?: number; color?: string}) {
  return <Svg width={size} height={size} viewBox="0 0 24 24" fill="none" accessible={false}>
    <Circle cx={10.5} cy={10.5} r={6.5} stroke={color} strokeWidth={1.8} />
    <Path d="M15.3 15.3L21 21" stroke={color} strokeWidth={1.8} strokeLinecap="round" />
  </Svg>;
}

// Panes: a window split into a big left pane + two stacked right panes — the tmux
// "all panes" glyph (tiered-pane-control). For the radar's Browse-all-panes entry.
export function PanesIcon({size = 20, color = '#fff'}: {size?: number; color?: string}) {
  const s = size;
  return (
    <Svg width={s} height={s} viewBox="0 0 24 24" fill="none">
      <Rect x={3} y={4.5} width={18} height={15} rx={2.4} stroke={color} strokeWidth={1.6} />
      {/* vertical split */}
      <Path d="M12 4.5 V19.5" stroke={color} strokeWidth={1.5} />
      {/* horizontal split on the right half only */}
      <Path d="M12 12 H21" stroke={color} strokeWidth={1.5} />
    </Svg>
  );
}

// A "history" clock: a clock face + hands + a counterclockwise back-arrow over the
// top — the standard recall-the-past glyph (replaces the "历史/History" word).
export function HistoryIcon({size = 20, color = '#fff'}: {size?: number; color?: string}) {
  const s = size;
  return (
    <Svg width={s} height={s} viewBox="0 0 24 24" fill="none">
      {/* clock face, open at the top-left for the arrow */}
      <Path d="M4.6 8.5 A8 8 0 1 1 4 12" stroke={color} strokeWidth={1.7} strokeLinecap="round" />
      {/* counterclockwise arrow head at the top-left */}
      <Path d="M2.6 5 L4.4 8.6 L8 7" stroke={color} strokeWidth={1.7} strokeLinecap="round" strokeLinejoin="round" />
      {/* clock hands → ~10:10 */}
      <Path d="M12 8 L12 12 L14.8 13.6" stroke={color} strokeWidth={1.7} strokeLinecap="round" strokeLinejoin="round" />
    </Svg>
  );
}

// Exit full screen: four arrows pulling INWARD to the corners — the universal "shrink
// back" glyph (every video player uses it).
//
// Deliberately not a single diagonal arrow. That one was tried and replaced, because on
// its own it reads as RESIZE ("make it bigger or smaller") rather than "leave". Four
// arrows converging have only one meaning, and unlike a "✕" they say WHICH thing is being
// left — a ✕ beside a body of text reads as "close this", and there is nothing here to
// close.
export function ExitFullScreenIcon({size = 20, color = '#fff'}: {size?: number; color?: string}) {
  const s = size;
  return (
    <Svg width={s} height={s} viewBox="0 0 24 24" fill="none">
      <Path d="M9 4v5H4" stroke={color} strokeWidth={2} strokeLinecap="round" strokeLinejoin="round" />
      <Path d="M15 4v5h5" stroke={color} strokeWidth={2} strokeLinecap="round" strokeLinejoin="round" />
      <Path d="M9 20v-5H4" stroke={color} strokeWidth={2} strokeLinecap="round" strokeLinejoin="round" />
      <Path d="M15 20v-5h5" stroke={color} strokeWidth={2} strokeLinecap="round" strokeLinejoin="round" />
    </Svg>
  );
}

// Arrow-to-bottom: a down arrow standing on a rule. A bare "↓" means scroll down; the
// rule under it is what says END of the log, which is where this control actually goes.
export function ArrowToBottomIcon({size = 20, color = '#fff'}: {size?: number; color?: string}) {
  const s = size;
  return (
    <Svg width={s} height={s} viewBox="0 0 24 24" fill="none">
      <Path d="M12 4v10.5" stroke={color} strokeWidth={2} strokeLinecap="round" />
      <Path d="M7.5 10.5L12 15l4.5-4.5" stroke={color} strokeWidth={2} strokeLinecap="round" strokeLinejoin="round" />
      <Path d="M5.5 19.5h13" stroke={color} strokeWidth={2} strokeLinecap="round" />
    </Svg>
  );
}

/** The regular shell's sidebar toggle: a window with its leading column marked. */
export function SidebarIcon({size = 20, color = '#fff'}: {size?: number; color?: string}) {
  return (
    <Svg width={size} height={size} viewBox="0 0 20 20" fill="none">
      <Rect x={2.5} y={4} width={15} height={12} rx={2.5} stroke={color} strokeWidth={1.6} />
      <Path d="M7.5 4v12" stroke={color} strokeWidth={1.6} />
    </Svg>
  );
}

// A terminal window with a plus, distinct from the composer's attachment plus.
export function NewSessionIcon({size = 20, color = '#fff'}: {size?: number; color?: string}) {
  return <Svg width={size} height={size} viewBox="0 0 24 24" fill="none" accessible={false}>
    <Rect x={3} y={4} width={18} height={16} rx={3} stroke={color} strokeWidth={1.7} />
    <Path d="M3 8 H21 M12 11 V17 M9 14 H15" stroke={color} strokeWidth={1.7} strokeLinecap="round" />
  </Svg>;
}

export function CheckIcon({size = 20, color = '#fff'}: {size?: number; color?: string}) {
  return <Svg width={size} height={size} viewBox="0 0 24 24" fill="none" accessible={false}>
    <Path d="m5 12 4 4L19 6" stroke={color} strokeWidth={1.7} strokeLinecap="round" strokeLinejoin="round" />
  </Svg>;
}

export function CopyIcon({size = 20, color = '#fff'}: {size?: number; color?: string}) {
  return <Svg width={size} height={size} viewBox="0 0 24 24" fill="none" accessible={false} stroke={color} strokeWidth={1.7} strokeLinecap="round" strokeLinejoin="round">
    <Rect x={4} y={8} width={12} height={13} rx={3} />
    <Path d="M9 8V6a3 3 0 0 1 3-3h5a3 3 0 0 1 3 3v8a3 3 0 0 1-3 3h-1" />
  </Svg>;
}

export function ShareIcon({size = 20, color = '#fff'}: {size?: number; color?: string}) {
  return <Svg width={size} height={size} viewBox="0 0 24 24" fill="none" accessible={false} stroke={color} strokeWidth={1.7} strokeLinecap="round" strokeLinejoin="round">
    <Path d="M12 15V3m-4 4 4-4 4 4M7 10H5v11h14V10h-2" />
  </Svg>;
}

export function CloseIcon({size = 14, color = '#fff'}: {size?: number; color?: string}) {
  return <Svg width={size} height={size} viewBox="0 0 24 24" fill="none" accessible={false}>
    <Path d="M18 6 6 18M6 6l12 12" stroke={color} strokeWidth={2} strokeLinecap="round" strokeLinejoin="round" />
  </Svg>;
}

// A question is an actionable conversation item, not another agent status.
export function QuestionBubbleIcon({size = 24, color = '#fff'}: {size?: number; color?: string}) {
  return <Svg width={size} height={size} viewBox="0 0 24 24" fill="none">
    <Path d="M6 3.5h12a2.5 2.5 0 0 1 2.5 2.5v10a2.5 2.5 0 0 1-2.5 2.5H9L3.5 22V6A2.5 2.5 0 0 1 6 3.5Z" stroke={color} strokeWidth={1.6} strokeLinejoin="round" />
    <Path d="M9.5 8a2.5 2.5 0 0 1 5 .5c0 1.5-2.5 1.5-2.5 3" stroke={color} strokeWidth={1.6} strokeLinecap="round" />
    <Path d="M12 14.5h.01" stroke={color} strokeWidth={2} strokeLinecap="round" />
  </Svg>;
}
