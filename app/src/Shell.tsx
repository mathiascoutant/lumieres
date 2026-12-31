import { LinearGradient } from 'expo-linear-gradient';
import React, { useEffect, useState } from 'react';
import { ActivityIndicator, Pressable, ScrollView, StyleSheet, Text, View } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';

import { ControlBar } from './ControlBar';
import { PanelWidth, ScreenSize, useLayout, useStageWash } from './lib/layout';
import { Tab, useApp } from './lib/store';
import { LightsPanel } from './panels/LightsPanel';
import { SettingsPanel } from './panels/SettingsPanel';
import { ShowPanel } from './panels/ShowPanel';
import { SoundBoard } from './panels/SoundBoard';
import { StageView } from './stage/StageView';
import { colors, page, radius, space, touch, type } from './theme';
import { Button, Icon } from './ui';

const TABS: { key: Tab; label: string; icon: string }[] = [
  { key: 'show', label: 'Soirée', icon: 'party-popper' },
  { key: 'lights', label: 'Lumières', icon: 'spotlight-beam' },
  { key: 'settings', label: 'Réglages', icon: 'cog' },
];

const GUTTER = space.md;

/**
 * One structure for every screen: where to go on the edge, the controls in the middle,
 * the 3D view beside or above them, and the bar needed at any moment at the bottom.
 */
export function Shell() {
  const [size, setSize] = useState<{ width: number; height: number } | null>(null);
  return (
    <View style={styles.root} onLayout={(e) => {
      const { width, height } = e.nativeEvent.layout;
      setSize({ width, height });
    }}>
      {size ? <ScreenSize.Provider value={size}><Screen /></ScreenSize.Provider> : null}
    </View>
  );
}

function Screen() {
  const { width, height, tablet, rail, beside, soundsAside } = useLayout();
  const insets = useSafeAreaInsets();
  const loaded = useApp((s) => s.loaded);
  const mode = useApp((s) => s.stageMode);
  const set = useApp((s) => s.set);

  const railWidth = rail ? (tablet ? 92 : 76) + insets.left : 0;
  const free = width - railWidth - (rail ? insets.right : 0);
  const asideWidth = beside ? Math.round(Math.min(480, Math.max(280, free * 0.4))) : 0;
  const mainWidth = free - asideWidth;
  const stageHeight = tablet ? Math.round(height * 0.24) : 184;

  if (!loaded) return <View style={styles.root}><Connecting /></View>;

  const stage = <StageCard />;
  const panel = <PanelWidth.Provider value={mainWidth}><ActivePanel /></PanelWidth.Provider>;

  let body: React.ReactNode;
  if (mode === 'full') {
    body = <View style={{ flex: 1, padding: GUTTER }}>{stage}</View>;
  } else if (beside) {
    body = (
      <View style={{ flex: 1, flexDirection: 'row' }}>
        <View style={{ width: mainWidth }}>{panel}</View>
        <View style={{ width: asideWidth, paddingTop: GUTTER, paddingRight: GUTTER }}>
          <View style={soundsAside ? { height: Math.round(asideWidth * 0.68) } : { flex: 1 }}>{stage}</View>
          {soundsAside ? (
            <PanelWidth.Provider value={asideWidth}>
              <ScrollView style={{ flex: 1 }} contentContainerStyle={styles.aside} showsVerticalScrollIndicator={false}><SoundBoard inset={space.sm} /></ScrollView>
            </PanelWidth.Provider>
          ) : null}
        </View>
      </View>
    );
  } else {
    body = (
      <>
        {mode === 'hidden' ? (
          <Pressable accessibilityRole="button" accessibilityLabel="Afficher la vue 3D" onPress={() => set({ stageMode: 'card' })} style={styles.showStage}>
            <Icon name="chevron-down" size={20} />
            <Text style={type.label}>Afficher la vue 3D</Text>
          </Pressable>
        ) : (
          <View style={{ height: stageHeight, paddingHorizontal: GUTTER, paddingTop: tablet ? GUTTER : space.xs }}>{stage}</View>
        )}
        <View style={{ flex: 1 }}>{panel}</View>
      </>
    );
  }

  return (
    <View style={styles.root}>
      <StageWash />
      <View style={{ flex: 1, flexDirection: 'row', paddingTop: insets.top }}>
        {rail ? <Rail width={railWidth} left={insets.left} compact={!tablet} /> : null}
        <View style={{ flex: 1, paddingRight: rail ? insets.right : 0 }}>
          <DisconnectedBanner />
          <View style={{ flex: 1 }}>{body}</View>
          <View style={{ paddingHorizontal: GUTTER, paddingTop: space.sm, paddingBottom: rail ? Math.max(insets.bottom, GUTTER) : space.sm }}>
            <ControlBar width={free - GUTTER * 2} />
          </View>
          {rail ? null : <TabBar bottom={insets.bottom} />}
        </View>
      </View>
      <Toast top={insets.top + space.md} />
    </View>
  );
}

