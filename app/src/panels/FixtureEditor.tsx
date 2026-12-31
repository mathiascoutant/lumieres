import React, { useEffect, useRef, useState } from 'react';
import { Alert, Text, View } from 'react-native';

import { api } from '../lib/api';
import { capabilities, categoryLabels, nextFreeAddress, overlapping } from '../lib/dmx';
import { sendLive, useApp } from '../lib/store';
import { defaultAim, hallEdges, trussBars } from '../stage/geometry';
import { space, type } from '../theme';
import { Fixture, FogSettings, Mount } from '../types';
import { Button, Card, Disclosure, Field, Notice, Page, PageHeader, Section, Segmented, Slider, Stepper, ToggleRow } from '../ui';
import { ChannelListEditor } from './ChannelListEditor';
import { FogButton } from './FogButton';

const MOUNTS: { value: Mount; label: string }[] = [
  { value: 'tbar-left', label: 'T gauche' },
  { value: 'truss', label: 'Barre LT3' },
  { value: 'tbar-right', label: 'T droit' },
  { value: 'floor', label: 'Sol' },
];

export function FixtureEditor({ id, onClose }: { id: string; onClose: () => void }) {
  const fixture = useApp((s) => s.fixtures.find((f) => f.id === id));
  const fixtures = useApp((s) => s.fixtures);
  const stage = useApp((s) => s.stage);
  const localFixture = useApp((s) => s.localFixture);
  const [error, setError] = useState<string | null>(null);
  const saveTimer = useRef<ReturnType<typeof setTimeout> | null>(null);

  useEffect(() => {
    if (!fixture) onClose(); // deleted, possibly from another device
  }, [!fixture]);
  useEffect(() => () => { if (saveTimer.current) clearTimeout(saveTimer.current); }, []);

  if (!fixture || !stage) return null;

  /** Applied at once in the 3D view, written shortly after the last change. */
  const change = (next: Fixture) => {
    localFixture(next);
    if (saveTimer.current) clearTimeout(saveTimer.current);
    saveTimer.current = setTimeout(() => {
      api.updateFixture(next).then(() => setError(null)).catch((e) => setError(e.message));
    }, 350);
  };
  const place = (p: Partial<Fixture['placement']>) => change({ ...fixture, placement: { ...fixture.placement, ...p } });

  const setMount = (mount: Mount) => {
    const bar = trussBars(stage).find((b) => b.mount === mount);
    const wasFloor = fixture.placement.mount === 'floor';
    const aim = wasFloor !== (mount === 'floor') ? defaultAim(mount, fixture.category) : {};
    if (bar) place({ mount, x: (bar.xMin + bar.xMax) / 2, z: bar.z, ...aim });
    else place({ mount, x: stage.truss.x, z: stage.truss.z + 0.8, ...aim });
  };

  const remove = () => Alert.alert('Supprimer cet appareil ?', `${fixture.name} sera aussi retiré de toutes les scènes.`, [
    { text: 'Annuler', style: 'cancel' },
    {
      text: 'Supprimer', style: 'destructive',
      onPress: () => api.deleteFixture(id).then(onClose).catch((e) => setError(e.message)),
    },
  ]);

  const p = fixture.placement;
  const bar = trussBars(stage).find((b) => b.mount === p.mount);
  const clash = overlapping(fixtures, fixture.address, fixture.channels.length, id);
  const caps = capabilities(fixture.channels);
  const hasFog = fixture.channels.some((c) => c.type === 'fog');
  const hasFan = fixture.channels.some((c) => c.type === 'fan');
  const fog: FogSettings = fixture.fog ?? { heavy: false, output: 100, fan: 100 };
  const setFog = (f: Partial<FogSettings>) => change({ ...fixture, fog: { ...fog, ...f } });

  const placeInView = () => useApp.getState().set({ stageMode: 'full', tool: 'place' });
  return (
    <Page form>
      <PageHeader title={fixture.name} backLabel="Retour aux lumières" onBack={onClose} />
      {error ? <Notice tone="danger">{error}</Notice> : null}

      <Card>
        <Field label="Nom" value={fixture.name} onChangeText={(name) => change({ ...fixture, name })} />
        <Stepper label="Adresse DMX" value={fixture.address} min={1} max={513 - fixture.channels.length}
          onChange={(address) => change({ ...fixture, address })} helper={`Utilise ${fixture.channels.length} canaux. La même adresse doit être réglée sur l'appareil.`} />
        {clash.length > 0 ? (
          <View style={{ gap: space.sm }}>
            <Notice tone="warning">Canaux partagés avec {clash.map((f) => f.name).join(', ')}.</Notice>
            <Button compact label="Prendre la prochaine adresse libre" onPress={() => change({ ...fixture, address: nextFreeAddress(fixtures, fixture.channels.length, id) })} />
          </View>
        ) : null}
        <Text style={type.caption}>
          {categoryLabels[fixture.category]}{fixture.model && fixture.model !== fixture.name ? ` · ${fixture.model}` : ''}{fixture.mode ? ` · ${fixture.mode}` : ''}{caps.length ? ` · ${caps.join(', ')}` : ''}
        </Text>
      </Card>

      {hasFog ? (
        <Section title="Fumée">
          <Slider label="Puissance de la fumée" value={fog.output} min={5} max={100} step={5} format={(v) => `${Math.round(v)} %`} onChange={(output) => setFog({ output })} />
          {hasFan ? (
            <Slider label="Ventilation" value={fog.fan} min={0} max={100} step={5} format={(v) => `${Math.round(v)} %`} onChange={(fan) => setFog({ fan })} />
          ) : null}
          <ToggleRow label="Fumée lourde" helper="Un bouton à part dans la barre du bas, à maintenir jusqu'à 1 minute." value={fog.heavy} onChange={(heavy) => setFog({ heavy })} />
          <FogButton heavy={fog.heavy} onChange={(values) => sendLive([id], values)} />
        </Section>
      ) : null}

      <Section title="Emplacement">
        <Segmented options={MOUNTS} value={p.mount} onChange={setMount} />
        {bar ? (
          <Slider label="Position sur la barre" value={p.x} min={bar.xMin} max={bar.xMax} step={0.05} format={(v) => `${v.toFixed(2).replace('.', ',')} m`} onChange={(x) => place({ x })} />
        ) : (
          <>
            <Slider label="Gauche / droite" value={p.x} min={hallEdges(stage).left + 0.3} max={hallEdges(stage).right - 0.3} step={0.05} format={(v) => `${v.toFixed(2).replace('.', ',')} m`} onChange={(x) => place({ x })} />
            <Slider label="Profondeur" value={p.z} min={0.3} max={stage.roomLength - 0.3} step={0.05} format={(v) => `${v.toFixed(2).replace('.', ',')} m`} onChange={(z) => place({ z })} />
          </>
        )}
        <Button compact icon="cursor-move" label="Placer au doigt dans la vue 3D" onPress={placeInView} />
      </Section>

      <Section title="Orientation">
        <Slider label="Inclinaison" value={p.tilt} min={0} max={180} format={(v) => `${Math.round(v)}°`} onChange={(tilt) => place({ tilt })} />
        <Slider label="Rotation" value={p.pan} min={-180} max={180} format={(v) => `${Math.round(v)}°`} onChange={(pan) => place({ pan })} />
        {fixture.category !== 'fog' && fixture.category !== 'laser' ? (
          <Slider label="Ouverture du faisceau" value={fixture.beamAngle} min={4} max={120} format={(v) => `${Math.round(v)}°`} onChange={(beamAngle) => change({ ...fixture, beamAngle })} />
        ) : null}
      </Section>

      <Disclosure icon="format-list-numbered" title="Canaux DMX" summary={`${fixture.channels.length} canaux, pour les experts`}>
        <ChannelListEditor channels={fixture.channels} onChange={(channels) => { if (channels.length) change({ ...fixture, channels }); }} />
      </Disclosure>

      <Button kind="danger" icon="trash-can-outline" label="Supprimer l'appareil" onPress={remove} />
    </Page>
  );
}
