import {captureWithRetry} from './captureRetry';

test('only retries a timed out screenshot once', () => {
  const log = jest.spyOn(console, 'warn').mockImplementation(() => {});
  try {
    const timeout = Object.assign(new Error('timeout'), {code: 'ETIMEDOUT'});
    const fail = () => { throw timeout; };
    const ok = jest.fn();
    captureWithRetry(ok);
    expect(ok).toHaveBeenCalledTimes(1);
    const slow = jest.fn().mockImplementationOnce(fail);
    captureWithRetry(slow);
    expect(slow).toHaveBeenCalledTimes(2);
    const stuck = jest.fn(fail);
    expect(() => captureWithRetry(stuck)).toThrow(timeout);
    expect(stuck).toHaveBeenCalledTimes(2);
    const broken = jest.fn(() => { throw new Error('disk full'); });
    expect(() => captureWithRetry(broken)).toThrow('disk full');
    expect(broken).toHaveBeenCalledTimes(1);
  } finally {
    log.mockRestore();
  }
});
