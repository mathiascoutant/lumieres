import { LinearGradient } from 'expo-linear-gradient';
import React, { useState } from 'react';
import { Alert, Pressable, StyleSheet, Text, View } from 'react-native';

import { api } from '../lib/api';
import { sceneGradient } from '../lib/dmx';
import { useColumns, useLayout } from '../lib/layout';
import { control, useApp } from '../lib/store';
import { colors, radius, sceneColors, space, type } from '../theme';
import { Scene } from '../types';
import { Button, Chip, Field, Icon, Notice, Page, PageHeader } from '../ui';
import { AutoShowCard, AutoShowPage, FollowMusic } from './AutoShow';
import { BoardHeader, EditBadge } from './BoardHeader';
import { MusicCard } from './MusicCard';
import { newStep, SceneEditor, seconds } from './SceneEditor';
import { SoundBoard } from './SoundBoard';
import { SoundEditor } from './SoundEditor';
import { SpotifyLink } from './SpotifyLink';

/** Everything the evening needs on one screen. Its pages open in the same place. */
export function ShowPanel() {
  const route = useApp((s) => s.showRoute);
  const open = useApp((s) => s.openShow);
  const home = () => open({ name: 'home' });
  switch (route.name) {
    case 'home': return <Home />;
    case 'auto': return <AutoShowPage onClose={home} />;
    case 'spotify': return <SpotifyLink onClose={home} />;
    case 'newScene': return <NewScene onClose={home} />;
    case 'scene': return <SceneEditor key={route.id} id={route.id} onClose={home} />;
    case 'sound': return <SoundEditor key={route.id ?? 'new'} id={route.id} onClose={home} />;
  }
}

function Home() {
  const hasFixtures = useApp((s) => s.fixtures.length > 0);
  const { soundsAside } = useLayout();
  return (
    <Page>
      <MusicCard />
      {hasFixtures ? <AutoShowCard /> : <FirstSteps />}
      {soundsAside ? null : <SoundBoard />}
      <SceneBoard />
    </Page>
  );
}

function FirstSteps() {
  const set = useApp((s) => s.set);
  return (
    <View style={styles.first}>
      <Text style={type.heading}>Commence par tes lumières</Text>
      <Text style={[type.body, { color: colors.textDim }]}>Ajoute tes appareils : le spectacle automatique et les scènes s'en serviront ensuite.</Text>
      <Button kind="primary" icon="plus" label="Ajouter un appareil" onPress={() => set({ tab: 'lights', fixtureRoute: { name: 'add' } })} />
    </View>
  );
}

function SceneBoard() {
  const scenes = useApp((s) => s.scenes);
  const open = useApp((s) => s.openShow);
  const [editing, setEditing] = useState(false);
  const { itemWidth } = useColumns(156);
  const add = () => open({ name: 'newScene' });

  // Editing shows the scene on the real lights: not something to do by accident mid-party.
  const edit = (scene: Scene) => {
    const { status } = useApp.getState();
    const go = () => open({ name: 'scene', id: scene.id });
    if (!status?.autoShow && !status?.playback) return go();
    Alert.alert('Arrêter les lumières en cours ?', 'Pendant la modification, les projecteurs montrent la scène que tu règles.', [
      { text: 'Annuler', style: 'cancel' },
      { text: 'Modifier', onPress: () => { control.stop(); go(); } },
    ]);
  };

  return (
    <View style={{ gap: space.md }}>
      <BoardHeader title="Scènes" addLabel="Nouvelle scène" onAdd={add} editing={editing} onEditing={scenes.length ? setEditing : undefined} />
      {scenes.length === 0 ? (
        <Pressable accessibilityRole="button" accessibilityLabel="Créer ta première scène" onPress={add} style={({ pressed }) => [styles.empty, pressed && { opacity: 0.7 }]}>
          <Icon name="plus" size={26} color={colors.text} />
          <View style={{ flex: 1 }}>
            <Text style={type.strong}>Créer ta première scène</Text>
            <Text style={type.caption}>Par exemple « Repas » : du bleu, puis du vert, en boucle.</Text>
          </View>
        </Pressable>
      ) : (
        <View style={styles.grid}>
          {scenes.map((scene) => <ScenePad key={scene.id} scene={scene} width={itemWidth} editing={editing} onEdit={() => edit(scene)} />)}
        </View>
      )}
      {scenes.length > 0 ? <FollowMusic /> : null}
    </View>
  );
}

