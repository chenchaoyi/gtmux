import {GtmuxClient} from '../api/client';
import {
  parseLocalhostPreviewURL,
  splitTextWithLocalhostURLs,
  WebPreviewError,
  webPreviewErrorMessage,
} from './localhostUrl';

describe('parseLocalhostPreviewURL', () => {
  test('accepts explicit-port loopback HTTP URLs for 127.0.0.1, localhost, and [::1]', () => {
    expect(
      parseLocalhostPreviewURL('http://127.0.0.1:4321/writing/agent-delivery-testing-theory'),
    ).toEqual({
      url: 'http://127.0.0.1:4321/writing/agent-delivery-testing-theory',
      host: '127.0.0.1',
      port: 4321,
      hostPort: '127.0.0.1:4321',
      path: '/writing/agent-delivery-testing-theory',
    });

    expect(parseLocalhostPreviewURL('http://LOCALHOST:5173')).toEqual({
      url: 'http://localhost:5173/',
      host: 'localhost',
      port: 5173,
      hostPort: 'localhost:5173',
      path: '/',
    });

    expect(parseLocalhostPreviewURL('http://[::1]:3000/dashboard?tab=1#top')).toEqual({
      url: 'http://[::1]:3000/dashboard?tab=1#top',
      host: '[::1]',
      port: 3000,
      hostPort: '[::1]:3000',
      path: '/dashboard?tab=1#top',
    });

    // Supports @ in path/query and shorthand query/fragment without leading slash.
    expect(parseLocalhostPreviewURL('http://127.0.0.1:5173/@vite/client?email=a@b.com')).toEqual({
      url: 'http://127.0.0.1:5173/@vite/client?email=a@b.com',
      host: '127.0.0.1',
      port: 5173,
      hostPort: '127.0.0.1:5173',
      path: '/@vite/client?email=a@b.com',
    });
    expect(parseLocalhostPreviewURL('http://127.0.0.1:4321?draft=1')).toEqual({
      url: 'http://127.0.0.1:4321/?draft=1',
      host: '127.0.0.1',
      port: 4321,
      hostPort: '127.0.0.1:4321',
      path: '/?draft=1',
    });
    expect(parseLocalhostPreviewURL('http://localhost:3000#section')).toEqual({
      url: 'http://localhost:3000/#section',
      host: 'localhost',
      port: 3000,
      hostPort: 'localhost:3000',
      path: '/#section',
    });
  });

  test('rejects non-loopback, https, userinfo, portless, out-of-range, and malformed URLs', () => {
    const rejected = [
      '',
      'npm run dev',
      'https://127.0.0.1:4321/',
      'http://127.0.0.1',
      'http://localhost/foo',
      'http://127.0.0.1:0/',
      'http://127.0.0.1:70000/',
      'http://192.168.1.5:3000/',
      'http://example.com:3000/',
      'http://localhost.evil.com:3000/',
      'http://user:pass@127.0.0.1:4321/',
      'http://127.0.0.1:4321//evil',
      'http://127.0.0.1:4321/a\nb',
    ];
    for (const raw of rejected) {
      expect(parseLocalhostPreviewURL(raw)).toBeNull();
    }
  });
});

