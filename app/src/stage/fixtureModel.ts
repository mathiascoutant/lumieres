import * as THREE from 'three';
import { mergeGeometries } from 'three/examples/jsm/utils/BufferGeometryUtils.js';

import { Channel, Fixture } from '../types';

/** Fixture geometry: `base` stays with the mount, `head` turns with the aim (beam along -Y). */
export interface ModelParts {
  base: THREE.BufferGeometry | null;
  head: THREE.BufferGeometry;
  lens: THREE.BufferGeometry;
  /** Distance from the fixture origin to the lens, along the beam. */
  lensOffset: number;
}

const merged = (parts: THREE.BufferGeometry[]) => mergeGeometries(parts.map((p) => p.toNonIndexed()));
const cylinder = (r: number, h: number, y = 0) => new THREE.CylinderGeometry(r, r, h, 20).translate(0, y, 0);
const box = (w: number, h: number, d: number, x = 0, y = 0, z = 0) => new THREE.BoxGeometry(w, h, d).translate(x, y, z);
const disc = (r: number, y: number) => new THREE.CircleGeometry(r, 24).rotateX(Math.PI / 2).translate(0, y, 0);

export function buildModel(category: Fixture['category']): ModelParts {
  switch (category) {
    case 'bar':
      return {
        base: box(0.05, 0.1, 0.05, 0, 0.1, 0),
        head: box(1, 0.09, 0.11),
        lens: new THREE.PlaneGeometry(0.94, 0.08).rotateX(Math.PI / 2).translate(0, -0.047, 0),
        lensOffset: 0.05,
      };
    case 'moving':
      return {
        base: box(0.28, 0.1, 0.28, 0, 0.13, 0),
        head: merged([cylinder(0.11, 0.26, -0.03), box(0.28, 0.06, 0.06, 0, 0.08, 0)]),
        lens: disc(0.09, -0.161),
        lensOffset: 0.16,
      };
    case 'wash':
      return { base: box(0.05, 0.1, 0.05, 0, 0.12, 0), head: cylinder(0.15, 0.2), lens: disc(0.135, -0.101), lensOffset: 0.1 };
    case 'strobe':
      return { base: box(0.05, 0.1, 0.05, 0, 0.11, 0), head: box(0.38, 0.1, 0.16), lens: new THREE.PlaneGeometry(0.34, 0.13).rotateX(Math.PI / 2).translate(0, -0.051, 0), lensOffset: 0.05 };
    case 'laser':
      return { base: box(0.05, 0.08, 0.05, 0, 0.12, 0), head: box(0.24, 0.17, 0.2), lens: disc(0.025, -0.086), lensOffset: 0.09 };
    case 'fog':
      return {
        base: box(0.46, 0.26, 0.26, 0, -0.07, 0),
        head: cylinder(0.04, 0.1, -0.05).translate(0, -0.2, 0),
        lens: disc(0.032, -0.31),
        lensOffset: 0.31,
      };
    default:
      return { base: box(0.05, 0.1, 0.05, 0, 0.13, 0), head: cylinder(0.105, 0.26), lens: disc(0.09, -0.131), lensOffset: 0.13 };
  }
}

export type Rgb = [number, number, number];

/** How a laser colours its figure: all of it changing, in parts, flowing along it, or drawing it. */
export type Paint = 'change' | 'mixed' | 'flow' | 'draw';

export interface FixtureOutput {
  /** Light colour multiplied by intensity, linear. */
  r: number;
  g: number;
  b: number;
  intensity: number;
  /** -1 to 1 around the channel centre, for pan and tilt. */
  pan: number;
  tilt: number;
  fog: number;
  pattern: number;
  speed: number;
  hasMotion: boolean;
  /** Colours lit at the same time, for lasers and derbies. */
  palette: Rgb[];
  paint: Paint;
  /** How fast a laser goes through its colours, in turns per second. */
  colorRate: number;
  /** Level of the coloured beams of a derby, apart from its white strobe. */
  level: number;
  /** White strobe LEDs of a derby. */
  flash: number;
  /** Rotation of the beams, in turns per second. */
  turn: number;
  /** Raw DMX values of a laser, by channel key. */
  values: Record<string, number>;
}

export const emptyOutput = (): FixtureOutput => ({
  r: 0, g: 0, b: 0, intensity: 0, pan: 0, tilt: 0, fog: 0, pattern: 0, speed: 0, hasMotion: false,
  palette: [], paint: 'change', colorRate: 0, level: 0, flash: 0, turn: 0, values: {},
});