function ScenePad({ scene, width, editing, onEdit }: { scene: Scene; width: number; editing: boolean; onEdit: () => void }) {
  const playback = useApp((s) => (s.status?.playback?.sceneId === scene.id ? s.status.playback : null));
  const total = scene.steps.reduce((sum, st) => sum + st.durationMs, 0);
  const fraction = playback
    ? (playback.stepIndex + Math.min(1, playback.stepElapsedMs / Math.max(1, playback.stepDurationMs))) / Math.max(1, playback.stepCount)
    : 0;
  const info = playback
    ? playback.finished ? 'Dernière étape maintenue' : `Étape ${playback.stepIndex + 1} sur ${playback.stepCount}`
    : `${scene.steps.length} étape${scene.steps.length > 1 ? 's' : ''} · ${seconds(total)}`;
  const press = () => {
    if (editing) onEdit();
    else if (playback) control.stop();
    else control.play(scene.id);
  };
  return (
    <Pressable accessibilityRole="button" accessibilityState={{ selected: !!playback }}
      accessibilityLabel={editing ? `Modifier ${scene.name}` : playback ? `Arrêter ${scene.name}` : `Lancer ${scene.name}`}
      onPress={press} style={({ pressed }) => [styles.pad, { width }, pressed && styles.pressed]}>
      <LinearGradient colors={sceneGradient(scene)} start={{ x: 0, y: 0 }} end={{ x: 1, y: 0.4 }} style={StyleSheet.absoluteFill} />
      <LinearGradient colors={['rgba(8,9,12,0.05)', 'rgba(8,9,12,0.82)']} style={StyleSheet.absoluteFill} />
      {editing ? <View /> : <View style={styles.padPlay}><Icon name={playback ? 'stop' : 'play'} size={22} color="#fff" /></View>}
      <View>
        <Text numberOfLines={1} style={styles.padTitle}>{scene.name}</Text>
        <Text numberOfLines={1} style={styles.padInfo}>{info}</Text>
      </View>
      {playback ? <View style={[styles.progress, { width: `${fraction * 100}%` }]} /> : null}
      {playback ? <View pointerEvents="none" style={styles.ring} /> : null}
      {editing ? <EditBadge /> : null}
    </Pressable>
  );
}

const SUGGESTIONS = ['Entrée', 'Repas', 'Slow', 'Danse', 'Discours'];

function NewScene({ onClose }: { onClose: () => void }) {
  const scenes = useApp((s) => s.scenes);
  const open = useApp((s) => s.openShow);
  const [name, setName] = useState('');
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const create = async () => {
    setSaving(true);
    try {
      const scene = await api.createScene({
        name: name.trim(), color: sceneColors[scenes.length % sceneColors.length], loop: true, steps: [newStep(0)],
      });
      useApp.getState().localScene(scene);
      open({ name: 'scene', id: scene.id });
    } catch (e: any) {
      setError(e.message);
      setSaving(false);
    }
  };

  return (
    <Page form>
      <PageHeader title="Nouvelle scène" onBack={onClose} />
      <Field label="Nom de la scène" value={name} onChangeText={setName} placeholder="ex. Repas" clear />
      <View style={styles.chips}>
        {SUGGESTIONS.map((s) => <Chip key={s} label={s} active={name === s} onPress={() => setName(s)} />)}
      </View>
      {error ? <Notice tone="danger">{error}</Notice> : null}
      <Button kind="primary" icon="arrow-right" label="Choisir les couleurs" disabled={!name.trim()} loading={saving} onPress={create} />
    </Page>
  );
}

const styles = StyleSheet.create({
  grid: { flexDirection: 'row', flexWrap: 'wrap', gap: space.md },
  chips: { flexDirection: 'row', flexWrap: 'wrap', gap: space.sm },
  first: { backgroundColor: colors.surface, borderRadius: radius.xl, padding: space.xl, gap: space.md },
  empty: {
    flexDirection: 'row', alignItems: 'center', gap: space.lg, minHeight: 88, paddingHorizontal: space.xl, borderRadius: radius.lg,
    borderWidth: 1.5, borderStyle: 'dashed', borderColor: colors.surface3,
  },
  pad: { height: 124, borderRadius: radius.lg, overflow: 'hidden', padding: space.lg, justifyContent: 'space-between', backgroundColor: colors.surface2 },
  pressed: { opacity: 0.88, transform: [{ scale: 0.97 }] },
  padPlay: { width: 38, height: 38, borderRadius: 19, alignItems: 'center', justifyContent: 'center', backgroundColor: 'rgba(8,9,12,0.45)' },
  padTitle: { color: '#fff', fontSize: 18, fontWeight: '700', letterSpacing: -0.3 },
  padInfo: { color: 'rgba(255,255,255,0.82)', fontSize: 13, marginTop: 2 },
  progress: { position: 'absolute', left: 0, bottom: 0, height: 6, backgroundColor: '#fff' },
  ring: { position: 'absolute', top: 0, left: 0, right: 0, bottom: 0, borderRadius: radius.lg, borderWidth: 3, borderColor: '#fff' },
});
