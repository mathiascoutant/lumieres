import React, { useContext, useEffect, useState } from 'react';
import { StyleSheet, Text, View } from 'react-native';

import { api } from '../lib/api';
import { PanelWidth } from '../lib/layout';
import { control, useApp } from '../lib/store';
import { colors, radius, space, type } from '../theme';
import { Ambiance, Music, MusicSection, MusicSource, ShowStyle } from '../types';
import { Button, Card, Chip, Icon, IconButton, Notice, Page, PageHeader, Section, Segmented, Slider, ToggleRow } from '../ui';

const sectionLabels: Record<MusicSection, string> = { calme: 'Calme', groove: 'Groove', montee: 'Montée', drop: 'Drop' };
const sectionTint: Record<MusicSection, string> = { calme: '#7FA4FF', groove: '#34D45E', montee: '#FFC53D', drop: '#FF6BDD' };

function MusicMeter({ music }: { music: Music }) {
  const section = music.section || 'calme';
  const tint = sectionTint[section];
  return (
    <View style={{ gap: space.sm }}>
      <View style={styles.meter}>
        <View style={[styles.meterFill, { width: `${Math.round(music.level * 100)}%`, backgroundColor: tint }]} />
      </View>
      <View style={styles.line}>
        <Text style={[type.strong, { color: tint }]}>{sectionLabels[section]}</Text>
        <Text style={[type.label, { fontVariant: ['tabular-nums'] }]}>{music.bpm ? `${Math.round(music.bpm)} BPM` : 'Tempo en cours…'}</Text>
      </View>
    </View>
  );
}

const fromLabels: Record<string, string> = {
  morceau: "d'après le morceau",
  oreille: "deviné à l'oreille",
  choisi: 'choisi par toi',
  '': 'en attente de musique',
};

/** The automatic show: the server composes the lights from the style of the track
 * playing in Spotify, its tempo and its drops. */
export function AutoShowCard() {
  const on = useApp((s) => !!s.status?.autoShow);
  const auto = useApp((s) => s.status?.auto);
  const music = useApp((s) => s.status?.music);
  const source = useApp((s) => s.musicSource);
  const open = useApp((s) => s.openShow);
  const wide = useContext(PanelWidth) >= 560;
  const settings = () => open({ name: 'auto' });

  if (!on) {
    const start = <Button kind="primary" icon="play" label="Démarrer" onPress={() => control.autoShow(true, source)} />;
    return (
      <View style={styles.hero}>
        <View style={styles.heroHead}>
          <View style={styles.heroIcon}><Icon name="auto-fix" size={26} color={colors.text} /></View>
          <View style={{ flex: 1 }}>
            <Text style={type.title}>Spectacle auto</Text>
            <Text style={[type.label, { marginTop: 2 }]}>Suit ta musique tout seul</Text>
          </View>
          <IconButton icon="tune-variant" label="Régler le spectacle auto" onPress={settings} />
          {wide ? start : null}
        </View>
        {wide ? null : start}
      </View>
    );
  }

  const track = auto?.track;
  return (
    <View style={styles.hero}>
      <View style={styles.heroHead}>
        <View style={{ flex: 1 }}>
          <Text style={type.title}>Spectacle auto</Text>
          <Text numberOfLines={1} style={[type.label, { marginTop: 2 }]}>{track ? 'En cours, sur ta musique' : "Aucun morceau lu dans Spotify, j'écoute le son."}</Text>
        </View>
        <IconButton icon="tune-variant" label="Régler le spectacle auto" onPress={settings} style={{ backgroundColor: colors.surface2 }} />
      </View>
      {music?.error ? <Notice tone="warning">{music.error}</Notice> : null}
      {music && !music.error && music.listening ? <MusicMeter music={music} /> : null}
      <View style={styles.facts}>
        <Fact icon="music" text={`${auto?.styleName || 'Style'}, ${fromLabels[auto?.from ?? '']}`} />
        {auto?.next?.label ? <Fact icon="timer-sand" text={`${auto.next.label} dans ${Math.max(0, Math.round(auto.next.in))} s`} /> : null}
      </View>
      <Button icon="stop" label="Arrêter le spectacle" onPress={() => control.autoShow(false, source)} />
    </View>
  );
}

function Fact({ icon, text }: { icon: string; text: string }) {
  return (
    <View style={styles.fact}>
      <Icon name={icon} size={18} />
      <Text style={[type.label, { flexShrink: 1 }]}>{text}</Text>
    </View>
  );
}

