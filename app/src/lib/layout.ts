import { createContext, useContext, useEffect, useRef, useState } from 'react';
import { useWindowDimensions } from 'react-native';

import { emptyOutput, indexChannels, readOutput } from '../stage/fixtureModel';
import { page, space } from '../theme';
import { Fixture } from '../types';
import { dmxFrame, useApp } from './store';

/** Measured size of the app. The system's own value can stay behind after a rotation. */
export const ScreenSize = createContext<{ width: number; height: number } | null>(null);

/** How the screen is shared, from a phone upright to an iPad on its side. */
export function useLayout() {
  const system = useWindowDimensions();
  const { width, height } = useContext(ScreenSize) ?? system;
  const landscape = width > height;
  const tablet = Math.min(width, height) >= 600;
  return {
    width, height, landscape, tablet,
    /** Navigation on the side, else tabs at the bottom. */
    rail: tablet || landscape,
    /** The 3D view beside the controls, else above them. */
    beside: landscape,
    /** Room for the sounds under the 3D view, in sight whatever the screen. */
    soundsAside: tablet && landscape,
  };
}

/** Width of the column showing the current screen: its grids adapt to it, not to the device. */
export const PanelWidth = createContext(360);

export function useColumns(minItemWidth: number, gap: number = space.md, inset: number = page) {
  const inner = useContext(PanelWidth) - inset * 2;
  const columns = Math.max(1, Math.floor((inner + gap) / (minItemWidth + gap)));
  return { columns, itemWidth: Math.floor((inner - gap * (columns - 1)) / columns) };
}

const output = emptyOutput();

/** The colour a fixture is really emitting right now, null when it is dark. */
export function fixtureColor(f: Fixture): string | null {
  readOutput(f, indexChannels(f), dmxFrame, Date.now() / 1000, output);
  if (f.category === 'fog') return output.fog > 0.01 ? '#E5E5EA' : null;
  if (output.intensity < 0.02) return null;
  const to255 = (v: number) => Math.round(Math.min(1, v) * 255);
  return `rgb(${to255(output.r)},${to255(output.g)},${to255(output.b)})`;
}

/** Re-renders regularly, for what follows the DMX output. */
export function useTick(ms: number) {
  const [tick, setTick] = useState(0);
  useEffect(() => {
    const timer = setInterval(() => setTick((n) => n + 1), ms);
    return () => clearInterval(timer);
  }, [ms]);
  return tick;
}

type Rgb = [number, number, number];
const ZONES = 3;
const WASH_MS = 160;
/** Share of the way done at each tick: strobes and beats must not flicker in the interface. */
const WASH_EASE = 0.2;

/** Light on the left, the middle and the right of the stage, slowly followed. */
export function useStageWash(): Rgb[] {
  const fixtures = useApp((s) => s.fixtures);
  const wash = useRef<Rgb[]>(Array.from({ length: ZONES }, () => [0, 0, 0]));
  const [, redraw] = useState(0);
  useEffect(() => {
    const lights = fixtures.filter((f) => f.category !== 'fog').sort((a, b) => a.placement.x - b.placement.x);
    const zones = wash.current.map((_, i) => {
      const from = Math.min(lights.length - 1, Math.floor((i * lights.length) / ZONES));
      return lights.slice(Math.max(0, from), Math.max(from + 1, Math.ceil(((i + 1) * lights.length) / ZONES)))
        .map((fixture) => ({ fixture, channels: indexChannels(fixture) }));
    });
    const timer = setInterval(() => {
      let moved = false;
      zones.forEach((zone, i) => {
        const sum: Rgb = [0, 0, 0];
        let weight = 0;
        zone.forEach(({ fixture, channels }) => {
          readOutput(fixture, channels, dmxFrame, Date.now() / 1000, output);
          const light = Math.min(1, output.intensity);
          sum[0] += Math.min(1, output.r) * light;
          sum[1] += Math.min(1, output.g) * light;
          sum[2] += Math.min(1, output.b) * light;
          weight += light > 0.02 ? 1 : 0;
        });
        wash.current[i] = wash.current[i].map((now, c) => {
          const next = now + ((weight ? (sum[c] / weight) * 255 : 0) - now) * WASH_EASE;
          if (Math.abs(next - now) > 0.4) moved = true;
          return next;
        }) as Rgb;
      });
      if (moved) redraw((n) => n + 1);
    }, WASH_MS);
    return () => clearInterval(timer);
  }, [fixtures]);
  return wash.current;
}
