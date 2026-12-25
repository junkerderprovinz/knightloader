// @vitest-environment jsdom
import { describe, expect, it } from 'vitest';

import {
  SIZE_UNITS,
  fmtBytes,
  fmtDate,
  fmtEta,
  fmtGB,
  fmtPlaytime,
  fmtRate,
  fmtSpeed,
  fmtTotal,
  fmtUptime,
  fromGB,
  inGB,
} from './format';
import { setSpeedUnit } from './speedUnit';
import { fmtSkew } from './selftest';

describe('durations', () => {
  it('writes minutes as min in an ETA, as the speed window field does', () => {
    expect(fmtEta(0, 30, 1)).toBe('30s');
    expect(fmtEta(0, 90, 1)).toBe('2min');
    expect(fmtEta(0, 3900, 1)).toBe('1h 5min');
  });

  it('writes an uptime and a clock difference in the same symbols', () => {
    expect(fmtUptime(125)).toBe('2min');
    expect(fmtUptime(3725)).toBe('1h 2min');
    expect(fmtUptime(90000)).toBe('1d 1h');
    expect(fmtSkew(-150_000)).toBe('3min');
    expect(fmtSkew(3_900_000)).toBe('1h 5min');
  });

  it('writes a playing time the way a player shows it', () => {
    expect(fmtPlaytime(40)).toBe('0:40');
    expect(fmtPlaytime(754)).toBe('12:34');
    expect(fmtPlaytime(3723)).toBe('1:02:03');
  });
});

describe('sizes and speeds', () => {
  it('counts in steps of 1024, as GlimStone and the system do', () => {
    expect(fmtBytes(512)).toBe('512 byte');
    expect(fmtBytes(1024)).toBe('1 KB');
    expect(fmtBytes(2_458)).toBe('2.4 KB');
    expect(fmtBytes(16_043_213)).toBe('15.3 MB');
    expect(fmtBytes(245.6 * 1024 ** 2)).toBe('246 MB');
    expect(fmtTotal(0)).toBe('0 byte');
  });

  it('reads a 4 TB disk as the 3.6 TB its own tools show', () => {
    expect(fmtBytes(4e12)).toBe('3.6 TB');
  });

  it('writes a size in the language of the page', () => {
    document.documentElement.lang = 'de';
    try {
      expect(fmtBytes(2_458)).toBe('2,4 KB');
      expect(fmtSpeed(2_458)).toBe('2,4 KB/s');
    } finally {
      document.documentElement.lang = '';
    }
  });

  it('keeps a round limit round', () => {
    expect(fmtSpeed(30 * 1024 ** 2)).toBe('30 MB/s');
    expect(fmtSpeed(500 * 1024)).toBe('500 KB/s');
    expect(fmtSpeed(1.5 * 1024 ** 2)).toBe('1.5 MB/s');
    expect(fmtRate(0)).toBe('0 byte/s');
  });

  it('prints an allowance in gigabytes of 1024 megabytes', () => {
    expect(fmtGB(5 * 1024 ** 3)).toBe('5.0 GB');
    expect(fmtGB(50 * 1024 ** 2)).toBe('< 0.1 GB');
  });

  it('reads a threshold typed in GB as that many times 1024 MB', () => {
    expect(fromGB(1)).toBe(1024 ** 3);
    expect(inGB(512 * 1024 ** 2)).toBe(0.5);
    expect(inGB(1e9)).toBe(0.93);
  });

  it('counts a speed in bits where the instance asks for it, and never a size', () => {
    setSpeedUnit('bits');
    try {
      expect(fmtSpeed(1_250_000)).toBe('10 Mbit/s');
      expect(fmtRate(0)).toBe('0 bit/s');
      expect(fmtBytes(2_458)).toBe('2.4 KB');
    } finally {
      setSpeedUnit('bytes');
    }
  });

  it('enters a size in the steps it is shown in', () => {
    expect(SIZE_UNITS.map((u) => [u.label, u.factor])).toEqual([
      ['KB', 1024],
      ['MB', 1024 ** 2],
      ['GB', 1024 ** 3],
    ]);
  });
});

describe('dates', () => {
  // Midday UTC, so the day is the same in every time zone the suite runs in.
  const noon = '2026-11-17T12:00:00Z';

  it("writes the year with four digits in each locale's own order", () => {
    expect(fmtDate(noon, 'de-DE')).toContain('17.11.2026');
    expect(fmtDate(noon, 'en-US')).toContain('11/17/2026');
    expect(fmtDate(noon, 'ko')).toContain('2026. 11. 17.');
    expect(fmtDate(noon, 'eu')).toContain('2026/11/17');
  });

  it("writes the year of the locale's own calendar in full", () => {
    expect(fmtDate(noon, 'th')).toContain('17/11/2569');
  });
});