/** What can be tuned in the automatic show. It keeps running meanwhile. */
export function AutoShowPage({ onClose }: { onClose: () => void }) {
  const auto = useApp((s) => s.status?.auto);
  const music = useApp((s) => s.status?.music);
  const on = useApp((s) => !!s.status?.autoShow);
  const catalog = useApp((s) => s.showCatalog);
  const lead = useApp((s) => s.settings.leadMs);
  const [picked, setPicked] = useState('');
  const forced = auto?.forced ?? picked;
  const shown = catalog?.styles.find((st) => st.id === (forced || auto?.style));
  const choose = (id: string) => {
    setPicked(id);
    control.autoStyle(id);
  };
  const genres = [...new Set(auto?.track?.genres ?? [])].join(', ');

  return (
    <Page form>
      <PageHeader title="Spectacle auto" onBack={onClose} />
      {catalog ? (
        <Section title="Style de musique">
          <View style={styles.chips}>
            <Chip label="Automatique" icon="auto-fix" active={!forced} onPress={() => choose('')} />
            {catalog.styles.map((st) => <Chip key={st.id} label={st.name} active={forced === st.id} onPress={() => choose(st.id)} />)}
          </View>
          {genres ? <Text style={type.caption}>Genre du morceau : {genres}</Text> : null}
        </Section>
      ) : null}

      <Section title={shown ? `Ambiance ${shown.name}` : 'Ambiance'}>
        {shown ? <AmbianceEditor key={shown.id} style={shown} />
          : <Text style={[type.body, { color: colors.textDim }]}>Choisis un style, ou démarre le spectacle, pour régler ses couleurs et son intensité.</Text>}
      </Section>

      <Section title="Écoute de la musique">
        <SourcePicker onChange={(s) => { if (on) control.autoShow(true, s); }} />
        {music?.device ? <Text style={type.caption}>Entendu par : {music.device}</Text> : null}
        {on && auto?.learned ? <Text style={type.caption}>Morceau déjà entendu : ses drops sont connus d’avance.</Text> : null}
      </Section>

      <Section title="Synchronisation">
        <LeadSlider lead={auto?.leadMs ?? lead ?? 30} />
      </Section>
    </Page>
  );
}

function SourcePicker({ onChange }: { onChange: (s: MusicSource) => void }) {
  const source = useApp((s) => s.musicSource);
  const set = useApp((s) => s.set);
  return (
    <Segmented<MusicSource> value={source} onChange={(s) => { set({ musicSource: s }); onChange(s); }} options={[
      { value: 'spotify', label: 'Spotify', icon: 'spotify' },
      { value: 'micro', label: 'Micro', icon: 'microphone' },
    ]} />
  );
}

/** Shifts the lights against the sound, for speakers that play late (Bluetooth). */
function LeadSlider({ lead }: { lead: number }) {
  const settings = useApp((s) => s.settings);
  const [value, setValue] = useState(lead);
  useEffect(() => setValue(lead), [lead]);
  const save = (ms?: number) => { // nothing: the Mac works it out from its speakers
    const updated = { ...settings, leadMs: ms === undefined ? undefined : Math.round(ms) };
    useApp.setState({ settings: updated });
    api.saveSettings(updated).catch((e) => useApp.setState({ error: e.message }));
  };
  return (
    <Card>
      <Slider label="Avance des lumières" value={value} min={-300} max={300} step={10}
        format={(v) => `${v > 0 ? '+' : ''}${Math.round(v)} ms`}
        onChange={setValue} onEnd={save} />
      <Text style={type.caption}>
        {settings.leadMs === undefined
          ? 'Réglage automatique, selon les enceintes du Mac. Si les flashs arrivent encore après la basse, avance-les ; s’ils arrivent avant, recule-les.'
          : 'Réglé à la main.'}
      </Text>
      {settings.leadMs === undefined ? null : <Chip label="Revenir à l’automatique" icon="auto-fix" active={false} onPress={() => save()} />}
    </Card>
  );
}

