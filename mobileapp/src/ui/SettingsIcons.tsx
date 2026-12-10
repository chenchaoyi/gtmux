// SettingsIcons — a small set of flat outline icons for the Settings rows
// (SF-Symbols-ish: stroked, 24-grid, round caps), so each preference reads at a
// glance like the rest of the app. Color encodes nothing — pass the UI tint.

import React from 'react';
import Svg, {Path, Circle, Rect, Line} from 'react-native-svg';

export type IconName =
  | 'trace'
  | 'diff'
  | 'terminal'
  | 'history'
  | 'usage'
  | 'insights'
  | 'knowledge'
  | 'sparkle'
  | 'server'
  | 'phone'
  | 'palette'
  | 'layout'
  | 'display'
  | 'wrap'
  | 'originalWidth'
  | 'return'
  | 'bell'
  | 'bellOff'
  | 'globe'
  | 'info'
  | 'share'
  | 'swap'
  | 'person'
  | 'pencil'
  | 'disconnect'
  | 'copy'
  | 'trash'
  | 'check'
  | 'chevronDown'
  | 'topicCorrections'
  | 'topicPitfalls'
  | 'topicWorkflows'
  | 'topicBestPractices'
  | 'topicEnvironment'
  | 'topicAccounts'
  | 'topicCustom';

