import {DeviceEventEmitter, NativeModules} from 'react-native';
import {loadPushToken, getPushToken, resetLaunchNotificationForTesting, setupPush} from './index.android';

const native = {token: jest.fn(), initial: jest.fn(), badge: jest.fn(), addListener: jest.fn(), removeListeners: jest.fn()};
beforeEach(() => {
  NativeModules.PushNotifications = native;
  jest.clearAllMocks(); resetLaunchNotificationForTesting(); native.token.mockResolvedValue(null); native.initial.mockResolvedValue(null);
});
afterEach(() => {delete NativeModules.PushNotifications; DeviceEventEmitter.removeAllListeners('onPushToken');DeviceEventEmitter.removeAllListeners('onPushTap');});

test('missing configuration does not create a fake registration', async () => {
  const token = jest.fn(); const stop = await setupPush(jest.fn(),token,jest.fn());
  expect(token).not.toHaveBeenCalled(); expect(await loadPushToken()).toBeNull();stop();
});
test('FCM token refresh, one-use cold tap and live tap share lifecycle without executing digits', async () => {
  native.token.mockResolvedValue('synthetic-fcm-token');native.initial.mockResolvedValue({pane:'%12',server:'Test host',digit:'1'});
  const tap=jest.fn(), token=jest.fn(), reply=jest.fn();const stop=await setupPush(tap,token,reply);
  expect(token).toHaveBeenCalledWith('synthetic-fcm-token');expect(getPushToken()).toBe('synthetic-fcm-token');
  expect(tap).toHaveBeenCalledWith('%12','Test host');expect(reply).not.toHaveBeenCalled();
  DeviceEventEmitter.emit('onPushTap',{pane:'%13',server:'Test host'});expect(tap).toHaveBeenCalledTimes(2);
  DeviceEventEmitter.emit('onPushTap',{pane:'not-a-pane',server:'Test host'});expect(tap).toHaveBeenCalledTimes(2);
  DeviceEventEmitter.emit('onPushToken',{token:'rotated-synthetic-token'});expect(token).toHaveBeenLastCalledWith('rotated-synthetic-token');
  stop();DeviceEventEmitter.emit('onPushTap',{pane:'%14',server:'Test host'});expect(tap).toHaveBeenCalledTimes(2);
  const stopAgain=await setupPush(tap,token,reply);expect(native.initial).toHaveBeenCalledTimes(1);stopAgain();
});

test('MRU-001 aborted setupPush does not mark cold-start tap handled before live delivery', async () => {
  let resolveFirst!: (v: {pane: string; server: string} | null) => void;
  native.initial
    .mockImplementationOnce(() => new Promise(resolve => { resolveFirst = resolve; }))
    .mockResolvedValueOnce({pane: '%21', server: 'Test host'});
  const tap = jest.fn();
  const controller = new AbortController();
  const firstSetup = setupPush(tap, jest.fn(), jest.fn(), true, controller.signal);
  controller.abort();
  resolveFirst({pane: '%21', server: 'Test host'});
  const stop1 = await firstSetup;
  stop1();
  expect(tap).not.toHaveBeenCalled();

  const stop2 = await setupPush(tap, jest.fn(), jest.fn());
  expect(native.initial).toHaveBeenCalledTimes(2);
  expect(tap).toHaveBeenCalledWith('%21', 'Test host');
  stop2();
});
