import * as DocumentPicker from 'expo-document-picker';
import * as ImagePicker from 'expo-image-picker';
import React, { useEffect, useState } from 'react';
import { Alert, Pressable, StyleSheet, Text, View } from 'react-native';

import { api, PickedFile, SoundDraft, soundImageUrl } from '../lib/api';
import { useApp } from '../lib/store';
import { colors, radius, sceneColors, space, touch, type } from '../theme';
import { Button, Field, Icon, IconButton, Notice, Page, PageHeader, Section, Slider } from '../ui';
import { SoundIcon } from './SoundBoard';

const ICONS = [
  'bullhorn', 'bugle', 'party-popper', 'hand-clap', 'music-note', 'microphone', 'bell-ring', 'alarm-light', 'whistle',
  'cake-variant', 'glass-cocktail', 'silverware-fork-knife', 'ring', 'heart', 'gift', 'crown', 'trophy', 'star',
  'emoticon-lol', 'emoticon-happy', 'ghost', 'skull', 'bomb', 'weather-lightning', 'rocket-launch', 'firework',
  'timer-sand', 'dance-ballroom', 'human-female-dance', 'police-badge', 'airplane', 'car', 'cow', 'dog', 'cat',
];

const duration = (ms: number) => {
  const s = Math.max(1, Math.round(ms / 1000));
  return s >= 60 ? `${Math.floor(s / 60)} min ${s % 60} s` : `${s} s`;
};

