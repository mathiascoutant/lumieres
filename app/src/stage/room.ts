import * as THREE from 'three';
import { mergeGeometries } from 'three/examples/jsm/utils/BufferGeometryUtils.js';

import { Stage } from '../types';
import { hallEdges } from './geometry';
import { Pattern, surfaceMaterial } from './materials';

function plane(w: number, h: number, material: THREE.Material, pos: [number, number, number], rot: [number, number, number]) {
  // Finely subdivided because a triangle reaching behind the camera can vanish entirely on
  // some GPUs: small enough, the ones that do are out of the field of view anyway.
  const segments = (size: number) => Math.max(1, Math.ceil(size / 0.5));
  const mesh = new THREE.Mesh(new THREE.PlaneGeometry(w, h, segments(w), segments(h)), material);
  mesh.position.set(...pos);
  mesh.rotation.set(...rot);
  return mesh;
}

function box(w: number, h: number, d: number, x: number, y: number, z: number) {
  return new THREE.BoxGeometry(w, h, d).translate(x, y, z);
}

/** A cylinder between two points, for building tubes. */
export function tube(a: THREE.Vector3, b: THREE.Vector3, r: number, sides = 8) {
  const dir = b.clone().sub(a);
  const g = new THREE.CylinderGeometry(r, r, dir.length(), sides, 1, false);
  g.applyQuaternion(new THREE.Quaternion().setFromUnitVectors(new THREE.Vector3(0, 1, 0), dir.normalize()));
  const mid = a.clone().add(b).multiplyScalar(0.5);
  g.translate(mid.x, mid.y, mid.z);
  return g;
}

/** The BoomTone DJ LT3: two tripods, a 3 m ladder bar between them, a T-bar on each top. */
function buildTruss(stage: Stage): THREE.BufferGeometry {
  const { x, z, height, width } = stage.truss;
  const floor = stage.stageHeight;
  const top = floor + height;
  const half = width / 2;
  const v = (a: number, b: number, c: number) => new THREE.Vector3(a, b, c);
  const parts: THREE.BufferGeometry[] = [];

  for (const side of [-1, 1]) {
    const mx = x + side * half;
    parts.push(tube(v(mx, floor + 0.55, z), v(mx, top + 0.35, z), 0.024));
    // Tripod legs and braces.
    for (let i = 0; i < 3; i++) {
      const angle = (i / 3) * Math.PI * 2 + Math.PI / 6;
      const fx = mx + Math.cos(angle) * 0.72;
      const fz = z + Math.sin(angle) * 0.72;
      parts.push(tube(v(mx, floor + 0.85, z), v(fx, floor + 0.015, fz), 0.018));
      parts.push(tube(v(mx, floor + 0.45, z), v(mx + Math.cos(angle) * 0.4, floor + 0.24, z + Math.sin(angle) * 0.4), 0.011));
    }
    // T-bar on top of the mast.
    parts.push(tube(v(mx - 0.6, top + 0.35, z), v(mx + 0.6, top + 0.35, z), 0.02));
    parts.push(box(0.1, 0.1, 0.1, mx, top + 0.35, z));
    parts.push(box(0.1, 0.34, 0.09, mx, top - 0.14, z));
  }
  // Ladder bar.
  const lowY = top - 0.3;
  const x0 = x - half;
  const x1 = x + half;
  parts.push(tube(v(x0, top, z), v(x1, top, z), 0.019));
  parts.push(tube(v(x0, lowY, z), v(x1, lowY, z), 0.019));
  const rungs = Math.round(width / 0.28);
  for (let i = 0; i <= rungs; i++) {
    const a = x0 + (i / rungs) * width;
    parts.push(tube(v(a, lowY, z), v(a, top, z), 0.008, 5));
    if (i < rungs) {
      const b = x0 + ((i + 1) / rungs) * width;
      parts.push(i % 2 ? tube(v(a, lowY, z), v(b, top, z), 0.007, 5) : tube(v(a, top, z), v(b, lowY, z), 0.007, 5));
    }
  }
  return mergeGeometries(parts.map((g) => g.toNonIndexed()));
}

/** Pendant lamps near the stage, those further back would hide the view: x, distance from the stage front, height, colour. */
const LAMPS: [number, number, number, number][] = [
  [-2.35, 5.8, 3.45, 0xd8d2c4], [-1.5, 6.4, 2.85, 0x777d80], [-1.6, 4.8, 3.25, 0xb3122a], [1.9, 3.4, 2.95, 0xd8d2c4],
  [1.75, 2.2, 3.5, 0xb3122a], [2.9, 3, 3.3, 0x777d80],
];

