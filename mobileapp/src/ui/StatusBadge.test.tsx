import React from 'react';
import renderer, {act} from 'react-test-renderer';
import {Circle, Path} from 'react-native-svg';
import {StatusBadge} from './StatusBadge';
import {ERRORED_COLOR, StatusColor} from './theme';

describe('BG-SUB-005 StatusBadge idle+bg hourglass rendering', () => {
  test('BG-SUB-005 idle+bg renders amber hourglass instead of green finished checkmark', () => {
    let idleBg!: renderer.ReactTestRenderer;
    let plainIdle!: renderer.ReactTestRenderer;
    act(() => {
      idleBg = renderer.create(<StatusBadge status="idle" bg />);
      plainIdle = renderer.create(<StatusBadge status="idle" />);
    });

    const bgCircle = idleBg.root.findByType(Circle);
    const bgPath = idleBg.root.findByType(Path);
    expect(bgCircle.props.fill).toBe(ERRORED_COLOR);
    expect(bgPath.props.d).not.toBe('M4.8 8.3 L7 10.5 L11.2 5.6');

    const idleCircle = plainIdle.root.findByType(Circle);
    const idlePath = plainIdle.root.findByType(Path);
    expect(idleCircle.props.fill).toBe(StatusColor.idle);
    expect(idlePath.props.d).toBe('M4.8 8.3 L7 10.5 L11.2 5.6');

    act(() => {
      idleBg.unmount();
      plainIdle.unmount();
    });
  });
});
