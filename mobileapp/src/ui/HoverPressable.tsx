// HoverPressable — shared pointer-hover pressable for iPad trackpad / mouse targets
// (MOBILE §5). Tints with `hoverColor` (typically `pal.rowSelected`) while a pointer
// rests over the control; touch users see only the pressed feedback.

import React, {useState} from 'react';
import {Pressable, PressableProps, StyleProp, ViewStyle} from 'react-native';

export interface HoverPressableProps extends Omit<PressableProps, 'style'> {
  hoverColor?: string;
  activeOpacity?: number;
  style?: StyleProp<ViewStyle>;
}

export function HoverPressable({
  hoverColor,
  activeOpacity = 0.7,
  disabled,
  style,
  onHoverIn,
  onHoverOut,
  children,
  ...rest
}: HoverPressableProps) {
  const [hovered, setHovered] = useState(false);
  return (
    <Pressable
      {...rest}
      disabled={disabled}
      onHoverIn={e => {
        if (!disabled) setHovered(true);
        onHoverIn?.(e);
      }}
      onHoverOut={e => {
        setHovered(false);
        onHoverOut?.(e);
      }}
      style={({pressed}) => [
        style,
        hovered && !disabled && hoverColor ? {backgroundColor: hoverColor} : undefined,
        pressed && !disabled ? {opacity: activeOpacity} : undefined,
      ]}>
      {children}
    </Pressable>
  );
}
