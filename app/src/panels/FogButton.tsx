import * as Haptics from 'expo-haptics';
import React, { useEffect, useRef, useState } from 'react';
import { Pressable, StyleSheet, Text } from 'react-native';

import { colors, radius, space } from '../theme';
import { Icon } from '../ui';

// The server stops the machines after the same times.
const MAX_HOLD_MS = 5000;
const HEAVY_MAX_HOLD_MS = 60000;

/** Fires only while held. The repeat is what the server's fog safety timeout waits for. */
export function FogButton({ onChange, compact, heavy, captioned }: {
  onChange: (v: Record<string, number>) => void; compact?: 'icon' | 'labelled'; heavy?: boolean;
  /** Names the icon-only button, when two of them sit side by side. */
  captioned?: boolean;
}) {
  const [held, setHeld] = useState(false);
  const timer = useRef<ReturnType<typeof setInterval> | null>(null);

  const clear = () => {
    if (timer.current) clearInterval(timer.current);
    timer.current = null;
  };
  const stop = () => {
    clear();
    setHeld(false);
    onChange({ fog: 0 });
  };
  useEffect(() => clear, []);

  const name = heavy ? 'Fumée lourde' : 'Fumée';
  const color = held ? colors.onAccent : colors.text;
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityLabel={`Maintenir pour envoyer la ${name.toLowerCase()}`}
      onPressIn={() => {
        clear(); // a second finger must not leave the first repeat running forever
        setHeld(true);
        Haptics.impactAsync(Haptics.ImpactFeedbackStyle.Medium).catch(() => {});
        onChange({ fog: 255 });
        const until = Date.now() + (heavy ? HEAVY_MAX_HOLD_MS : MAX_HOLD_MS);
        timer.current = setInterval(() => (Date.now() < until ? onChange({ fog: 255 }) : stop()), 500);
      }}
      onPressOut={stop}
      style={[styles.fog, compact && styles.compact, compact === 'labelled' && { width: heavy ? 162 : 118 }, captioned && styles.captioned, held && { backgroundColor: colors.accent }]}
    >
      <Icon name={heavy ? 'waves' : 'weather-fog'} size={captioned ? 22 : 24} color={color} />
      {captioned ? <Text style={{ color, fontSize: 12, fontWeight: '700' }}>{heavy ? 'Lourde' : 'Fumée'}</Text> : null}
      {compact === 'icon' ? null : (
        <Text style={{ color, fontSize: 15, fontWeight: '700' }}>{compact ? name : held ? `${name} en cours` : `Maintenir pour la ${name.toLowerCase()}`}</Text>
      )}
    </Pressable>
  );
}

const styles = StyleSheet.create({
  fog: {
    minHeight: 72, borderRadius: radius.md, backgroundColor: colors.surface2, flexDirection: 'row', alignItems: 'center',
    justifyContent: 'center', gap: space.sm,
  },
  compact: { minHeight: 56, height: 56, width: 56 },
  captioned: { flexDirection: 'column', gap: 2 },
});