function buildLamps(stage: Stage, group: THREE.Group) {
  const cords: THREE.BufferGeometry[] = [];
  const bulbs: THREE.BufferGeometry[] = [];
  const shades = new Map<number, THREE.BufferGeometry[]>();
  for (const [x, ahead, y, color] of LAMPS) {
    const z = stage.stageDepth + ahead;
    if (z > stage.roomLength || y > stage.roomHeight - 0.3) continue;
    cords.push(new THREE.CylinderGeometry(0.006, 0.006, stage.roomHeight - y, 4).translate(x, (stage.roomHeight + y) / 2, z).toNonIndexed());
    bulbs.push(new THREE.SphereGeometry(0.055, 10, 8).translate(x, y - 0.03, z).toNonIndexed());
    const shade = [
      new THREE.CylinderGeometry(0.035, 0.07, 0.12, 14, 1).translate(x, y + 0.11, z).toNonIndexed(),
      new THREE.CylinderGeometry(0.07, 0.23, 0.09, 20, 1).translate(x, y + 0.01, z).toNonIndexed(),
    ];
    shades.set(color, [...(shades.get(color) ?? []), ...shade]);
  }
  if (!cords.length) return;
  group.add(new THREE.Mesh(mergeGeometries(cords), surfaceMaterial(0x101010)));
  group.add(new THREE.Mesh(mergeGeometries(bulbs), surfaceMaterial(0xffffff)));
  shades.forEach((parts, color) => group.add(new THREE.Mesh(mergeGeometries(parts), surfaceMaterial(color))));
}

/** Height of the painted wall under the curtains. */
const DADO = 1.25;

