import React, { useContext } from 'react';
import { Image, Pressable, StyleSheet, Text, View } from 'react-native';

import { PanelWidth } from '../lib/layout';
import { useApp } from '../lib/store';
import { colors, radius, space, touch, type } from '../theme';
import { NextTrack } from '../types';
import { Icon } from '../ui';

const clock = (seconds: number) => {
  const s = Math.max(0, Math.round(seconds));
  return `${Math.floor(s / 60)}:${String(s % 60).padStart(2, '0')}`;
};

/** The music playing on the Mac, how long it still lasts and the two tracks after it. */
export function MusicCard() {
  const player = useApp((s) => s.status?.player);
  const spotify = useApp((s) => s.status?.spotify);
  const open = useApp((s) => s.openShow);
  const wide = useContext(PanelWidth) >= 560;

  if (!player) {
    return (
      <View style={[styles.card, styles.head]}>
        <Cover size={44} />
        <View style={{ flex: 1 }}>
          <Text style={type.strong}>Aucune musique en cours</Text>
          <Text style={type.caption}>Lance un morceau dans Spotify sur le Mac.</Text>
        </View>
      </View>
    );
  }

  const left = player.duration - player.position;
  return (
    <View style={styles.card}>
      <View style={styles.head}>
        <Cover size={64} url={player.artwork} />
        <View style={{ flex: 1 }}>
          <Text numberOfLines={1} style={type.heading}>{player.title}</Text>
          <Text numberOfLines={1} style={[type.label, { marginTop: 2 }]}>{player.artist}</Text>
        </View>
        {player.duration > 0 ? (
          <View accessible accessibilityLabel={`Se termine dans ${clock(left)}`} style={{ alignItems: 'flex-end' }}>
            <Text style={[type.title, styles.digits]}>{clock(left)}</Text>
            <Text style={type.caption}>{player.playing ? 'avant la fin' : 'en pause'}</Text>
          </View>
        ) : null}
      </View>
      {player.duration > 0 ? (
        <View style={styles.track}>
          <View style={[styles.fill, { width: `${Math.min(100, (player.position / player.duration) * 100)}%` }]} />
        </View>
      ) : null}
      {player.app !== 'Spotify' ? null : !spotify?.linked ? (
        <Pressable accessibilityRole="button" accessibilityLabel="Relier Spotify pour voir les 2 morceaux suivants" onPress={() => open({ name: 'spotify' })}
          style={({ pressed }) => [styles.link, pressed && { opacity: 0.7 }]}>
          <Icon name="playlist-music" size={22} color={colors.text} />
          <Text style={[type.label, { flex: 1, color: colors.text }]}>Relie Spotify pour voir les 2 morceaux suivants</Text>
          <Icon name="chevron-right" size={22} color={colors.textMute} />
        </Pressable>
      ) : player.next.length > 0 ? (
        <View style={{ gap: space.sm }}>
          <Text style={type.caption}>Ensuite</Text>
          <View style={[{ gap: space.md }, wide && { flexDirection: 'row' }]}>
            {player.next.map((t, i) => <Next key={`${t.id}-${i}`} track={t} wide={wide} />)}
          </View>
        </View>
      ) : (
        <Text style={type.caption}>{spotify.error || 'Aucun morceau prévu ensuite pour le moment.'}</Text>
      )}
    </View>
  );
}

function Next({ track, wide }: { track: NextTrack; wide: boolean }) {
  return (
    <View style={[styles.next, wide && { flex: 1 }]}>
      <Cover size={40} url={track.artwork} />
      <View style={{ flex: 1 }}>
        <Text numberOfLines={1} style={[type.label, { color: colors.text, fontWeight: '600' }]}>{track.title}</Text>
        <Text numberOfLines={1} style={type.caption}>{track.artist}</Text>
      </View>
      <Text style={[type.caption, styles.digits]}>{clock(track.durationMs / 1000)}</Text>
    </View>
  );
}

function Cover({ size, url }: { size: number; url?: string }) {
  const shape = { width: size, height: size, borderRadius: size > 50 ? radius.sm : 8 };
  if (url) return <Image source={{ uri: url }} style={[shape, { backgroundColor: colors.surface3 }]} />;
  return <View style={[styles.cover, shape]}><Icon name="music" size={size * 0.45} color={colors.textDim} /></View>;
}

const styles = StyleSheet.create({
  card: { backgroundColor: 'rgba(24,26,32,0.86)', borderRadius: radius.xl, borderWidth: 1, borderColor: colors.border, padding: space.lg, gap: space.md },
  head: { flexDirection: 'row', alignItems: 'center', gap: space.md },
  cover: { alignItems: 'center', justifyContent: 'center', backgroundColor: colors.surface3 },
  digits: { fontVariant: ['tabular-nums'] },
  track: { height: 5, borderRadius: 3, backgroundColor: colors.surface3, overflow: 'hidden' },
  fill: { height: '100%', borderRadius: 3, backgroundColor: colors.text },
  link: { flexDirection: 'row', alignItems: 'center', gap: space.md, minHeight: touch, paddingHorizontal: space.md, borderRadius: radius.sm, backgroundColor: colors.surface2 },
  next: { flexDirection: 'row', alignItems: 'center', gap: space.md },
});
