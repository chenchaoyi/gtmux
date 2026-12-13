// Crisp vector stroke icons (>= 16px) for progressive onboarding and pairing controls.

import React from 'react';
import Svg, {Circle, Line, Path, Rect} from 'react-native-svg';

export interface OnboardingIconProps {
  size?: number;
  color: string;
}

const strokeProps = (color: string) => ({
  stroke: color,
  strokeWidth: 1.8,
  fill: 'none' as const,
  strokeLinecap: 'round' as const,
  strokeLinejoin: 'round' as const,
});

export function QrIcon({size = 18, color}: OnboardingIconProps) {
  const s = strokeProps(color);
  return (
    <Svg width={size} height={size} viewBox="0 0 24 24">
      <Rect x="3" y="3" width="7" height="7" rx="1.5" {...s} />
      <Rect x="14" y="3" width="7" height="7" rx="1.5" {...s} />
      <Rect x="3" y="14" width="7" height="7" rx="1.5" {...s} />
      <Path d="M14 14h3v3h-3z" {...s} />
      <Path d="M21 14v3h-1.5" {...s} />
      <Path d="M14 21h3" {...s} />
      <Path d="M21 20v1h-1" {...s} />
    </Svg>
  );
}

export function ChevronLeftIcon({size = 18, color}: OnboardingIconProps) {
  const s = strokeProps(color);
  return (
    <Svg width={size} height={size} viewBox="0 0 24 24">
      <Path d="M15 6l-6 6 6 6" {...s} />
    </Svg>
  );
}

export function CloseIcon({size = 18, color}: OnboardingIconProps) {
  const s = strokeProps(color);
  return (
    <Svg width={size} height={size} viewBox="0 0 24 24">
      <Line x1="6" y1="6" x2="18" y2="18" {...s} />
      <Line x1="18" y1="6" x2="6" y2="18" {...s} />
    </Svg>
  );
}

export function GearIcon({size = 18, color}: OnboardingIconProps) {
  const s = strokeProps(color);
  return (
    <Svg width={size} height={size} viewBox="0 0 24 24">
      <Circle cx="12" cy="12" r="3" {...s} />
      <Path
        d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 1 1-2.83 2.83l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 1 1-4 0v-.09a1.65 1.65 0 0 0-1-1.51 1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 1 1-2.83-2.83l.06-.06a1.65 1.65 0 0 0 .33-1.82 1.65 1.65 0 0 0-1.51-1H3a2 2 0 1 1 0-4h.09a1.65 1.65 0 0 0 1.51-1 1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 1 1 2.83-2.83l.06.06a1.65 1.65 0 0 0 1.82.33h.08a1.65 1.65 0 0 0 .92-1.51V3a2 2 0 1 1 4 0v.09a1.65 1.65 0 0 0 1 1.51 1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 1 1 2.83 2.83l-.06.06a1.65 1.65 0 0 0-.33 1.82v.08a1.65 1.65 0 0 0 1.51.92H21a2 2 0 1 1 0 4h-.09a1.65 1.65 0 0 0-1.51 1Z"
        {...s}
      />
    </Svg>
  );
}

export function ServerIcon({size = 18, color}: OnboardingIconProps) {
  const s = strokeProps(color);
  return (
    <Svg width={size} height={size} viewBox="0 0 24 24">
      <Rect x="3" y="4" width="18" height="7" rx="1.8" {...s} />
      <Rect x="3" y="13" width="18" height="7" rx="1.8" {...s} />
      <Line x1="7" y1="7.5" x2="7.01" y2="7.5" {...s} />
      <Line x1="7" y1="16.5" x2="7.01" y2="16.5" {...s} />
    </Svg>
  );
}

export function LaptopIcon({size = 16, color}: OnboardingIconProps) {
  const s = strokeProps(color);
  return (
    <Svg width={size} height={size} viewBox="0 0 24 24">
      <Rect x="4" y="5" width="16" height="11" rx="1.8" {...s} />
      <Path d="M2 19h20" {...s} />
    </Svg>
  );
}

export function TerminalOsIcon({size = 16, color}: OnboardingIconProps) {
  const s = strokeProps(color);
  return (
    <Svg width={size} height={size} viewBox="0 0 24 24">
      <Rect x="3" y="4" width="18" height="16" rx="2" {...s} />
      <Path d="M7.5 9.5l3 2.5-3 2.5" {...s} />
      <Line x1="12.5" y1="14.5" x2="16.5" y2="14.5" {...s} />
    </Svg>
  );
}

export function HelpCircleIcon({size = 16, color}: OnboardingIconProps) {
  const s = strokeProps(color);
  return (
    <Svg width={size} height={size} viewBox="0 0 24 24">
      <Circle cx="12" cy="12" r="9" {...s} />
      <Path d="M9.5 9.5a2.5 2.5 0 0 1 4.9.8c0 1.6-2.4 2-2.4 3.2" {...s} />
      <Line x1="12" y1="17" x2="12.01" y2="17" {...s} />
    </Svg>
  );
}

export function CopyIcon({size = 16, color}: OnboardingIconProps) {
  const s = strokeProps(color);
  return (
    <Svg width={size} height={size} viewBox="0 0 24 24">
      <Rect x="9" y="9" width="11" height="11" rx="2" {...s} />
      <Path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1" {...s} />
    </Svg>
  );
}

export function CheckIcon({size = 16, color}: OnboardingIconProps) {
  const s = strokeProps(color);
  return (
    <Svg width={size} height={size} viewBox="0 0 24 24">
      <Path d="M5 12.5l4.5 4.5L19 7.5" {...s} />
    </Svg>
  );
}

export function PlayCircleIcon({size = 16, color}: OnboardingIconProps) {
  const s = strokeProps(color);
  return (
    <Svg width={size} height={size} viewBox="0 0 24 24">
      <Circle cx="12" cy="12" r="9" {...s} />
      <Path d="M10 8.8l5.2 3.2-5.2 3.2V8.8z" {...s} />
    </Svg>
  );
}
