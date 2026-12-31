import * as Haptics from 'expo-haptics';
import React from 'react';
import { Pressable, StyleSheet, Text, View } from 'react-native';

import { control, sendLive, useApp } from './lib/store';
import { FogButton } from './panels/FogButton';
import { colors, radius, space, touch, type } from './theme';
import { Icon, Slider } from './ui';

/** What must be reachable at any moment of the evening, whatever the screen. */
export function ControlBar({ width }: { width: number }) {
  const roomy = width >= 640;
  const fixtures = useApp((s) => s.fixtures);
  const machines = fixtures.filter((f) => f.channels.some((c) => c.key === 'fog'));
  const fog = machines.filter((f) => !f.fog?.heavy).map((f) => f.id);
  const heavyFog = machines.filter((f) => f.fog?.heavy).map((f) => f.id);
  const both = fog.length > 0 && heavyFog.length > 0;
  const fogStyle = roomy && (!both || width >= 960) ? 'labelled' : 'icon';
  const captioned = fogStyle === 'icon' && heavyFog.length > 0;
  // On a phone the show screen already marks what is running. Elsewhere it needs its stop button.
  const showing = useApp((s) => s.tab === 'show' && s.showRoute.name === 'home');
  const running = useApp((s) => !!(s.status?.sound || s.status?.autoShow || s.status?.playback));
  return (
    <View style={styles.bar}>
      {!roomy && !showing && running ? <View style={{ width: '100%' }}><NowPlaying /></View> : null}
      <BlackoutButton labelled={roomy} />
      <View style={{ flex: 1 }}><MasterFader /></View>
      {fog.length > 0 ? <FogButton compact={fogStyle} captioned={captioned} onChange={(values) => sendLive(fog, values)} /> : null}
      {heavyFog.length > 0 ? <FogButton heavy compact={fogStyle} captioned={captioned} onChange={(values) => sendLive(heavyFog, values)} /> : null}
      {roomy ? <View style={{ width: width >= 900 ? 300 : 190 }}><NowPlaying /></View> : null}
    </View>
  );
}

function BlackoutButton({ labelled }: { labelled: boolean }) {
  const blackout = useApp((s) => !!s.status?.blackout);
  const toggle = () => {
    Haptics.impactAsync(Haptics.ImpactFeedbackStyle.Heavy).catch(() => {});
    control.blackout(!blackout);
  };
  const color = blackout ? '#fff' : colors.danger;
  return (
    <Pressable accessibilityRole="button" accessibilityLabel={blackout ? 'Rallumer, blackout actif' : 'Blackout : tout couper'} accessibilityState={{ selected: blackout }}
      onPress={toggle} style={({ pressed }) => [styles.blackout, labelled && styles.labelled, blackout && styles.blackoutOn, pressed && { opacity: 0.75 }]}>
      <Icon name="power" size={24} color={color} />
      {labelled ? <Text style={[styles.buttonText, { color }]}>{blackout ? 'Rallumer' : 'Blackout'}</Text> : null}
    </Pressable>
  );
}

function MasterFader() {
  const master = useApp((s) => s.status?.master ?? 1);
  return <Slider label="Master" value={master} min={0} max={1} step={0.01} onChange={control.master} />;
}

/** What is running, and how to stop it. A sound comes first: it is the shortest. */
function NowPlaying() {
  const status = useApp((s) => s.status);
  const scenes = useApp((s) => s.scenes);
  const sounds = useApp((s) => s.sounds);
  const sound = status?.sound ? sounds.find((x) => x.id === status.sound!.id) : undefined;
  const scene = status?.playback ? scenes.find((x) => x.id === status.playback!.sceneId) : undefined;

  if (sound) return <Now icon={sound.icon} color={sound.color} title={sound.name} caption="Son en cours" onStop={control.stopSound} />;
  if (status?.autoShow) {
    return <Now icon="auto-fix" color={colors.text} title="Spectacle auto" caption={status.auto?.styleName || 'En cours'} onStop={() => control.autoShow(false, 'spotify')} />;
  }
  if (scene) {
    return <Now icon="play" color={scene.color} title={scene.name} caption={`Étape ${status!.playback!.stepIndex + 1} sur ${status!.playback!.stepCount}`} onStop={control.stop} />;
  }
  return <Text style={[type.caption, { textAlign: 'center' }]}>Rien en cours</Text>;
}

function Now({ icon, color, title, caption, onStop }: { icon: string; color: string; title: string; caption: string; onStop: () => void }) {
  return (
    <View style={styles.now}>
      <Icon name={icon} size={22} color={color} />
      <View style={{ flex: 1 }}>
        <Text numberOfLines={1} style={[type.label, { color: colors.text, fontWeight: '600' }]}>{title}</Text>
        <Text numberOfLines={1} style={type.caption}>{caption}</Text>
      </View>
      <Pressable accessibilityRole="button" accessibilityLabel={`Arrêter ${title}`} onPress={onStop} style={({ pressed }) => [styles.stop, pressed && { opacity: 0.7 }]}>
        <Icon name="stop" size={22} color={colors.text} />
      </Pressable>
    </View>
  );
}

const styles = StyleSheet.create({
  bar: {
    flexDirection: 'row', flexWrap: 'wrap', alignItems: 'center', gap: space.sm, padding: space.sm, backgroundColor: colors.surface,
    borderRadius: radius.lg + space.xs, borderWidth: 1, borderColor: colors.border,
  },
  blackout: { height: 56, width: 56, borderRadius: radius.md, flexDirection: 'row', alignItems: 'center', justifyContent: 'center', gap: space.sm, backgroundColor: colors.dangerSoft },
  blackoutOn: { backgroundColor: '#D92D23' },
  labelled: { width: 128 },
  buttonText: { fontSize: 15, fontWeight: '700' },
  now: { flexDirection: 'row', alignItems: 'center', gap: space.md, paddingLeft: space.sm },
  stop: { width: touch, height: touch, borderRadius: radius.pill, alignItems: 'center', justifyContent: 'center', backgroundColor: colors.surface3 },
});