/** Builds the village hall facing its stage, after a photo of the real one. */
export function buildRoom(stage: Stage): THREE.Group {
  const group = new THREE.Group();
  const { roomLength: L, roomHeight: H, stageWidth: SW, stageDepth: SD, stageHeight: SH } = stage;
  const { left, nave, right, hasAisle } = hallEdges(stage);
  const cz = L / 2;
  const add = (...args: Parameters<typeof plane>) => group.add(plane(...args));
  const solid = (material: THREE.Material, ...boxes: THREE.BufferGeometry[]) => group.add(new THREE.Mesh(mergeGeometries(boxes), material));
  const FRONT: [number, number, number] = [0, 0, 0];
  const FLOOR: [number, number, number] = [-Math.PI / 2, 0, 0];
  const CEILING: [number, number, number] = [Math.PI / 2, 0, 0];

  const aqua = surfaceMaterial(0xa3d6d2, Pattern.plinth);
  const greyCurtain = surfaceMaterial(0x6b7179, Pattern.curtain);
  const ochre = surfaceMaterial(0xb8661c, Pattern.curtain);
  const tiles = surfaceMaterial(0xb7aa9d, Pattern.tiles);
  const ceiling = surfaceMaterial(0xb98f7d, Pattern.ceiling);
  const blueGrey = surfaceMaterial(0x6b8799);

  // Floors: a grey strip at the foot of the stage, the wooden dance floor, tiles in the aisle.
  const strip = 1.2;
  add(nave - left, strip + SD, surfaceMaterial(0x77736f, Pattern.tiles), [(left + nave) / 2, 0, (strip + SD) / 2], FLOOR);
  add(nave - left, L - SD - strip, surfaceMaterial(0x7d5f4a, Pattern.wood), [(left + nave) / 2, 0, (L + SD + strip) / 2], FLOOR);
  add(nave - left, L, ceiling, [(left + nave) / 2, H, cz], CEILING);

  // Left wall, and the end of the hall behind the public.
  add(L, DADO, aqua, [left, DADO / 2, cz], [0, Math.PI / 2, 0]);
  add(L, H - DADO, greyCurtain, [left, (H + DADO) / 2, cz], [0, Math.PI / 2, 0]);
  add(right - left, H, surfaceMaterial(0xa9c6c4, Pattern.plinth), [(left + right) / 2, H / 2, L], [0, Math.PI, 0]);

  // Stage wall: its opening, between grey curtains.
  const wallZ = SD - 0.5;
  const open = SW / 2 - 0.65;
  const top = Math.min(H - 0.12, SH + 3.1);
  for (const side of [-1, 1]) {
    const edge = side < 0 ? left : nave;
    const w = Math.abs(edge) - open;
    const x = side * (open + w / 2);
    add(w, DADO, aqua, [x, DADO / 2, wallZ], FRONT);
    add(w, H - DADO, greyCurtain, [x, (H + DADO) / 2, wallZ], FRONT);
    // The stage box behind it, and the ochre drapes of the opening.
    add(wallZ, H - SH, ochre, [side * SW / 2, (H + SH) / 2, wallZ / 2], [0, -side * Math.PI / 2, 0]);
    add(0.5, top - SH, ochre, [side * (open - 0.25), (top + SH) / 2, wallZ - 0.02], FRONT);
  }
  add(2 * open, H - top, greyCurtain, [0, (H + top) / 2, wallZ], FRONT);
  add(2 * open, 0.42, surfaceMaterial(0xc0701f, Pattern.curtain), [0, top - 0.21, wallZ + 0.03], FRONT);
  add(SW, H - SH, ochre, [0, (H + SH) / 2, 0.06], FRONT);
  add(SW, wallZ, surfaceMaterial(0x2a2320), [0, H - 0.01, wallZ / 2], CEILING);

  // Platform: painted front with its blue edge, steps on the right.
  add(SW, SD, surfaceMaterial(0x4c3d33, Pattern.deck), [0, SH, SD / 2], FLOOR);
  add(SW, SH, aqua, [0, SH / 2, SD], FRONT);
  for (const side of [-1, 1]) add(SD, SH, aqua, [side * SW / 2, SH / 2, SD / 2], [0, side * Math.PI / 2, 0]);
  const steps = 4;
  const stepW = (nave - SW / 2) / steps;
  if (SH > 0.1) {
    solid(surfaceMaterial(0x3a97cf), box(SW + 0.06, 0.13, 0.05, 0, SH - 0.055, SD + 0.01));
    solid(surfaceMaterial(0xb9c9c4), ...Array.from({ length: steps }, (_, i) => {
      const h = SH * (1 - i / steps) - 0.08;
      return box(stepW, h, 0.9, SW / 2 + stepW * (i + 0.5), h / 2, SD - 0.05);
    }));
  }

  // Aisle: a beam on pillars, and a ceiling going down to the outer wall.
  if (hasAisle) {
    const low = Math.min(H, Math.max(2.4, H - 1.5));
    const w = right - nave;
    const slope = Math.atan2(H - low, w);
    const far = SD - 0.5;
    add(w, L - far, tiles, [nave + w / 2, 0, (L + far) / 2], FLOOR);
    const roof = plane(Math.hypot(w, H - low), L - far, ceiling, [nave + w / 2, (H + low) / 2, (L + far) / 2], CEILING);
    roof.rotation.set(Math.PI / 2, slope, 0);
    group.add(roof);
    add(w, H, surfaceMaterial(0xb9d0cc, Pattern.plinth), [nave + w / 2, H / 2, far], FRONT);
    add(L - far, H, surfaceMaterial(0xb9d0cc, Pattern.plinth), [right, H / 2, (L + far) / 2], [0, -Math.PI / 2, 0]);
    solid(blueGrey, box(0.4, 0.7, L - far, nave + 0.2, H - 0.35, (L + far) / 2));
    for (let z = SD + 6.5; z < L - 1; z += 6.5) solid(blueGrey, box(0.55, H, 0.55, nave + 0.25, H / 2, z));
    if (w > 3) {
      solid(surfaceMaterial(0xdf9468), box(0.95, 2.05, 0.05, nave + 1.95, 1.025, far + 0.03));
      solid(surfaceMaterial(0xcfd6d4), box(0.9, 0.65, 0.1, nave + 0.95, 0.5, far + 0.08));
      solid(surfaceMaterial(0xb3122a), box(0.13, 0.5, 0.13, nave + 0.4, 1, far + 0.1));
    }
  } else {
    add(L, DADO, aqua, [right, DADO / 2, cz], [0, -Math.PI / 2, 0]);
    add(L, H - DADO, greyCurtain, [right, (H + DADO) / 2, cz], [0, -Math.PI / 2, 0]);
  }
  solid(surfaceMaterial(0xcfd6d4), box(0.1, 0.65, 1, left + 0.09, 0.5, SD + 2.2)); // radiator

  buildLamps(stage, group);
  group.add(new THREE.Mesh(buildTruss(stage), surfaceMaterial(0x8a8d96)));
  return group;
}