type ChannelIndex = Partial<Record<Channel['type'] | 'colorSpeed', number>>;

export function indexChannels(f: Fixture): ChannelIndex {
  const out: ChannelIndex = {};
  f.channels.forEach((c, i) => {
    if (out[c.type] === undefined) out[c.type] = i;
    if (c.key === 'color_speed') out.colorSpeed = i;
  });
  return out;
}

const RED: Rgb = [1, 0.05, 0.05];
const GREEN: Rgb = [0.1, 1, 0.2];
const BLUE: Rgb = [0.1, 0.3, 1];
const WHITE: Rgb = [1, 1, 1];
const LASER_COLORS: Rgb[] = [RED, GREEN, BLUE, [1, 0.8, 0.05], [0.1, 1, 1], [1, 0.1, 0.9], WHITE];

/** The LEDs of a derby, each with its own beams: only those lit are seen. */
export const DERBY_LEDS: Rgb[] = [RED, GREEN, BLUE, WHITE];
const LED_NAMES: Record<string, Rgb> = {
  red: RED, green: GREEN, blue: BLUE, white: WHITE, rouge: RED, vert: GREEN, bleu: BLUE, blanc: WHITE,
};

const ledsByLabel = new Map<string, Rgb[] | null>();

/** The LEDs a range such as « Red Green » lights, null when its label is not made of LED names. */
function ledsOf(label: string): Rgb[] | null {
  let leds = ledsByLabel.get(label);
  if (leds === undefined) {
    const found = label.toLowerCase().split(/[^a-zà-ÿ]+/).filter(Boolean).map((w) => LED_NAMES[w]);
    leds = found.length && found.every(Boolean) ? found : null;
    ledsByLabel.set(label, leds);
  }
  return leds;
}

const rangeOf = (c: Channel | undefined, v: number) => c?.ranges?.find((r) => v >= r.from && v <= r.to);
const within = (r: { from: number; to: number }, v: number) => (v - r.from) / Math.max(1, r.to - r.from);

/** A fixture throwing separate beams per LED, chosen from a list (Cameo Superfly…). */
export function isDerby(f: Fixture): boolean {
  if (f.category === 'laser' || f.category === 'moving') return false;
  const color = f.channels.find((c) => c.type === 'color');
  return !!color?.ranges?.some((r) => (ledsOf(r.label)?.length ?? 0) > 1);
}

/** Position below 128, then a rotation from slow to fast. */
const rotation = (v: number, fastest: number) => (v < 128 ? 0 : 0.03 + ((v - 128) / 127) * fastest);

function readDerby(f: Fixture, idx: ChannelIndex, raw: (i: number | undefined) => number, time: number, out: FixtureOutput) {
  const range = rangeOf(f.channels[idx.color!], raw(idx.color));
  const leds = range ? ledsOf(range.label) : null;
  if (leds) out.palette = leds;
  else if (range && /auto/i.test(range.label)) {
    const step = Math.floor(time * (1 + 7 * within(range, raw(idx.color))));
    out.palette = /all/i.test(range.label) ? DERBY_LEDS : [DERBY_LEDS[step % DERBY_LEDS.length]];
  } else out.palette = [];

  const program = idx.mode !== undefined ? rangeOf(f.channels[idx.mode], raw(idx.mode)) : undefined;
  if (program && /^on$/i.test(program.label)) out.flash = 1;
  else if (program && /program/i.test(program.label)) out.flash = (time * (3 + 11 * within(program, raw(idx.mode)))) % 1 < 0.3 ? 1 : 0;
  else out.flash = 0;
  out.turn = rotation(raw(idx.speed), 0.45);
}

function readLaser(f: Fixture, idx: ChannelIndex, raw: (i: number | undefined) => number, out: FixtureOutput) {
  const v = raw(idx.color);
  const range = idx.color !== undefined ? rangeOf(f.channels[idx.color], v) : undefined;
  const label = range?.label.toLowerCase() ?? '';
  out.palette = LASER_COLORS;
  out.paint = 'change';
  if (/rouge.*vert.*bleu|red.*green.*blue|rgb/.test(label)) out.palette = DERBY_RGB;
  else if (/écoul|eau|flow|water/.test(label)) out.paint = 'flow';
  else if (/mélang|mix/.test(label)) out.paint = 'mixed';
  else if (/graduel|gradual/.test(label)) out.paint = 'draw';
  else if (!/^7|seven/.test(label)) {
    out.palette = [LASER_COLORS[Math.min(LASER_COLORS.length - 1, Math.floor((range ? within(range, v) : v / 256) * LASER_COLORS.length))]];
  }

  const s = raw(idx.colorSpeed);
  out.colorRate = s < 4 ? 0 : s < 128 ? 0.05 + (s / 127) * 0.9 : -0.05 - ((s - 128) / 127) * 0.9;
  f.channels.forEach((c, i) => { out.values[c.key] = raw(i); });
}

