import React, { useEffect, useRef, useState } from 'react';
import { Alert, Pressable, ScrollView, StyleSheet, Text, View } from 'react-native';

import { api } from '../lib/api';
import { lookColor, stepColor } from '../lib/dmx';
import { control, useApp } from '../lib/store';
import { colors, page, radius, space, type } from '../theme';
import { Fixture, Look, Scene, Step } from '../types';
import { Button, Card, Chip, Disclosure, Field, Icon, IconButton, Notice, Page, PageHeader, Section, Stepper, ToggleRow } from '../ui';
import { FixtureControls } from './FixtureControls';

export const seconds = (ms: number) => {
  const s = ms / 1000;
  return s >= 60 ? `${Math.floor(s / 60)} min ${Math.round(s % 60)} s` : `${Number.isInteger(s) ? s : s.toFixed(1).replace('.', ',')} s`;
};

const STEP_WIDTH = 116;

const newId = () => Math.random().toString(36).slice(2, 10);

export function newStep(index: number, looks: Look = {}): Step {
  return { id: newId(), name: `Étape ${index + 1}`, durationMs: 5000, fadeMs: 500, looks };
}

export function SceneEditor({ id, onClose }: { id: string; onClose: () => void }) {
  const scene = useApp((s) => s.scenes.find((x) => x.id === id));
  const fixtures = useApp((s) => s.fixtures);
  const selection = useApp((s) => s.selection);
  const select = useApp((s) => s.select);
  const playing = useApp((s) => s.status?.playback?.sceneId === id);
  const liveStep = useApp((s) => (s.status?.playback?.sceneId === id ? s.status.playback.stepIndex : null));
  const [stepIndex, setStepIndex] = useState(0);
  const timeline = useRef<React.ComponentRef<typeof ScrollView>>(null);
  const [error, setError] = useState<string | null>(null);
  const saveTimer = useRef<ReturnType<typeof setTimeout> | null>(null);
  const pending = useRef<Scene | null>(null);

  const flush = () => {
    if (saveTimer.current) clearTimeout(saveTimer.current);
    saveTimer.current = null;
    const toSave = pending.current;
    pending.current = null;
    if (toSave) api.updateScene(toSave).then(() => setError(null)).catch((e) => setError(e.message));
  };

  useEffect(() => {
    if (!scene) onClose();
  }, [!scene]);

  // Leaving the editor saves what is pending and gives the lights back.
  useEffect(() => () => {
    flush();
    control.preview(null);
  }, []);

  const step = scene?.steps[Math.min(stepIndex, (scene?.steps.length ?? 1) - 1)];

  // The lights show the step being edited, unless the whole scene is being tested.
  useEffect(() => {
    if (step && !playing) control.preview(step.looks);
  }, [step, playing]);

  useEffect(() => {
    if (liveStep !== null) setStepIndex(liveStep);
  }, [liveStep]);

  // Keeps the chosen step in sight, with the one before it.
  useEffect(() => {
    timeline.current?.scrollTo({ x: Math.max(0, stepIndex - 1) * (STEP_WIDTH + space.sm), animated: true });
  }, [stepIndex]);

  if (!scene || !step) return null;

  const change = (next: Scene) => {
    useApp.getState().localScene(next);
    pending.current = next;
    if (saveTimer.current) clearTimeout(saveTimer.current);
    saveTimer.current = setTimeout(flush, 350);
  };
  const changeStep = (patch: Partial<Step>) => {
    change({ ...scene, steps: scene.steps.map((s) => (s.id === step.id ? { ...s, ...patch } : s)) });
  };
  const addStep = () => {
    const index = scene.steps.length;
    // Starts from the previous step: changing one colour is the usual next move.
    change({ ...scene, steps: [...scene.steps, { ...newStep(index, JSON.parse(JSON.stringify(step.looks))), section: step.section }] });
    setStepIndex(index);
  };
  const removeStep = () => {
    if (scene.steps.length <= 1) return;
    change({ ...scene, steps: scene.steps.filter((s) => s.id !== step.id) });
    setStepIndex(Math.max(0, stepIndex - 1));
  };
  const moveStep = (by: number) => {
    const steps = [...scene.steps];
    const i = steps.indexOf(step);
    if (i + by < 0 || i + by >= steps.length) return;
    steps.splice(i, 1);
    steps.splice(i + by, 0, step);
    change({ ...scene, steps });
    setStepIndex(i + by);
  };
  const remove = () => Alert.alert('Supprimer cette scène ?', scene.name, [
    { text: 'Annuler', style: 'cancel' },
    { text: 'Supprimer', style: 'destructive', onPress: () => {
      pending.current = null;
      if (saveTimer.current) clearTimeout(saveTimer.current);
      api.deleteScene(id).then(onClose).catch((e) => setError(e.message));
    } },
  ]);
  const test = () => {
    if (playing) {
      control.stop();
      return;
    }
    flush();
    // Saved first, so the server plays what is on screen.
    setTimeout(() => control.play(id, stepIndex), 120);
  };

  const inStep = (f: Fixture) => !!step.looks[f.id];
  const selected = fixtures.filter((f) => selection.includes(f.id));

  const getValue = (f: Fixture, key: string) => {
    const v = step.looks[f.id]?.[key];
    if (v !== undefined) return v;
    if (key === 'dimmer') return 255;
    return f.channels.find((c) => c.key === key)?.default ?? 0;
  };
  const onValues = (values: Record<string, number>) => {
    const looks: Look = { ...step.looks };
    selected.forEach((f) => { looks[f.id] = { ...looks[f.id], ...values }; });
    changeStep({ looks });
  };
  const toggleFixture = (f: Fixture) => {
    if (selection.includes(f.id)) select(selection.filter((x) => x !== f.id));
    else {
      select([...selection, f.id]);
      if (!inStep(f)) changeStep({ looks: { ...step.looks, [f.id]: {} } });
    }
  };
  const selectAll = () => {
    const looks: Look = { ...step.looks };
    fixtures.forEach((f) => { looks[f.id] = looks[f.id] ?? {}; });
    changeStep({ looks });
    select(fixtures.map((f) => f.id));
  };
  const removeSelected = () => {
    const looks: Look = { ...step.looks };
    selection.forEach((fid) => delete looks[fid]);
    changeStep({ looks });
    select([]);
  };

  const lastStep = scene.steps.length <= 1;
  return (
    <Page form>
      <PageHeader title={scene.name} backLabel="Retour à la soirée" onBack={onClose}>
        <Button compact kind={playing ? 'danger' : 'primary'} icon={playing ? 'stop' : 'play'} label={playing ? 'Arrêter' : 'Tester'} onPress={test} />
      </PageHeader>
      {error ? <Notice tone="danger">{error}</Notice> : null}

      <ScrollView ref={timeline} horizontal showsHorizontalScrollIndicator={false} style={styles.timeline} contentContainerStyle={styles.timelineContent}>
        {scene.steps.map((s, i) => {
          const active = s.id === step.id;
          return (
            <Pressable key={s.id} accessibilityRole="button" accessibilityLabel={`${s.name}, ${seconds(s.durationMs)}`} accessibilityState={{ selected: active }}
              onPress={() => { setStepIndex(i); if (playing) control.stop(); }} style={[styles.stepCard, active && { borderColor: colors.accent }]}>
              <View style={[styles.stepColor, { backgroundColor: stepColor(s) ?? colors.surface3 }]}>
                {liveStep === i ? <View style={styles.live}><Icon name="play" size={16} color="#fff" /></View> : null}
              </View>
              <Text numberOfLines={1} style={[type.label, { color: colors.text }]}>{s.name}</Text>
              <Text style={type.caption}>{seconds(s.durationMs)}</Text>
            </Pressable>
          );
        })}
        <Pressable accessibilityRole="button" accessibilityLabel="Ajouter une étape" onPress={addStep} style={[styles.stepCard, styles.addStep]}>
          <Icon name="plus" size={26} color={colors.text} />
          <Text style={type.label}>Étape</Text>
        </Pressable>
      </ScrollView>

      <Section title="Lumières de cette étape" right={<Button compact kind="ghost" label="Toutes" onPress={selectAll} />}>
        {fixtures.length === 0 ? <Text style={type.caption}>Aucun appareil pour l'instant.</Text> : null}
        <View style={styles.chips}>
          {fixtures.map((f) => (
            <Chip key={f.id} label={f.name} active={selection.includes(f.id)} tone={inStep(f) ? 'included' : undefined}
              dot={lookColor(step.looks[f.id]) ?? undefined} onPress={() => toggleFixture(f)} />
          ))}
        </View>
        {selected.length > 0 ? (
          <Card>
            <FixtureControls fixtures={selected} getValue={getValue} onChange={onValues} />
            <Button compact icon="lightbulb-off-outline" label="Éteindre pour cette étape" onPress={removeSelected} />
          </Card>
        ) : <Text style={type.caption}>Touche une lumière pour choisir sa couleur. Celles que tu ne touches pas restent éteintes.</Text>}
      </Section>

      <Section title="Durée" right={(
        <View style={{ flexDirection: 'row' }}>
          <IconButton icon="arrow-left" size={20} label="Avancer cette étape" disabled={stepIndex === 0} onPress={() => moveStep(-1)} />
          <IconButton icon="arrow-right" size={20} label="Reculer cette étape" disabled={stepIndex >= scene.steps.length - 1} onPress={() => moveStep(1)} />
          <IconButton icon="trash-can-outline" size={20} label="Supprimer cette étape" color={colors.danger} disabled={lastStep} onPress={removeStep} />
        </View>
      )}>
        <View style={styles.pair}>
          <View style={{ flex: 1 }}>
            <Stepper label="Étape (secondes)" value={step.durationMs / 1000} min={0.5} max={600} step={0.5}
              onChange={(v) => changeStep({ durationMs: v * 1000, fadeMs: Math.min(step.fadeMs, v * 1000) })} />
          </View>
          <View style={{ flex: 1 }}>
            <Stepper label="Fondu (secondes)" value={step.fadeMs / 1000} min={0} max={step.durationMs / 1000} step={0.5}
              onChange={(v) => changeStep({ fadeMs: v * 1000 })} />
          </View>
        </View>
      </Section>

      <Disclosure icon="cog" title="Réglages de la scène" summary={`${scene.name} · ${scene.loop ? 'en boucle' : 'une seule fois'}`}>
        <Field label="Nom de la scène" value={scene.name} onChangeText={(name) => change({ ...scene, name })} />
        <Field label="Nom de l'étape choisie" value={step.name} onChangeText={(name) => changeStep({ name })} />
        <ToggleRow label="Tourner en boucle" helper={scene.loop ? 'Repart de la première étape.' : "S'arrête sur la dernière étape."} value={scene.loop} onChange={(loop) => change({ ...scene, loop })} />
        <Button kind="danger" icon="trash-can-outline" label="Supprimer la scène" onPress={remove} />
      </Disclosure>
    </Page>
  );
}

const styles = StyleSheet.create({
  pair: { flexDirection: 'row', gap: space.md },
  chips: { flexDirection: 'row', flexWrap: 'wrap', gap: space.sm },
  timeline: { flexGrow: 0, marginHorizontal: -page },
  timelineContent: { gap: space.sm, paddingHorizontal: page },
  stepCard: { width: STEP_WIDTH, padding: space.sm, gap: 2, borderRadius: radius.lg, backgroundColor: colors.surface, borderWidth: 2, borderColor: 'transparent' },
  stepColor: { height: 60, borderRadius: radius.sm, alignItems: 'center', justifyContent: 'center', marginBottom: space.xs },
  live: { width: 30, height: 30, borderRadius: 15, alignItems: 'center', justifyContent: 'center', backgroundColor: 'rgba(8,9,12,0.6)' },
  addStep: { alignItems: 'center', justifyContent: 'center', borderStyle: 'dashed', borderColor: colors.surface3, backgroundColor: 'transparent' },
});
