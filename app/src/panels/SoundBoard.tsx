import * as Haptics from 'expo-haptics';
import { LinearGradient } from 'expo-linear-gradient';
import React, { useState } from 'react';
import { Image, Pressable, StyleSheet, Text, View } from 'react-native';

import { soundImageUrl } from '../lib/api';
import { useColumns } from '../lib/layout';
import { control, useApp } from '../lib/store';
import { colors, page, radius, space, type } from '../theme';
import { Sound } from '../types';
import { Button, Icon } from '../ui';
import { BoardHeader, EditBadge } from './BoardHeader';

/** The sound shortcuts, played by the Mac over the music. */
export function SoundBoard({ inset = page }: { inset?: number }) {
  const sounds = useApp((s) => s.sounds);
  const current = useApp((s) => s.status?.sound ?? null);
  const open = useApp((s) => s.openShow);
  const [editing, setEditing] = useState(false);
  const { itemWidth } = useColumns(104, space.md, inset);
  const add = () => open({ name: 'sound', id: null });

  const press = (sound: Sound) => {
    if (editing) {
      setEditing(false);
      open({ name: 'sound', id: sound.id });
      return;
    }
    Haptics.impactAsync(Haptics.ImpactFeedbackStyle.Medium).catch(() => {});
    control.sound(sound.id);
  };

  return (
    <View style={{ gap: space.md }}>
      <BoardHeader title="Sons" addLabel="Ajouter un son" onAdd={add} editing={editing} onEditing={sounds.length ? setEditing : undefined}>
        {current && !editing ? <Button compact icon="stop" label="Couper" onPress={control.stopSound} /> : null}
      </BoardHeader>
      {sounds.length === 0 ? (
        <Pressable accessibilityRole="button" accessibilityLabel="Ajouter ton premier son" onPress={add} style={({ pressed }) => [styles.empty, pressed && { opacity: 0.7 }]}>
          <Icon name="plus" size={26} color={colors.text} />
          <View style={{ flex: 1 }}>
            <Text style={type.strong}>Ajouter ton premier son</Text>
            <Text style={type.caption}>Spotify baisse, ton MP3 joue, puis la musique remonte.</Text>
          </View>
        </Pressable>
      ) : (
        <View style={styles.grid}>
          {sounds.map((sound) => {
            const playing = current?.id === sound.id;
            const image = sound.image ? soundImageUrl(sound) : '';
            const fraction = playing ? Math.min(1, current.elapsedMs / Math.max(1, current.durationMs)) : 0;
            const ink = image ? '#fff' : colors.onAccent;
            return (
              <Pressable key={sound.id} accessibilityRole="button" accessibilityState={{ selected: playing }}
                accessibilityLabel={editing ? `Modifier ${sound.name}` : playing ? `Relancer ${sound.name}` : `Jouer ${sound.name}`}
                onPress={() => press(sound)}
                style={({ pressed }) => [styles.pad, { width: itemWidth, backgroundColor: sound.color }, pressed && styles.pressed]}>
                {image ? (
                  <>
                    <Image source={{ uri: image }} style={StyleSheet.absoluteFill} resizeMode="cover" />
                    <LinearGradient colors={['rgba(8,9,12,0)', 'rgba(8,9,12,0.8)']} style={StyleSheet.absoluteFill} />
                    <View />
                  </>
                ) : <Icon name={sound.icon} size={34} color={ink} />}
                <Text numberOfLines={2} style={[styles.name, { color: ink }]}>{sound.name}</Text>
                {playing ? <View style={[styles.progress, { width: `${fraction * 100}%` }]} /> : null}
                {playing ? <View pointerEvents="none" style={styles.ring} /> : null}
                {editing ? <EditBadge /> : null}
              </Pressable>
            );
          })}
        </View>
      )}
    </View>
  );
}

export function SoundIcon({ icon, color, image, size = 46 }: { icon: string; color: string; image: string; size?: number }) {
  if (image) return <Image source={{ uri: image }} style={StyleSheet.absoluteFill} resizeMode="cover" />;
  return (
    <View style={[StyleSheet.absoluteFill, styles.center, { backgroundColor: color }]}>
      <Icon name={icon} size={size} color={colors.onAccent} />
    </View>
  );
}

const styles = StyleSheet.create({
  center: { alignItems: 'center', justifyContent: 'center' },
  grid: { flexDirection: 'row', flexWrap: 'wrap', gap: space.md },
  empty: {
    flexDirection: 'row', alignItems: 'center', gap: space.lg, minHeight: 88, paddingHorizontal: space.xl, borderRadius: radius.lg,
    borderWidth: 1.5, borderStyle: 'dashed', borderColor: colors.surface3,
  },
  pad: { height: 116, borderRadius: radius.lg, overflow: 'hidden', padding: space.md + 2, justifyContent: 'space-between' },
  pressed: { opacity: 0.85, transform: [{ scale: 0.95 }] },
  name: { fontSize: 16, lineHeight: 19, fontWeight: '700', letterSpacing: -0.2 },
  progress: { position: 'absolute', left: 0, bottom: 0, height: 7, backgroundColor: '#fff' },
  ring: { position: 'absolute', top: 0, left: 0, right: 0, bottom: 0, borderRadius: radius.lg, borderWidth: 4, borderColor: '#fff' },
});
