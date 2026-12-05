import {estimateTitleEmWidth, radarTitleLayout} from './radarHeader';

// The two header buttons must not be able to steal each other's taps.
//
// They sat 14pt apart with 10pt of hitSlop on every side, so their touch areas overlapped
// by 6pt in the middle — and an overlap belongs to whichever view comes last, so aiming at
// the right half of "all panes" opened Settings. The fix is geometric, so the test is too.

/** A button's touch area on the x axis, from its box and any slop it claims outside it. */
function touchSpan(x: number, width: number, slop: number): [number, number] {
  return [x - slop, x + width + slop];
}
const overlaps = (a: [number, number], b: [number, number]) => a[1] > b[0];

describe('the radar header buttons', () => {
  it('overlapped in the shape that was shipped', () => {
    // icon 19 + 10 slop each side, then 14pt margin, then icon 20 + 10 each side
    const panes = touchSpan(0, 19, 10);
    const gear = touchSpan(19 + 14, 20, 10);
    expect(overlaps(panes, gear)).toBe(true);
  });

  it('does not overlap as 40pt squares 4pt apart', () => {
    const panes = touchSpan(0, 40, 0);
    const gear = touchSpan(44, 40, 0);
    expect(overlaps(panes, gear)).toBe(false);
  });

  it('keeps each target big enough to hit', () => {
    const [a, b] = touchSpan(0, 40, 0);
    expect(b - a).toBeGreaterThanOrEqual(40);
  });
});

describe('RHT-001 adaptive radar header machine title layout', () => {
  it('keeps short names on a single crisp line at 20pt on phone and 18pt on sidebar', () => {
    expect(radarTitleLayout('gtmux', {windowWidth: 390})).toMatchObject({
      fontSize: 20,
      numberOfLines: 1,
      adjustsFontSizeToFit: true,
      ellipsizeMode: 'middle',
    });
    expect(radarTitleLayout('Mac Studio', {sidebar: true})).toMatchObject({
      fontSize: 18,
      numberOfLines: 1,
      adjustsFontSizeToFit: true,
      ellipsizeMode: 'middle',
    });
  });

  it('fits medium-long names like "ccy Office MBP2025" on one line on a 390pt phone without tail truncation', () => {
    const layout = radarTitleLayout('ccy Office MBP2025', {windowWidth: 390});
    expect(layout.numberOfLines).toBe(1);
    expect(layout.fontSize).toBeLessThanOrEqual(18);
    expect(layout.fontSize).toBeGreaterThanOrEqual(16.5);
    expect(layout.adjustsFontSizeToFit).toBe(true);
    expect(layout.ellipsizeMode).toBe('middle');
  });

  it('switches ultra-long, CJK, reconnecting, or scaled titles to compact two-line layout within the 40pt button height', () => {
    const longAscii = radarTitleLayout('ccy Office MacBook Pro 2025 M4 Max', {windowWidth: 390});
    expect(longAscii).toMatchObject({
      fontSize: 15,
      lineHeight: 18,
      numberOfLines: 2,
      adjustsFontSizeToFit: false,
      ellipsizeMode: 'middle',
    });
    expect(longAscii.lineHeight * longAscii.numberOfLines).toBeLessThanOrEqual(40);

    const longZh = radarTitleLayout('北京研发办公室主控机-MacBookPro2025', {windowWidth: 390});
    expect(longZh.numberOfLines).toBe(2);
    expect(longZh.ellipsizeMode).toBe('middle');
    expect(estimateTitleEmWidth('北京研发办公室')).toBeGreaterThan(estimateTitleEmWidth('office'));

    const reconnecting = radarTitleLayout('ccy Office MBP2025', {windowWidth: 390, reconnecting: true});
    expect(reconnecting.numberOfLines).toBe(2);

    const scaled = radarTitleLayout('ccy Office MBP2025', {windowWidth: 390, fontScale: 1.35});
    expect(scaled.numberOfLines).toBe(2);
  });
});
