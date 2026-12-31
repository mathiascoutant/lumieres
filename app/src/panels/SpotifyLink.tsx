import React, { useState } from 'react';
import { Linking, Text, View } from 'react-native';

import { api } from '../lib/api';
import { useApp } from '../lib/store';
import { colors, space, type } from '../theme';
import { Button, Card, Field, Icon, Notice, Page, PageHeader } from '../ui';

const DASHBOARD = 'https://developer.spotify.com/dashboard';

/** Links the Spotify account: only the account knows what plays next. */
export function SpotifyLink({ onClose }: { onClose: () => void }) {
  const spotify = useApp((s) => s.status?.spotify);
  const [clientId, setClientId] = useState<string | null>(null);
  const [waiting, setWaiting] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const id = clientId ?? spotify?.clientId ?? '';

  const link = () => {
    setError(null);
    api.linkSpotify(id).then(() => setWaiting(true)).catch((e) => setError(e.message));
  };
  const unlink = () => {
    setWaiting(false);
    api.unlinkSpotify().catch((e) => setError(e.message));
  };

  if (spotify?.linked) {
    return (
      <Page form>
        <PageHeader title="Spotify" onBack={onClose} />
        <Card>
          <View style={{ flexDirection: 'row', alignItems: 'center', gap: space.md }}>
            <Icon name="check-circle" size={26} color={colors.success} />
            <View style={{ flex: 1 }}>
              <Text style={type.strong}>Ton compte est relié</Text>
              <Text style={type.caption}>Les 2 morceaux suivants s'affichent sous la musique en cours. Spotify demande de le relier à nouveau tous les 6 mois.</Text>
            </View>
          </View>
        </Card>
        {error || spotify.error ? <Notice tone="warning">{error || spotify.error}</Notice> : null}
        <Button icon="link-off" label="Délier le compte" onPress={unlink} />
      </Page>
    );
  }

  return (
    <Page form>
      <PageHeader title="Relier Spotify" onBack={onClose} />
      <Text style={[type.body, { color: colors.textDim }]}>À faire une seule fois, de préférence sur le Mac. Il faut un abonnement Spotify Premium.</Text>
      {error || spotify?.error ? <Notice tone="danger">{error || spotify?.error}</Notice> : null}

      <Step n={1} title="Crée une app sur le site de Spotify">
        <Text style={type.caption}>Connecte-toi avec ton compte, touche « Create app », donne-lui un nom et coche « Web API ».</Text>
        <Button compact icon="open-in-new" label="Ouvrir le site de Spotify" onPress={() => { Linking.openURL(DASHBOARD).catch(() => setError(`Ouvre ${DASHBOARD} dans un navigateur.`)); }} />
      </Step>
      <Step n={2} title="Dans « Redirect URIs », colle cette adresse">
        <Text selectable style={[type.body, { fontWeight: '600' }]}>{spotify?.redirectUrl ?? ''}</Text>
      </Step>
      <Step n={3} title="Copie ici le « Client ID » de l'app">
        <Field label="Client ID" value={id} onChangeText={setClientId} placeholder="32 caractères" />
        <Button kind="primary" icon="link-variant" label="Relier mon compte" disabled={!id.trim()} onPress={link} />
        {waiting ? <Notice>La page de Spotify vient de s'ouvrir sur le Mac : accepte l'accès là-bas.</Notice> : null}
      </Step>
    </Page>
  );
}

function Step({ n, title, children }: { n: number; title: string; children: React.ReactNode }) {
  return (
    <Card>
      <Text style={type.strong}>{n}. {title}</Text>
      {children}
    </Card>
  );
}