const DERBY_RGB: Rgb[] = [RED, GREEN, BLUE];

function shutter(c: Channel | undefined, v: number, time: number): number {
  if (!c) return 1;
  let kind: string | undefined;
  let from = 10;
  let to = 255;
  if (c.ranges?.length) {
    const range = c.ranges.find((r) => v >= r.from && v <= r.to);
    kind = range?.kind;
    if (range) ({ from, to } = range);
  } else {
    kind = v < 10 ? 'open' : 'strobe';
  }
  if (kind === 'closed') return 0;
  if (kind !== 'strobe') return 1;
  const hz = 2 + ((v - from) / Math.max(1, to - from)) * 16;
  return (time * hz) % 1 < 0.25 ? 1 : 0;
}

/** Reads what a fixture is really doing from the DMX values that went out. */
export function readOutput(f: Fixture, idx: ChannelIndex, frame: Uint8Array, time: number, out: FixtureOutput): FixtureOutput {
  const raw = (i: number | undefined) => (i === undefined ? 0 : frame[f.address - 1 + i] ?? 0);
  const value = (t: Channel['type']) => raw(idx[t]) / 255;

  const white = value('white');
  const amber = value('amber');
  const uv = value('uv');
  let r = value('red') + white + amber;
  let g = value('green') + white + amber * 0.55;
  let b = value('blue') + white + uv * 0.6;
  r += uv * 0.25;

  const hasColor = idx.red !== undefined || idx.green !== undefined || idx.blue !== undefined ||
    idx.white !== undefined || idx.amber !== undefined || idx.uv !== undefined;
  const hasDimmer = idx.dimmer !== undefined;
  let level = hasDimmer ? value('dimmer') : 1;

  out.pattern = raw(idx.pattern);
  out.speed = value('speed');
  out.pan = idx.pan !== undefined ? value('pan') * 2 - 1 : 0;
  out.tilt = idx.tilt !== undefined ? value('tilt') * 2 - 1 : 0;
  out.hasMotion = idx.pan !== undefined || idx.tilt !== undefined;
  out.fog = value('fog');

  if (f.category === 'laser') {
    const on = hasDimmer ? level > 0 : raw(idx.mode) > 0 || raw(idx.pattern) > 0 || r + g + b > 0;
    level = on ? Math.max(level, hasDimmer ? level : 1) : 0;
    if (r + g + b === 0) {
      readLaser(f, idx, raw, out);
      // Where a single colour is shown (swatches, halo), the colours take turns.
      [r, g, b] = out.palette[Math.floor(time * 1.5) % out.palette.length];
    } else {
      out.palette = [[r, g, b]];
    }
  } else if (isDerby(f)) {
    readDerby(f, idx, raw, time, out);
    r = Math.max(0, ...out.palette.map((c) => c[0]));
    g = Math.max(0, ...out.palette.map((c) => c[1]));
    b = Math.max(0, ...out.palette.map((c) => c[2]));
  } else if (!hasColor) {
    // A dimmer-only or colour-wheel fixture: warm white, or a strobe tube's cold white.
    const warm = f.category === 'strobe' ? [1, 1, 1] : [1, 0.86, 0.68];
    [r, g, b] = warm;
    if (!hasDimmer) level = 0;
  }

  const stepChannel = idx.strobe !== undefined ? f.channels[idx.strobe] : undefined;
  level *= shutter(stepChannel, raw(idx.strobe), time);
  out.level = level;
  out.flash *= hasDimmer ? value('dimmer') : 1;
  out.r = r * level;
  out.g = g * level;
  out.b = b * level;
  if (out.flash > 0) {
    out.r = Math.max(out.r, out.flash);
    out.g = Math.max(out.g, out.flash);
    out.b = Math.max(out.b, out.flash);
  }
  out.intensity = Math.max(out.r, out.g, out.b);
  return out;
}