export function SIcon({name, size = 22, color}: {name: IconName; size?: number; color: string}) {
  const s = {stroke: color, strokeWidth: 1.8, fill: 'none' as const, strokeLinecap: 'round' as const, strokeLinejoin: 'round' as const};
  const body = (() => {
    switch (name) {
      case 'trace':
        return <><Path d="M4 5h16M4 12h16M4 19h16" {...s} /><Circle cx="8" cy="5" r="2" {...s} /><Circle cx="16" cy="12" r="2" {...s} /><Circle cx="10" cy="19" r="2" {...s} /></>;
      case 'diff':
        return <Path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8Z M14 2v6h6 M9 12h6 M12 9v6 M9 18h6" {...s} />;
      case 'terminal':
        return <><Rect x="3" y="4" width="18" height="16" rx="2" {...s} /><Path d="m7.5 9.5 3 2.5-3 2.5M12.5 14.5h4" {...s} /></>;
      case 'history':
        return <><Path d="M3 11a9 9 0 1 1 2.6 7" {...s} /><Path d="M3 5v6h6M12 7v5l3 2" {...s} /></>;
      case 'usage':
        return <><Path d="M3 20h18" {...s} /><Rect x="5" y="11" width="3" height="6" rx=".5" {...s} /><Rect x="10.5" y="7" width="3" height="10" rx=".5" {...s} /><Rect x="16" y="3" width="3" height="14" rx=".5" {...s} /></>;
      case 'insights':
        return (
          <>
            <Path d="M3 17l5.5-5.5 4 4L20 8" {...s} />
            <Path d="M15.5 8H20v4.5" {...s} />
            <Path d="M3 20.5h18" {...s} />
          </>
        );
      case 'knowledge':
        return <><Path d="M12 6C9 4 6 3.5 3 4v15c3-.5 6 0 9 2 3-2 6-2.5 9-2V4c-3-.5-6 0-9 2Z" {...s} /><Path d="M12 6v15" {...s} /></>;

      case 'server':
        return (
          <>
            <Rect x="3" y="4" width="18" height="7" rx="1.5" {...s} />
            <Rect x="3" y="13" width="18" height="7" rx="1.5" {...s} />
            <Line x1="7" y1="7.5" x2="7.01" y2="7.5" {...s} />
            <Line x1="7" y1="16.5" x2="7.01" y2="16.5" {...s} />
          </>
        );
      case 'phone':
        return (
          <>
            <Rect x="6.5" y="3" width="11" height="18" rx="2.4" {...s} />
            <Line x1="10.5" y1="18" x2="13.5" y2="18" {...s} />
          </>
        );
      case 'palette':
        return (
          <>
            <Path d="M12 3a9 9 0 1 0 0 18c1 0 1.5-.8 1.5-1.5 0-.4-.2-.7-.4-1-.2-.3-.4-.6-.4-1 0-.8.7-1.5 1.5-1.5H16a5 5 0 0 0 5-5c0-4.4-4-8-9-8Z" {...s} />
            <Circle cx="7.5" cy="11" r="1" {...s} />
            <Circle cx="10" cy="7" r="1" {...s} />
            <Circle cx="14.5" cy="7.2" r="1" {...s} />
          </>
        );
      case 'layout':
        return (
          <>
            <Rect x="3" y="4" width="18" height="16" rx="2" {...s} />
            <Line x1="10" y1="4" x2="10" y2="20" {...s} />
          </>
        );
      case 'display':
        return (
          <>
            <Path d="M4 6h5m4 0h7M4 12h10m4 0h2M4 18h3m4 0h9" {...s} />
            <Circle cx="11" cy="6" r="2" {...s} />
            <Circle cx="16" cy="12" r="2" {...s} />
            <Circle cx="9" cy="18" r="2" {...s} />
          </>
        );
      case 'wrap':
        return (
          <>
            <Path d="M4 5h16M4 10h13a3 3 0 0 1 0 6h-4M4 16h4M4 21h12" {...s} />
            <Path d="m15 14-2 2 2 2" {...s} />
          </>
        );
      case 'originalWidth':
        return (
          <>
            <Path d="M4 5h16M4 10h16M4 15h16M4 21h16" {...s} />
            <Path d="m6 19-2 2 2 2m12-4 2 2-2 2" {...s} />
          </>
        );
      case 'return':
        return (
          <>
            <Path d="M20 6v4a3 3 0 0 1-3 3H5" {...s} />
            <Path d="M8 10l-3 3 3 3" {...s} />
          </>
        );
      case 'bell':
        return (
          <>
            <Path d="M18 8a6 6 0 1 0-12 0c0 5-2 6-2 6h16s-2-1-2-6Z" {...s} />
            <Path d="M10.5 20a2 2 0 0 0 3 0" {...s} />
          </>
        );
      // A muted source on the Servers list: the same bell, struck through.
      case 'bellOff':
        return (
          <>
            <Path d="M18 8a6 6 0 1 0-12 0c0 5-2 6-2 6h16s-2-1-2-6Z" {...s} />
            <Path d="M10.5 20a2 2 0 0 0 3 0" {...s} />
            <Line x1="3.5" y1="3.5" x2="20.5" y2="20.5" {...s} />
          </>
        );
      case 'globe':
        return (
          <>
            <Circle cx="12" cy="12" r="9" {...s} />
            <Line x1="3" y1="12" x2="21" y2="12" {...s} />
            <Path d="M12 3a14 14 0 0 1 0 18 14 14 0 0 1 0-18Z" {...s} />
          </>
        );
      // What's new: a release, not a share. It carried the share icon, the same one
      // "Export the copy" uses, which said "this sends something somewhere".
      case 'sparkle':
        return (
          <>
            <Path d="M12 3.5l1.9 4.6 4.6 1.9-4.6 1.9L12 16.5l-1.9-4.6L5.5 10l4.6-1.9z" {...s} />
            <Line x1="18" y1="16" x2="18" y2="20" {...s} />
            <Line x1="16" y1="18" x2="20" y2="18" {...s} />
          </>
        );
      case 'info':
        return (
          <>
            <Circle cx="12" cy="12" r="9" {...s} />
            <Line x1="12" y1="11" x2="12" y2="16" {...s} />
            <Line x1="12" y1="8" x2="12.01" y2="8" {...s} />
          </>
        );
      case 'share':
        return (
          <>
            <Path d="M14 5h5v5" {...s} />
            <Path d="M19 5l-8 8" {...s} />
            <Path d="M18 14v4a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2h4" {...s} />
          </>
        );
      case 'check':
        return <Path d="M5 12.5l4.5 4.5L19 7.5" {...s} />;
      case 'chevronDown':
        return <Path d="M6 9.5l6 6 6-6" {...s} />;
      case 'swap':
        return (
          <>
            <Path d="M7 4 4 7l3 3" {...s} />
            <Path d="M4 7h13" {...s} />
            <Path d="M17 20l3-3-3-3" {...s} />
            <Path d="M20 17H7" {...s} />
          </>
        );
      case 'person':
        return (
          <>
            <Circle cx={12} cy={8} r={3.4} {...s} />
            <Path d="M5.5 19.5c0-3.6 2.9-5.8 6.5-5.8s6.5 2.2 6.5 5.8" {...s} />
          </>
        );
      case 'pencil':
        return (
          <>
            <Path d="M4 20h4L19 9l-4-4L4 16z" {...s} />
            <Path d="M13.5 6.5l4 4" {...s} />
          </>
        );
      // Leaving a door: drop the live link to a Mac (Disconnect), which keeps it saved.
      case 'disconnect':
        return (
          <>
            <Path d="M14 4h4a2 2 0 0 1 2 2v12a2 2 0 0 1-2 2h-4" {...s} />
            <Path d="M10 8l-4 4 4 4" {...s} />
            <Path d="M6 12h10" {...s} />
          </>
        );
      case 'copy':
        return (
          <>
            <Rect x="8" y="8" width="12" height="12" rx="2" {...s} />
            <Path d="M16 8V6a2 2 0 0 0-2-2H6a2 2 0 0 0-2 2v8a2 2 0 0 0 2 2h2" {...s} />
          </>
        );
      case 'trash':
        return (
          <>
            <Path d="M4 7h16" {...s} />
            <Path d="M9 7V5a1 1 0 0 1 1-1h4a1 1 0 0 1 1 1v2" {...s} />
            <Path d="M6 7l1 13a1 1 0 0 0 1 1h8a1 1 0 0 0 1-1l1-13" {...s} />
          </>
        );
      case 'topicCorrections':
        return (
          <>
            <Circle cx="12" cy="12" r="9" {...s} />
            <Path d="M9.5 8.5 7 11l2.5 2.5" {...s} />
            <Path d="M7.5 11H14a2.5 2.5 0 0 1 0 5h-2.5" {...s} />
          </>
        );
      case 'topicPitfalls':
        return (
          <>
            <Path d="M10.4 4.2 2.9 17.5A1.8 1.8 0 0 0 4.5 20.2h15a1.8 1.8 0 0 0 1.6-2.7L13.6 4.2a1.8 1.8 0 0 0-3.2 0Z" {...s} />
            <Path d="M12 9.2v4.3" {...s} />
            <Path d="M12 16.5h.01" {...s} />
          </>
        );
      case 'topicWorkflows':
        return (
          <>
            <Rect x="3" y="4.5" width="18" height="15" rx="2.2" {...s} />
            <Path d="M7.5 9h.01M10.5 9h6M7.5 12h.01M10.5 12h6M7.5 15h.01M10.5 15h4.5" {...s} />
          </>
        );
      case 'topicBestPractices':
        return (
          <>
            <Path d="M12 2.8l2.2 1.7 2.8-.2.9 2.6 2.3 1.6-.9 2.6.9 2.6-2.3 1.6-.9 2.6-2.8-.2L12 21.2l-2.2-1.7-2.8.2-.9-2.6-2.3-1.6.9-2.6-.9-2.6 2.3-1.6.9-2.6 2.8.2Z" {...s} />
            <Path d="M8.8 12.2l2.1 2.1 4.4-4.5" {...s} />
          </>
        );
      case 'topicEnvironment':
        return (
          <>
            <Rect x="3" y="4" width="18" height="12.5" rx="2" {...s} />
            <Path d="M8.5 20h7M12 16.5V20" {...s} />
          </>
        );
      case 'topicAccounts':
        return (
          <>
            <Circle cx="8.2" cy="14.5" r="3.7" {...s} />
            <Path d="M11 11.7 19.5 3.5M16.5 6.5l2.5 2.5M14 9l2 2" {...s} />
          </>
        );
      case 'topicCustom':
        return (
          <>
            <Path d="M4 11.2V5.8A1.8 1.8 0 0 1 5.8 4h5.4a1.8 1.8 0 0 1 1.3.5l7 7a1.8 1.8 0 0 1 0 2.5l-5.5 5.5a1.8 1.8 0 0 1-2.5 0l-7-7a1.8 1.8 0 0 1-.5-1.3Z" {...s} />
            <Circle cx="8.5" cy="8.5" r="1.1" {...s} />
          </>
        );
    }
  })();
  return (
    <Svg width={size} height={size} viewBox="0 0 24 24">
      {body}
    </Svg>
  );
}