/** Adds a sound, or changes one. */
export function SoundEditor({ id, onClose }: { id: string | null; onClose: () => void }) {
  const sound = useApp((s) => s.sounds.find((x) => x.id === id) ?? null);
  const count = useApp((s) => s.sounds.length);
  const [draft, setDraft] = useState<SoundDraft>(() => sound ?? {
    name: '', icon: ICONS[0], image: '', color: sceneColors[count % sceneColors.length], volume: 1, fileName: '',
  });
  const [audio, setAudio] = useState<PickedFile>();
  const [image, setImage] = useState<PickedFile>();
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);
  useEffect(() => {
    if (id && !sound) onClose(); // deleted, possibly from another device
  }, [id, !sound]);
  const change = (patch: Partial<SoundDraft>) => setDraft((d) => ({ ...d, ...patch }));

  const attempt = async (action: () => Promise<void>) => {
    setError(null);
    try {
      await action();
    } catch (e: any) {
      setError(e.message);
    }
  };

  const pickAudio = () => attempt(async () => {
    const res = await DocumentPicker.getDocumentAsync({ type: 'audio/*', copyToCacheDirectory: true });
    if (res.canceled) return;
    const { uri, file } = res.assets[0];
    const name = res.assets[0].name.normalize('NFC'); // file names come with split accents
    setAudio({ uri, name, file });
    // The file name is a fair first guess for the text under the icon.
    setDraft((d) => ({ ...d, fileName: name, name: d.name || name.replace(/\.[^.]+$/, '') }));
  });

  const pickImage = () => attempt(async () => {
    const res = await ImagePicker.launchImageLibraryAsync({
      mediaTypes: ['images'], allowsEditing: true, aspect: [1, 1], quality: 0.7,
      // By default the iPad opens it in a corner of the screen.
      presentationStyle: ImagePicker.UIImagePickerPresentationStyle.FORM_SHEET,
    });
    if (res.canceled) return;
    const { uri, fileName, file } = res.assets[0];
    setImage({ uri, name: file?.name ?? fileName ?? 'icone.jpg', file });
  });

  const removeImage = () => {
    setImage(undefined);
    change({ image: '' });
  };

  const save = () => attempt(async () => {
    setSaving(true);
    try {
      useApp.getState().localSound(await api.saveSound(sound?.id ?? null, draft, audio, image));
      onClose();
    } finally {
      setSaving(false);
    }
  });

  const remove = () => sound && Alert.alert('Supprimer ce son ?', sound.name, [
    { text: 'Annuler', style: 'cancel' },
    { text: 'Supprimer', style: 'destructive', onPress: () => attempt(async () => { await api.deleteSound(sound.id); onClose(); }) },
  ]);

  const shownImage = image?.uri ?? (sound && draft.image ? soundImageUrl(sound) : '');
  const ready = !!draft.name.trim() && !!(audio || sound);

  return (
    <Page form>
      <PageHeader title={sound ? sound.name : 'Nouveau son'} backLabel="Retour aux sons" onBack={onClose} />

      <Section title="Fichier audio">
        <Pressable accessibilityRole="button" accessibilityLabel="Choisir le fichier audio" onPress={pickAudio}
          style={({ pressed }) => [styles.file, pressed && { opacity: 0.72 }]}>
          <Icon name="file-music-outline" size={24} color={colors.text} />
          <View style={{ flex: 1 }}>
            <Text numberOfLines={1} style={type.body}>{draft.fileName || 'Choisir un MP3'}</Text>
            <Text style={type.caption}>
              {audio ? 'Prêt à envoyer' : sound ? `${duration(sound.durationMs)} · touche pour le remplacer` : 'Depuis l\'app Fichiers'}
            </Text>
          </View>
        </Pressable>
      </Section>

      <Field label="Texte sous l'icône" value={draft.name} onChangeText={(name) => change({ name })} placeholder="ex. Entrée des mariés" clear />

      <Section title="Icône">
        <View style={styles.iconRow}>
          <View style={styles.preview}><SoundIcon icon={draft.icon} color={draft.color} image={shownImage} size={34} /></View>
          <Button style={{ flex: 1 }} compact icon="image-plus" label={shownImage ? 'Changer l\'image' : 'Mettre mon image'} onPress={pickImage} />
          {shownImage ? <IconButton icon="close" label="Retirer mon image" onPress={removeImage} /> : null}
        </View>
        {shownImage ? null : (
          <>
            <View style={styles.choices}>
              {ICONS.map((icon) => (
                <Pressable key={icon} accessibilityRole="button" accessibilityLabel={`Icône ${icon}`} accessibilityState={{ selected: draft.icon === icon }}
                  onPress={() => change({ icon })} style={[styles.choice, draft.icon === icon && { backgroundColor: colors.accent }]}>
                  <Icon name={icon} size={24} color={draft.icon === icon ? colors.onAccent : colors.text} />
                </Pressable>
              ))}
            </View>
            <View style={styles.choices}>
              {sceneColors.map((color) => (
                <Pressable key={color} accessibilityRole="button" accessibilityLabel={`Couleur ${color}`} accessibilityState={{ selected: draft.color === color }}
                  onPress={() => change({ color })} style={styles.colorHit}>
                  <View style={[styles.color, { backgroundColor: color }, draft.color === color && styles.colorOn]} />
                </Pressable>
              ))}
            </View>
          </>
        )}
      </Section>

      <Slider label="Volume du son" value={draft.volume} min={0.05} max={1} step={0.05} onChange={(volume) => change({ volume })}
        format={(v) => `${Math.round(v * 100)} %`} />

      {error ? <Notice tone="danger">{error}</Notice> : null}
      <Button kind="primary" icon="check" label="Enregistrer" disabled={!ready} loading={saving} onPress={save} />
      {sound ? <Button kind="danger" icon="trash-can-outline" label="Supprimer le son" onPress={remove} /> : null}
    </Page>
  );
}

const styles = StyleSheet.create({
  file: { flexDirection: 'row', alignItems: 'center', gap: space.md, minHeight: 68, paddingHorizontal: space.lg, borderRadius: radius.md, backgroundColor: colors.surface },
  iconRow: { flexDirection: 'row', alignItems: 'center', gap: space.md },
  preview: { width: 72, height: 72, borderRadius: radius.md, overflow: 'hidden' },
  choices: { flexDirection: 'row', flexWrap: 'wrap', gap: space.sm },
  choice: { width: 48, height: 48, borderRadius: radius.sm, alignItems: 'center', justifyContent: 'center', backgroundColor: colors.surface },
  colorHit: { width: touch, height: touch, alignItems: 'center', justifyContent: 'center' },
  color: { width: 34, height: 34, borderRadius: 17 },
  colorOn: { borderWidth: 3, borderColor: colors.text },
});