describe('splitTextWithLocalhostURLs', () => {
  test('extracts bare loopback URLs from English and Chinese prose without swallowing punctuation', () => {
    expect(
      splitTextWithLocalhostURLs(
        '预览已启动：http://127.0.0.1:4321/writing/post。另一个是 (http://localhost:5173/docs?a=1)，完。',
      ),
    ).toEqual([
      {t: 'text', s: '预览已启动：'},
      {
        t: 'preview',
        raw: 'http://127.0.0.1:4321/writing/post',
        target: {
          url: 'http://127.0.0.1:4321/writing/post',
          host: '127.0.0.1',
          port: 4321,
          hostPort: '127.0.0.1:4321',
          path: '/writing/post',
        },
      },
      {t: 'text', s: '。另一个是 ('},
      {
        t: 'preview',
        raw: 'http://localhost:5173/docs?a=1',
        target: {
          url: 'http://localhost:5173/docs?a=1',
          host: 'localhost',
          port: 5173,
          hostPort: 'localhost:5173',
          path: '/docs?a=1',
        },
      },
      {t: 'text', s: ')，完。'},
    ]);
  });

  test('keeps non-loopback text unchanged', () => {
    expect(splitTextWithLocalhostURLs('See https://example.com and http://localhost without port.')).toEqual([
      {t: 'text', s: 'See https://example.com and http://localhost without port.'},
    ]);
  });

  test('handles bracketed prose and query-only loopback URLs cleanly', () => {
    expect(
      splitTextWithLocalhostURLs('Check [http://127.0.0.1:4321/app] and http://localhost:5173?tab=2.'),
    ).toEqual([
      {t: 'text', s: 'Check ['},
      {
        t: 'preview',
        raw: 'http://127.0.0.1:4321/app',
        target: {
          url: 'http://127.0.0.1:4321/app',
          host: '127.0.0.1',
          port: 4321,
          hostPort: '127.0.0.1:4321',
          path: '/app',
        },
      },
      {t: 'text', s: '] and '},
      {
        t: 'preview',
        raw: 'http://localhost:5173?tab=2',
        target: {
          url: 'http://localhost:5173/?tab=2',
          host: 'localhost',
          port: 5173,
          hostPort: 'localhost:5173',
          path: '/?tab=2',
        },
      },
      {t: 'text', s: '.'},
    ]);
  });
});

describe('GtmuxClient.webPreviewRequest', () => {
  test('supports path-prefixed shared tunnels with basePath while keeping dedicated origins empty', () => {
    const sharedTunnel = new GtmuxClient('https://tunnel.ccy.dev/p35047', 'tok');
    expect(sharedTunnel.webPreviewRequest('http://127.0.0.1:4321/writing/post', 'en')).toMatchObject({
      sessionURL: 'https://tunnel.ccy.dev/p35047/api/preview/sessions',
      baseURL: 'https://tunnel.ccy.dev/p35047',
      basePath: '/p35047',
      url: 'http://127.0.0.1:4321/writing/post',
      title: '127.0.0.1:4321',
      lang: 'en',
    });

    const malformedTunnel = new GtmuxClient('https://tunnel.ccy.dev/p35047/../bad', 'tok');
    expect(() => malformedTunnel.webPreviewRequest('http://127.0.0.1:4321/', 'en')).toThrow(WebPreviewError);
    try {
      malformedTunnel.webPreviewRequest('http://127.0.0.1:4321/', 'en');
    } catch (err) {
      expect((err as WebPreviewError).reason).toBe('unsupported_route');
    }

    const dedicated = new GtmuxClient('https://mac.gtmux.ccy.dev', 'tok');
    const req = dedicated.webPreviewRequest('http://127.0.0.1:4321/app', 'zh');
    expect(req).toMatchObject({
      sessionURL: 'https://mac.gtmux.ccy.dev/api/preview/sessions',
      baseURL: 'https://mac.gtmux.ccy.dev',
      url: 'http://127.0.0.1:4321/app',
      title: '127.0.0.1:4321',
      lang: 'zh',
    });
    expect(req.basePath).toBeUndefined();
  });
});

describe('webPreviewErrorMessage', () => {
  test('returns localized messages for all reasons', () => {
    expect(webPreviewErrorMessage('unsupported', false)).toContain('unavailable');
    expect(webPreviewErrorMessage('unsupported_route', true)).toContain('路径前缀');
    expect(webPreviewErrorMessage('forbidden', true)).toContain('已配对');
    expect(webPreviewErrorMessage('invalid', false)).toContain('127.0.0.1');
    expect(webPreviewErrorMessage('failed', true)).toContain('重试');
  });
});
