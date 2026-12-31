import React, { useContext, useEffect, useRef, useState } from 'react';
import { Pressable, StyleSheet, Text, View } from 'react-native';

import { categoryIcons, categoryLabels, overlapping } from '../lib/dmx';
import { fixtureColor, PanelWidth, useColumns, useTick } from '../lib/layout';
import { control, dmxFrame, sendLive, useApp } from '../lib/store';
import { colors, radius, space, type } from '../theme';
import { Category, Fixture } from '../types';
import { Button, Card, Chip, EmptyState, Icon, Page, PageHeader } from '../ui';
import { AddFixture } from './AddFixture';
import { DetectPanel } from './DetectPanel';
import { FixtureControls } from './FixtureControls';
import { FixtureEditor } from './FixtureEditor';

export function LightsPanel() {
  const route = useApp((s) => s.fixtureRoute);
  const set = useApp((s) => s.set);
  if (route.name === 'detect') return <DetectPanel startScan={route.scan} />;
  if (route.name === 'add') {
    // A fixture picked from the detection returns there, to add the next one.
    const back = route.detected ? { name: 'detect', scan: false } as const : { name: 'list' } as const;
    return <AddFixture detected={route.detected} onClose={() => set({ fixtureRoute: back })} />;
  }
  if (route.name === 'edit') return <FixtureEditor key={route.id} id={route.id} onClose={() => set({ fixtureRoute: { name: 'list' } })} />;
  return <Lights />;
}

/** Touch lights, then give them a colour. */
function Lights() {
  const fixtures = useApp((s) => s.fixtures);
  const selection = useApp((s) => s.selection);
  const select = useApp((s) => s.select);
  const manual = useApp((s) => (s.status?.liveIds.length ?? 0) > 0);
  const sceneId = useApp((s) => s.status?.playback?.sceneId);
  const set = useApp((s) => s.set);
  const { itemWidth } = useColumns(168, space.sm);
  const wide = useContext(PanelWidth) >= 560;
  const tick = useTick(300);

  // What the user set by hand. Anything else shows the DMX value really going out.
  const touched = useRef<Record<string, Record<string, number>>>({});
  const [, redraw] = useState(0);
  useEffect(() => { touched.current = {}; }, [sceneId]);

  const add = () => set({ fixtureRoute: { name: 'add' } });
  const detect = () => set({ fixtureRoute: { name: 'detect', scan: true } });

  if (fixtures.length === 0) {
    return (
      <Page>
        <PageHeader title="Lumières" />
        <EmptyState icon="spotlight-beam" title="Ajoute ton premier appareil" text="Lance une détection sur le câble DMX, ou scanne son code-barres, ou tape son modèle.">
          <Button kind="primary" icon="access-point" label="Détecter les appareils" onPress={detect} />
          <Button icon="plus" label="Ajouter à la main" onPress={add} />
        </EmptyState>
      </Page>
    );
  }

  const selected = fixtures.filter((f) => selection.includes(f.id));
  const getValue = (f: Fixture, key: string) => {
    const mine = touched.current[f.id]?.[key];
    if (mine !== undefined) return mine;
    const i = f.channels.findIndex((c) => c.key === key);
    if (i >= 0) return dmxFrame[f.address - 1 + i] ?? 0;
    return key === 'dimmer' ? 255 : 0;
  };
  const onChange = (values: Record<string, number>) => {
    const ids = selected.map((f) => f.id);
    ids.forEach((id) => { touched.current[id] = { ...touched.current[id], ...values }; });
    sendLive(ids, values);
    redraw((n) => n + 1);
  };
  const release = () => {
    touched.current = {};
    control.release();
    redraw((n) => n + 1);
  };
  const toggle = (id: string) => select(selection.includes(id) ? selection.filter((x) => x !== id) : [...selection, id]);

  // Several fixtures of a kind usually move together: one touch takes them all.
  const kinds = [...new Set(fixtures.map((f) => f.category))].filter((c) => fixtures.filter((f) => f.category === c).length > 1);
  const same = (ids: string[]) => ids.length === selection.length && ids.every((id) => selection.includes(id));
  const group = (label: string, ids: string[]) => (
    <Chip key={label} label={label} active={same(ids)} onPress={() => select(same(ids) ? [] : ids)} />
  );
  const lights = fixtures.filter((f) => f.category !== 'fog').map((f) => f.id);

  return (
    <Page>
      <PageHeader title="Lumières">
        {/* In the header, so that nothing moves under the finger while setting colours. */}
        {manual ? <Button compact kind="primary" icon="hand-back-right-off" label="Rendre la main" onPress={release} /> : null}
        {manual && !wide ? null : <Button compact icon="plus" label="Ajouter" onPress={add} />}
      </PageHeader>

      <View style={{ gap: space.md }}>
        <View style={styles.wrap}>
          {group('Toutes', lights)}
          {kinds.map((c: Category) => group(`${categoryLabels[c]} (${fixtures.filter((f) => f.category === c).length})`, fixtures.filter((f) => f.category === c).map((f) => f.id)))}
        </View>
        <View style={styles.wrap}>
          {fixtures.map((f) => (
            <LightTile key={f.id} fixture={f} width={itemWidth} active={selection.includes(f.id)} tick={tick}
              clash={overlapping(fixtures, f.address, f.channels.length, f.id).length > 0} onPress={() => toggle(f.id)} />
          ))}
        </View>
      </View>

      {selected.length > 0 ? (
        <Card style={{ gap: space.xl }}>
          <View style={styles.head}>
            <Text accessibilityRole="header" numberOfLines={1} style={[type.heading, { flex: 1 }]}>{selected.length > 1 ? `${selected.length} lumières` : selected[0].name}</Text>
            {selected.length === 1 ? (
              <Button compact icon="cog" label="Configurer" onPress={() => set({ fixtureRoute: { name: 'edit', id: selected[0].id } })} />
            ) : (
              <Button compact kind="ghost" label="Désélectionner" onPress={() => select([])} />
            )}
          </View>
          <FixtureControls fixtures={selected} getValue={getValue} onChange={onChange} fogAsButton />
        </Card>
      ) : (
        <Text style={[type.body, { color: colors.textDim, textAlign: 'center', paddingVertical: space.md }]}>Touche une ou plusieurs lumières pour les régler.</Text>
      )}
    </Page>
  );
}

