import * as THREE from 'three';

import { FixtureOutput } from './fixtureModel';

/**
 * What a scanning laser shows: one beam drawing a figure so fast that it becomes sheets of
 * light, in several colours, ending in a bright line on the walls. The channels follow the
 * manual of the Mac Mah RGB series (16 channels). The manual does not picture its patterns:
 * a pattern number always gives the same figure here, but not necessarily the real one.
 */

const SEGMENTS = 168;
/** Half opening of the scanners at full size. */
const SCAN = THREE.MathUtils.degToRad(30);
const TAU = Math.PI * 2;
const Y_AXIS = new THREE.Vector3(0, 1, 0);

/** Points of a figure between -1 and 1. The beam is off between the end of a line and the next one. */
type Line = [number, number][];

const arc = (n: number, r = 1, turn = 0): Line => Array.from({ length: n + 1 }, (_, i) => [Math.cos((i / n) * TAU + turn) * r, Math.sin((i / n) * TAU + turn) * r]);
const dot = (x: number, y: number): Line => [[x - 0.006, y], [x + 0.006, y]];
const spokes = (n: number): Line[] => Array.from({ length: n }, (_, i) => {
  const a = (i / n) * Math.PI;
  return [[-Math.cos(a), -Math.sin(a)], [Math.cos(a), Math.sin(a)]];
});

const FIGURES: Line[][] = [
  [[[-1, 0], [1, 0]]],
  spokes(2),
  [arc(48, 0.8)],
  Array.from({ length: 14 }, (_, i) => dot(-1 + (i / 13) * 2, 0)),
  [arc(3, 0.95, Math.PI / 2)],
  spokes(4),
  [Array.from({ length: 49 }, (_, i): [number, number] => [-1 + i / 24, Math.sin((i / 48) * TAU * 2) * 0.4])],
  arc(16, 0.85).slice(1).map(([x, y]) => dot(x, y)),
  [arc(4, 0.95, Math.PI / 4)],
  Array.from({ length: 5 }, (_, i): Line => [[-1 + i * 0.42, 0], [-0.75 + i * 0.42, 0]]),
  spokes(3),
];

interface Sample { x: number; y: number; along: number; corner: boolean }

/** Each figure cut in as many segments, shared between its lines according to their length. */
const segments = FIGURES.map((lines) => {
  const edges = lines.flatMap((l) => l.slice(1).map((b, i) => ({ a: l[i], b, first: i === 0, last: i === l.length - 2 })));
  const length = (e: (typeof edges)[number]) => Math.hypot(e.b[0] - e.a[0], e.b[1] - e.a[1]);
  const total = edges.reduce((sum, e) => sum + length(e), 0);
  const smooth = edges.length > 24 && lines.length === 1; // a curve has no corners
  const out: [Sample, Sample][] = [];
  let done = 0;
  for (const e of edges) {
    const n = Math.max(1, Math.floor((length(e) / total) * (SEGMENTS - edges.length)));
    const at = (k: number): Sample => ({
      x: e.a[0] + ((e.b[0] - e.a[0]) * k) / n, y: e.a[1] + ((e.b[1] - e.a[1]) * k) / n,
      along: (done + (length(e) * k) / n) / total,
      corner: !smooth && (k === 0 || k === n),
    });
    for (let k = 0; k < n; k++) out.push([at(k), at(k + 1)]);
    done += length(e);
  }
  return out;
});

function sheetMaterial() {
  return new THREE.ShaderMaterial({
    transparent: true,
    depthWrite: false,
    side: THREE.DoubleSide,
    blending: THREE.AdditiveBlending,
    uniforms: { uHaze: { value: 0 } },
    vertexShader: /* glsl */ `
      attribute vec3 tint;
      attribute vec2 path; // share of the way from the laser, metres left before the wall
      varying vec3 vTint;
      varying vec2 vPath;
      void main() {
        vTint = tint;
        vPath = path;
        gl_Position = projectionMatrix * modelViewMatrix * vec4(position, 1.0);
      }
    `,
    fragmentShader: /* glsl */ `
      precision highp float;
      uniform float uHaze;
      varying vec3 vTint;
      varying vec2 vPath;
      void main() {
        float air = (0.42 + 0.35 * uHaze) * (1.0 - 0.6 * vPath.x);
        float wall = 1.0 - smoothstep(0.0, 0.08, vPath.y);
        gl_FragColor = vec4(vTint, 1.0) * vec4(vec3(1.0), min(1.0, air + wall));
      }
    `,
  });
}

/** Position under 128, then a movement from slow to fast. */
const position = (v: number) => (v > 0 && v < 128 ? v / 127 : null);
const rate = (v: number, fastest: number) => (v < 128 ? 0 : 0.04 + ((v - 128) / 127) * fastest);

export class LaserSheet {
  readonly mesh: THREE.Mesh;
  private place = new Float32Array(SEGMENTS * 9);
  private tint = new Float32Array(SEGMENTS * 9);
  private path = new Float32Array(SEGMENTS * 6);
  private phase = { rotation: 0, rot_h: 0, rot_v: 0, move_h: 0, move_v: 0, zoom: 0, wave: 0, drawing: 0, color: 0, play: 0 };

  constructor() {
    const geometry = new THREE.BufferGeometry();
    geometry.setAttribute('position', new THREE.BufferAttribute(this.place, 3));
    geometry.setAttribute('tint', new THREE.BufferAttribute(this.tint, 3));
    geometry.setAttribute('path', new THREE.BufferAttribute(this.path, 2));
    this.mesh = new THREE.Mesh(geometry, sheetMaterial());
    this.mesh.frustumCulled = false;
    this.mesh.visible = false;
    this.mesh.renderOrder = 3;
  }