function ActivePanel() {
  const tab = useApp((s) => s.tab);
  switch (tab) {
    case 'show': return <ShowPanel />;
    case 'lights': return <LightsPanel />;
    case 'settings': return <SettingsPanel />;
  }
}

function StageCard() {
  return <View style={styles.stage}><StageView /></View>;
}

/** The light of the stage spilling over the top of the screen. */
function StageWash() {
  const zones = useStageWash();
  const wash = zones.map(([r, g, b]) => `rgba(${Math.round(r)},${Math.round(g)},${Math.round(b)},${(0.34 * Math.max(r, g, b) / 255).toFixed(3)})`);
  return (
    <View pointerEvents="none" style={styles.wash}>
      <LinearGradient colors={wash as [string, string, ...string[]]} start={{ x: 0, y: 0 }} end={{ x: 1, y: 0 }} style={StyleSheet.absoluteFill} />
      <LinearGradient colors={['rgba(8,9,12,0)', colors.bg]} style={StyleSheet.absoluteFill} />
    </View>
  );
}

/** Touching the current tab again comes back to its first page. */
function useTabs() {
  const tab = useApp((s) => s.tab);
  const set = useApp((s) => s.set);
  const go = (key: Tab) => {
    const leaveFull = useApp.getState().stageMode === 'full' ? { stageMode: 'card', tool: 'view' } as const : {};
    if (key !== tab) set({ tab: key, ...leaveFull });
    else set({ showRoute: { name: 'home' }, fixtureRoute: { name: 'list' }, ...leaveFull });
  };
  return { tab, go };
}

function Rail({ width, left, compact }: { width: number; left: number; compact: boolean }) {
  const { tab, go } = useTabs();
  return (
    <View style={[styles.rail, { width, paddingLeft: left }]}>
      {TABS.map((t) => {
        const active = tab === t.key;
        return (
          <Pressable key={t.key} accessibilityRole="tab" accessibilityLabel={t.label} accessibilityState={{ selected: active }} onPress={() => go(t.key)}
            style={({ pressed }) => [styles.railItem, compact && { width: 68, minHeight: 58 }, active && styles.navActive, pressed && { opacity: 0.7 }]}>
            <Icon name={t.icon} size={26} color={active ? colors.text : colors.textMute} />
            <Text numberOfLines={1} style={[styles.navText, active && { color: colors.text }]}>{t.label}</Text>
          </Pressable>
        );
      })}
      <View style={{ flex: 1 }} />
      <DmxStatus compact={compact} />
    </View>
  );
}

function TabBar({ bottom }: { bottom: number }) {
  const { tab, go } = useTabs();
  return (
    <View style={[styles.tabBar, { paddingBottom: Math.max(bottom - space.sm, space.sm) }]}>
      {TABS.map((t) => {
        const active = tab === t.key;
        return (
          <Pressable key={t.key} accessibilityRole="tab" accessibilityLabel={t.label} accessibilityState={{ selected: active }} onPress={() => go(t.key)}
            style={({ pressed }) => [styles.tabItem, pressed && { opacity: 0.7 }]}>
            <Icon name={t.icon} size={25} color={active ? colors.text : colors.textMute} />
            <Text numberOfLines={1} style={[styles.navText, active && { color: colors.text }]}>{t.label}</Text>
          </Pressable>
        );
      })}
    </View>
  );
}

/** Whether the lights can really be reached: worth a permanent place on a show day. */
function DmxStatus({ compact }: { compact: boolean }) {
  const online = useApp((s) => !!s.status?.output.online);
  const set = useApp((s) => s.set);
  return (
    <Pressable accessibilityRole="button" accessibilityLabel={online ? 'Passerelle DMX connectée' : 'Passerelle DMX non détectée, ouvrir les réglages'}
      onPress={() => set({ tab: 'settings' })} style={[styles.dmx, compact && { minHeight: touch }]}>
      <Icon name={online ? 'check-circle' : 'alert-circle'} size={20} color={online ? colors.success : colors.warning} />
      {compact ? null : <Text style={styles.dmxText}>{online ? 'DMX connecté' : 'DMX non détecté'}</Text>}
    </Pressable>
  );
}

