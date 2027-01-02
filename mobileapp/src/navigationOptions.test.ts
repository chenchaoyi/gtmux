import {APP_STACK_OPTIONS, sessionStackOptions} from './navigationOptions';

test('ISBK-001 only supported iOS sessions opt into native interactive content pop', () => {
  expect(APP_STACK_OPTIONS.fullScreenGestureEnabled).toBe(false);
  expect(sessionStackOptions('ios', '26.5')).toEqual({fullScreenGestureEnabled: true});
  expect(sessionStackOptions('ios', '27.3').gestureEnabled).toBeUndefined();
  expect(sessionStackOptions('ios', '18.6').fullScreenGestureEnabled).toBe(false);
  expect(sessionStackOptions('android', 36).fullScreenGestureEnabled).toBe(false);
  expect(sessionStackOptions('ios', 'unknown').fullScreenGestureEnabled).toBe(false);
});