  dispose() {
    this.mesh.geometry.dispose();
    (this.mesh.material as THREE.Material).dispose();
  }

  update(dt: number, out: FixtureOutput, origin: THREE.Vector3, dir: THREE.Vector3, haze: number, land: (ray: THREE.Vector3) => number) {
    this.mesh.visible = out.level > 0.004 && out.palette.length > 0;
    if (!this.mesh.visible) return;
    const ch = (key: string, none = 0) => out.values[key] ?? none;
    const p = this.phase;
    const speed = ch('speed') > 26 && ch('speed') < 128 ? (ch('speed') - 27) / 100 : 0;
    const dynamic = ch('library') > 63;
    p.play += dynamic ? dt * (0.1 + speed * 0.9) : 0;
    for (const key of ['rotation', 'rot_h', 'rot_v'] as const) p[key] += dt * rate(ch(key), 0.7);
    for (const key of ['move_h', 'move_v', 'zoom'] as const) p[key] += dt * rate(ch(key), 0.8);
    p.color += dt * out.colorRate;
    const wave = ch('wave');
    p.wave += dt * (wave ? 0.1 + ((wave & 127) / 127) * 1.2 : 0);
    p.drawing += dt * (ch('drawing') ? 0.1 + ch('drawing') / 255 : Math.abs(out.colorRate));

    const angle = (key: 'rotation' | 'rot_h' | 'rot_v') => (position(ch(key)) ?? p[key]) * TAU;
    const shift = (key: 'move_h' | 'move_v') => {
      const at = position(ch(key));
      return at !== null ? (at - 0.5) * 1.2 : ch(key) ? Math.sin(p[key] * TAU) * 0.4 : 0;
    };
    const turn = angle('rotation');
    const flipX = Math.cos(angle('rot_h'));
    const flipY = Math.cos(angle('rot_v'));
    const moveX = shift('move_h');
    const moveY = shift('move_v');
    const enlarge = position(ch('zoom', 127));
    const zoom = enlarge !== null ? 0.5 + enlarge * 0.5 : ch('zoom') ? 0.35 + 0.65 * Math.abs(Math.sin(p.zoom * Math.PI)) : 1;
    const breath = dynamic ? 0.85 + 0.15 * Math.sin(p.play * TAU) : 1;
    const size = (0.25 + 0.75 * (ch('size', 255) / 255)) * zoom * breath;
    const cos = Math.cos(turn);
    const sin = Math.sin(turn);

    const figure = segments[(ch('pattern') * 7 + (ch('library') >> 5)) % segments.length];
    const colors = out.palette.length;
    const single = Math.floor(p.color * colors);
    const lining = ch('lining');
    const drawn = out.paint === 'draw' || ch('drawing') ? THREE.MathUtils.euclideanModulo(p.drawing, 1) * 1.25 : 2;

    const right = new THREE.Vector3().crossVectors(dir, Y_AXIS).normalize();
    const up = new THREE.Vector3().crossVectors(right, dir).normalize();
    const ray = new THREE.Vector3();
    const { place, tint, path } = this;
    place.fill(0);
    let k = 0;
    figure.forEach((segment, i) => {
      if (segment[0].along > drawn) return;
      if (lining > 127 && i % 6 > 1) return; // the figure in dots
      const run = segment[0].along + p.color;
      const pick = out.paint === 'change' ? single
        : out.paint === 'mixed' ? Math.floor(segment[0].along * 6) + single
          : Math.floor(run * colors);
      const color = out.palette[THREE.MathUtils.euclideanModulo(pick, colors)];
      place.set([origin.x, origin.y, origin.z], k * 9);
      segment.forEach((s, end) => {
        let x = s.x;
        let y = s.y;
        if (wave && wave < 128) y += Math.sin(x * 5 + p.wave * TAU) * 0.2;
        else if (wave) x += Math.sin(y * 5 + p.wave * TAU) * 0.2;
        const a = THREE.MathUtils.clamp((x * cos - y * sin) * flipX * size + moveX, -1, 1) * SCAN;
        const b = THREE.MathUtils.clamp((x * sin + y * cos) * flipY * size + moveY, -1, 1) * SCAN;
        ray.copy(dir).addScaledVector(right, Math.tan(a)).addScaledVector(up, Math.tan(b)).normalize();
        const length = land(ray);
        const at = k * 9 + (end + 1) * 3;
        place[at] = origin.x + ray.x * length;
        place[at + 1] = origin.y + ray.y * length;
        place[at + 2] = origin.z + ray.z * length;
        // The scanners slow down in the corners: bright edges, and faint streaks elsewhere.
        const light = Math.sqrt(out.level) * (s.corner ? 4 : 0.75 + 0.5 * (((i + end) * 37) % 11) / 10);
        for (let c = 0; c < 3; c++) {
          tint[at + c] = color[c] * light;
          if (end === 0) tint[k * 9 + c] = color[c] * light;
        }
        path[k * 6 + (end + 1) * 2] = 1;
        path[k * 6 + (end + 1) * 2 + 1] = 0;
        if (end === 0) {
          path[k * 6] = 0;
          path[k * 6 + 1] = length;
        }
      });
      k++;
    });
    const { geometry } = this.mesh;
    geometry.setDrawRange(0, k * 3);
    for (const name of ['position', 'tint', 'path']) geometry.attributes[name].needsUpdate = true;
    (this.mesh.material as THREE.ShaderMaterial).uniforms.uHaze.value = haze;
  }
}