function Connecting() {
  const connection = useApp((s) => s.connection);
  const set = useApp((s) => s.set);
  const offline = connection === 'offline';
  return (
    <View style={styles.connecting}>
      {offline ? <Icon name="lan-disconnect" size={40} color={colors.textMute} /> : <ActivityIndicator color={colors.accent} />}
      <Text style={[type.title, { textAlign: 'center' }]}>{offline ? 'Serveur introuvable' : 'Connexion au serveur…'}</Text>
      {offline ? (
        <>
          <Text style={[type.body, { textAlign: 'center', color: colors.textDim, maxWidth: 420 }]}>
            Vérifie que le Mac est allumé, que le serveur tourne et que tu es sur le même Wi-Fi. Nouvel essai automatique.
          </Text>
          <Button label="Changer l'adresse du serveur" onPress={() => set({ loaded: true, tab: 'settings' })} />
        </>
      ) : null}
    </View>
  );
}

function Toast({ top }: { top: number }) {
  const error = useApp((s) => s.error);
  const set = useApp((s) => s.set);
  // Errors reach the user wherever they are, and clear on their own.
  useEffect(() => {
    if (!error) return;
    const t = setTimeout(() => set({ error: null }), 5000);
    return () => clearTimeout(t);
  }, [error]);
  if (!error) return null;
  return (
    <Pressable accessibilityRole="alert" accessibilityLabel={error} onPress={() => set({ error: null })} style={[styles.toast, { top }]}>
      <Icon name="alert-circle" size={20} color={colors.danger} />
      <Text style={[type.label, { color: colors.text, flexShrink: 1 }]}>{error}</Text>
    </Pressable>
  );
}

function DisconnectedBanner() {
  const connection = useApp((s) => s.connection);
  if (connection === 'online') return null;
  return (
    <View accessibilityRole="alert" style={styles.banner}>
      <Icon name="lan-disconnect" size={18} color={colors.onAccent} />
      <Text style={styles.bannerText}>Serveur déconnecté, reconnexion en cours</Text>
    </View>
  );
}

const styles = StyleSheet.create({
  root: { flex: 1, backgroundColor: colors.bg },
  wash: { position: 'absolute', top: 0, left: 0, right: 0, height: 420 },
  stage: { flex: 1, borderRadius: radius.lg, overflow: 'hidden', backgroundColor: '#050608', borderWidth: 1, borderColor: colors.border },
  aside: { paddingHorizontal: space.sm, paddingTop: space.lg, paddingBottom: space.lg },
  showStage: { flexDirection: 'row', alignItems: 'center', justifyContent: 'center', gap: space.xs, minHeight: touch, marginHorizontal: page },
  rail: { alignItems: 'center', gap: space.sm, paddingTop: space.lg, paddingBottom: space.lg },
  railItem: { width: 78, minHeight: 72, borderRadius: radius.lg, alignItems: 'center', justifyContent: 'center', gap: 4 },
  navActive: { backgroundColor: 'rgba(255,255,255,0.13)' },
  navText: { color: colors.textMute, fontSize: 12, fontWeight: '600' },
  tabBar: { flexDirection: 'row', borderTopWidth: StyleSheet.hairlineWidth, borderTopColor: colors.border, paddingTop: space.sm },
  tabItem: { flex: 1, minHeight: 48, alignItems: 'center', justifyContent: 'center', gap: 2 },
  dmx: { width: 78, alignItems: 'center', justifyContent: 'center', gap: 4, minHeight: 60 },
  dmxText: { color: colors.textDim, fontSize: 11, lineHeight: 14, fontWeight: '500', textAlign: 'center' },
  banner: {
    flexDirection: 'row', gap: space.sm, alignItems: 'center', alignSelf: 'center', backgroundColor: colors.warning, borderRadius: radius.pill,
    paddingHorizontal: space.lg, paddingVertical: space.sm, marginTop: space.xs,
  },
  bannerText: { color: colors.onAccent, fontSize: 14, fontWeight: '600' },
  toast: {
    position: 'absolute', alignSelf: 'center', flexDirection: 'row', alignItems: 'center', gap: space.sm, backgroundColor: colors.surface3,
    borderRadius: radius.md, paddingHorizontal: space.lg, paddingVertical: space.md, marginHorizontal: space.lg, maxWidth: 520,
  },
  connecting: { flex: 1, alignItems: 'center', justifyContent: 'center', gap: space.lg, padding: space.xl },
});