/** Readable on the lamp, from deep blue to white. */
function inkOn(rgb: string) {
  const [r, g, b] = (rgb.match(/\d+/g) ?? []).map(Number);
  return rgb.startsWith('#') || 0.3 * r + 0.59 * g + 0.11 * b > 90 ? colors.onAccent : '#fff';
}

function LightTile({ fixture: f, width, active, clash, onPress }: { fixture: Fixture; width: number; active: boolean; clash: boolean; tick: number; onPress: () => void }) {
  const light = fixtureColor(f);
  const last = f.address + f.channels.length - 1;
  return (
    <Pressable accessibilityRole="button" accessibilityLabel={`${f.name}, adresse ${f.address}${clash ? ', adresse partagée' : ''}`} accessibilityState={{ selected: active }} onPress={onPress}
      style={({ pressed }) => [styles.tile, { width }, active && styles.tileOn, pressed && { opacity: 0.8, transform: [{ scale: 0.97 }] }]}>
      <View style={[styles.lamp, light ? { backgroundColor: light, shadowColor: light, shadowOpacity: 0.9 } : null]}>
        <Icon name={categoryIcons[f.category]} size={22} color={light ? inkOn(light) : colors.textDim} />
      </View>
      <View style={{ flex: 1 }}>
        <Text numberOfLines={2} style={styles.name}>{f.name}</Text>
        <View style={styles.address}>
          {clash ? <Icon name="alert" size={14} color={colors.warning} /> : null}
          <Text numberOfLines={1} style={type.caption}>DMX {last > f.address ? `${f.address}–${last}` : f.address}</Text>
        </View>
      </View>
    </Pressable>
  );
}

const styles = StyleSheet.create({
  wrap: { flexDirection: 'row', flexWrap: 'wrap', gap: space.sm },
  head: { flexDirection: 'row', alignItems: 'center', gap: space.md, minHeight: 44 },
  tile: {
    flexDirection: 'row', alignItems: 'center', gap: space.md, minHeight: 78, padding: space.md, borderRadius: radius.lg,
    backgroundColor: colors.surface, borderWidth: 2, borderColor: 'transparent',
  },
  tileOn: { borderColor: colors.text, backgroundColor: colors.surface2 },
  lamp: {
    width: 42, height: 42, borderRadius: 21, alignItems: 'center', justifyContent: 'center', backgroundColor: colors.surface3,
    shadowRadius: 12, shadowOffset: { width: 0, height: 0 }, shadowOpacity: 0,
  },
  name: { color: colors.text, fontSize: 14, lineHeight: 18, fontWeight: '600' },
  address: { flexDirection: 'row', alignItems: 'center', gap: 4 },
});