/** Retouches the look of one style: colours, intensity, strobe, laser and speed. */
function AmbianceEditor({ style }: { style: ShowStyle }) {
  const settings = useApp((s) => s.settings);
  const catalog = useApp((s) => s.showCatalog);
  const saved = settings.ambiances?.[style.id];
  const [amb, setAmb] = useState<Ambiance>(saved ?? style.defaults);
  useEffect(() => setAmb(settings.ambiances?.[style.id] ?? style.defaults), [style.id]); // eslint-disable-line react-hooks/exhaustive-deps

  const save = (next: Ambiance | null) => {
    const ambiances = { ...settings.ambiances };
    if (next) ambiances[style.id] = next;
    else delete ambiances[style.id];
    const updated = { ...settings, ambiances };
    useApp.setState({ settings: updated });
    api.saveSettings(updated).catch((e) => useApp.setState({ error: e.message }));
  };
  const change = (patch: Partial<Ambiance>, persist = false) => {
    const next = { ...amb, ...patch };
    setAmb(next);
    if (persist) save(next);
  };
  const toggleColor = (id: string) => {
    const has = amb.colors.includes(id);
    if (has && amb.colors.length === 1) return; // at least one colour
    change({ colors: has ? amb.colors.filter((c) => c !== id) : [...amb.colors, id] }, true);
  };
  const percent = (v: number) => `${Math.round(v * 100)} %`;

  return (
    <Card>
      <View style={styles.chips}>
        {catalog?.colors.map((c) => (
          <Chip key={c.id} label={c.name} dot={c.hex} active={amb.colors.includes(c.id)} onPress={() => toggleColor(c.id)} />
        ))}
      </View>
      <Slider label="Intensité" value={amb.intensity} min={0.1} max={1} step={0.05} format={percent}
        onChange={(v) => change({ intensity: v })} onEnd={(v) => change({ intensity: v }, true)} />
      <Slider label="Stroboscope" value={amb.strobe} min={0} max={1} step={0.05} format={(v) => (v === 0 ? 'Jamais' : percent(v))}
        onChange={(v) => change({ strobe: v })} onEnd={(v) => change({ strobe: v }, true)} />
      <Slider label="Laser" value={amb.laser} min={0} max={1} step={0.05} format={(v) => (v === 0 ? 'Éteint' : percent(v))}
        onChange={(v) => change({ laser: v })} onEnd={(v) => change({ laser: v }, true)} />
      <ToggleRow label="Noir avant les gros drops"
        helper="Tout s'éteint une demi-seconde, puis tout s'allume sur le drop. Seulement quand le drop est sûr."
        value={amb.dropBlackout ?? style.defaults.dropBlackout ?? false}
        onChange={(v) => change({ dropBlackout: v }, true)} />
      <Slider label="Vitesse des changements" value={amb.speed} min={0.5} max={2} step={0.1} format={(v) => `× ${v.toFixed(1).replace('.', ',')}`}
        onChange={(v) => change({ speed: v })} onEnd={(v) => change({ speed: v }, true)} />
      {saved ? (
        <Button icon="restore" label="Revenir aux réglages d'origine" onPress={() => { setAmb(style.defaults); save(null); }} />
      ) : null}
    </Card>
  );
}

/** Hands the running scene over to the music heard by the Mac. */
export function FollowMusic() {
  const follow = useApp((s) => !!s.status?.followMusic);
  const autoOn = useApp((s) => !!s.status?.autoShow);
  const music = useApp((s) => s.status?.music);
  const playing = useApp((s) => !!s.status?.playback);
  const source = useApp((s) => s.musicSource);
  if (autoOn) return null; // the automatic show already listens
  return (
    <Card style={{ paddingVertical: space.md }}>
      <ToggleRow label="Suivre la musique" value={follow} onChange={(on) => control.followMusic(on, source)}
        helper={follow && !playing ? "Lance une scène pour qu'elle suive la musique." : 'La scène lancée se cale sur le tempo et les drops.'} />
      {follow && music?.error ? <Notice tone="warning">{music.error}</Notice> : null}
      {follow && music && !music.error ? <MusicMeter music={music} /> : null}
    </Card>
  );
}

const styles = StyleSheet.create({
  hero: { backgroundColor: 'rgba(24,26,32,0.86)', borderRadius: radius.xl, borderWidth: 1, borderColor: colors.border, padding: space.xl, gap: space.lg },
  heroHead: { flexDirection: 'row', alignItems: 'center', gap: space.md },
  heroIcon: { width: 52, height: 52, borderRadius: radius.md, alignItems: 'center', justifyContent: 'center', backgroundColor: colors.surface3 },
  line: { flexDirection: 'row', alignItems: 'center', justifyContent: 'space-between' },
  meter: { height: 10, borderRadius: 5, backgroundColor: colors.surface3, overflow: 'hidden' },
  meterFill: { height: '100%', borderRadius: 5 },
  facts: { flexDirection: 'row', flexWrap: 'wrap', columnGap: space.xl, rowGap: space.xs },
  fact: { flexDirection: 'row', alignItems: 'center', gap: space.sm, minHeight: 24 },
  chips: { flexDirection: 'row', flexWrap: 'wrap', gap: space.sm },
});
