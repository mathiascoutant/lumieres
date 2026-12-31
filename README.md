# Lumières

Pilotage DMX d'une salle des fêtes depuis un iPhone ou un iPad : appareils, contrôle en direct, scènes et rendu 3D de la scène avec la structure BoomTone DJ LT3.

```
iPhone / iPad (Expo Go)  ⇄  serveur Go  ⇄  Art-Net (Wi-Fi)  ⇄  ESP32-S3  ⇄  RS485  ⇄  appareils DMX
                              │
                              └─ MongoDB + copie locale
```

Le serveur calcule l'univers DMX. Le rendu 3D affiche exactement les valeurs envoyées aux appareils.

## Démarrer

Le serveur et le téléphone doivent être sur le même réseau que la carte ESP32.

```bash
cd backend && go run .
```

```bash
cd app && nvm use && npm install && npx expo start
```

Scanne ensuite le QR code avec Expo Go. L'app trouve seule le serveur quand il tourne sur le même ordinateur que `expo start`. Sinon, renseigne son adresse dans Réglages. Node 22.13 ou plus récent est nécessaire.

**Sur un autre Mac :** le serveur démarre avec les appareils, les scènes et la salle de `backend/config/show.json` s'il n'a encore ni appareil ni scène. Pour y mettre la configuration actuelle avant un envoi sur GitHub :

```bash
cp backend/data/show.json backend/config/ && cp backend/data/sounds/* backend/config/sounds/
```

Les sons de `backend/config/sounds/` s'installent aussi au démarrage quand ils manquent. La liaison Spotify et `backend/.env` ne sont pas sur GitHub : relie Spotify depuis l'app. N'allume qu'un seul serveur à la fois, sinon les deux pilotent la même carte.

## Carte ESP32-S3

Carte : Waveshare ESP32-S3-RS485-CAN. Le code est dans `firmware/lumieres_dmx/`.

**Flasher avec PlatformIO :**

```bash
cd firmware && pio run -t upload
```

**Flasher avec l'IDE Arduino :** paquet « esp32 by Espressif » 3.x, carte `ESP32S3 Dev Module`, `USB CDC On Boot` activé, flash 16 Mo.

**Connecter au Wi-Fi :** au premier démarrage, la carte ouvre le réseau `Lumieres-DMX`. Connecte-toi dessus, ouvre `http://192.168.4.1`, puis saisis ton Wi-Fi. Maintenir BOOT 3 secondes au démarrage efface cette configuration.

**Avec le partage de connexion d'un iPhone :** ça marche, car le serveur et la carte se parlent en IPv6 (la carte doit avoir le programme du 28/12/2026 ou plus récent). Active « Maximiser la compatibilité » dans Réglages > Partage de connexion : la carte ne capte que le Wi-Fi 2,4 GHz. Le réseau porte le nom de l'iPhone : choisis-en un sans accent ni apostrophe, mais **jamais « Lumieres »**, que le serveur prend déjà sur le réseau (`lumieres.local`). La carte retente la connexion toutes les 20 secondes, et sa page affiche la raison quand elle échoue.

**Câbler le DMX :**

| Bornier RS485 | XLR DMX |
|---|---|
| A | broche 3 (Data+) |
| B | broche 2 (Data−) |
| GND | broche 1 (masse) |

Si les appareils réagissent de façon incohérente, inverse A et B. Place un bouchon de 120 Ω sur le dernier appareil de la chaîne. Le cavalier 120R de la carte s'active si la carte est en bout de ligne.

Sans signal pendant 5 secondes, la carte passe tous les canaux à 0 : la fumée et le laser ne restent pas allumés si le Wi-Fi tombe.

## Détecter les appareils

Le bouton « Détecter » demande à la ligne DMX quels appareils sont présents, avec le protocole RDM. Pour chaque appareil qui répond, l'app affiche son nom, son adresse et son mode, puis ouvre sa fiche dans les catalogues si elle la trouve.

- Seuls les appareils compatibles RDM répondent. Les autres fonctionnent normalement et s'ajoutent à la main.
- Un splitter DMX classique bloque les réponses : il faut une chaîne directe ou un splitter compatible RDM.
- La détection ne se lance qu'à la demande, car certains appareils lisent mal les paquets RDM et peuvent clignoter pendant la recherche.
- `DMX_GATEWAY_URL` dans `backend/.env` force l'adresse de la carte si elle n'est pas trouvée sur le réseau.

## L'app en trois onglets

- **Soirée :** spectacle automatique, scènes et sons. Un appui lance ou arrête une scène, le crayon permet de la modifier.
- **Lumières :** touche un ou plusieurs appareils, puis choisis leur couleur. « Rendre la main » les laisse au spectacle. « Ajouter » et « Configurer » gèrent les appareils.
- **Réglages :** état des connexions, salle, scène et structure.

La barre du bas (Blackout, Master, Fumée) est toujours visible. La fumée sort tant que le bouton est maintenu, 5 secondes au plus par appui : le serveur la coupe ensuite, même si une tablette reste bloquée. Une machine à fumée lourde a son propre bouton, 1 minute au plus par appui. Sa puissance et sa ventilation se règlent dans Lumières > la machine > Configurer > Fumée. La vue 3D s'agrandit avec le bouton à flèches, pour changer d'angle ou placer les appareils.

## Ajouter un appareil

1. **Scan du code-barres :** le code est cherché dans UPCitemdb, qui donne le nom du produit (100 scans par jour en gratuit). Ce nom est ensuite cherché dans les catalogues DMX. Un code-barres ne contient aucune donnée DMX, et les marques de revendeur sont souvent absentes de ces bases.
2. **Modèle exact :** recherche dans Open Fixture Library et QLC+, soit environ 2 400 appareils.
3. **Mémorisation :** quand un code n'est pas reconnu, le modèle choisi ensuite lui est associé. Les scans suivants trouvent l'appareil directement.
4. **Modèle absent des catalogues :** crée-le à partir du tableau DMX de sa notice.

Une fois ajouté, l'appareil est enregistré dans la base : le catalogue n'est plus nécessaire pour le piloter.

## Installer l'app sur la tablette (TestFlight)

```bash
cd app && nvm use && npx eas-cli build --platform ios --profile production --auto-submit
```

Le numéro de build augmente tout seul. Une fois l'app installée, Expo ne sert plus : seul le serveur doit tourner sur le Mac, sur le même Wi-Fi.

L'app cherche le serveur à l'adresse `http://lumieres.local:8080`, que le Mac annonce lui-même sur le réseau. Si un Wi-Fi bloque cette annonce, tape l'adresse affichée au démarrage du serveur dans Réglages, Connexion.

Une version TestFlight dure 90 jours : refais un build ensuite.

## Musique en cours

L'onglet Soirée montre le morceau joué par Spotify sur le Mac et le temps avant la fin. Rien à configurer.

Pour voir aussi les 2 morceaux suivants, relie ton compte une fois (Spotify Premium obligatoire) :

1. Crée une app sur <https://developer.spotify.com/dashboard>, avec « Web API » coché.
2. Dans « Redirect URIs », mets `http://127.0.0.1:8080/api/spotify/callback`.
3. Dans l'app Lumières, ouvre Réglages, Spotify, colle le « Client ID » et accepte l'accès sur la page qui s'ouvre sur le Mac.

L'accès est en lecture seule et gardé sur le Mac, dans `backend/data/spotify.json`. Spotify demande de le renouveler tous les 6 mois.

## Ce que les lumières écoutent

Le serveur écoute uniquement ce que joue Spotify sur le Mac : ni le micro, ni les autres apps, ni les raccourcis sonores. Il faut macOS 26, et accepter l'enregistrement de l'audio du système si le Mac le demande.

BlackHole et la sortie multiple ne servent plus : choisis directement ton enceinte dans Réglages > Son, et les touches de volume du Mac marchent. Changer de sortie ou de volume sur le Mac ne gêne pas les lumières. Le micro reste disponible dans les réglages du spectacle auto, si tu le choisis.

## Calage sur les drops et les refrains

- **Première écoute d'un morceau :** le serveur repère le retour de la basse en 3 centièmes de seconde environ. Les paroles datées, quand elles existent, annoncent la suite.
- **Écoutes suivantes :** le morceau est retenu dans `backend/data/tracks/` (son empreinte, pas sa musique). Il est reconnu après 5 secondes environ, et ses drops et refrains sont joués à leur moment exact, avec le noir juste avant le drop. Seule la partie déjà entendue est connue, à partir de 40 secondes d'écoute. Pour tout oublier, vide ce dossier.
- **Retard des enceintes :** les lumières attendent le son d'après le retard que le Mac connaît (environ 80 ms en Bluetooth). Si l'enceinte ajoute le sien, corrige-le avec « Synchronisation », dans les réglages du spectacle auto.
- **Raccourcis sonores :** la baisse et la remontée de Spotify ne sont pas prises pour un drop.

## Raccourcis sonores

Les « Sons », dans l'onglet Soirée, jouent tes propres MP3 sur le Mac, par la même sortie que Spotify. Sur iPad en paysage, ils restent affichés dans tous les onglets.

- **Ajouter un son :** touche « + », puis choisis le MP3 dans Fichiers, le texte affiché dessous, puis une icône fournie ou ta propre image. M4A, WAV, AIFF et FLAC marchent aussi.
- **Jouer :** un appui lance le son, un deuxième le relance du début. « Couper », en haut, l'arrête. Un autre son remplace celui qui joue.
- **Spotify :** la musique baisse en une demi-seconde jusqu'à 15 %, le son joue, puis elle remonte en 4 secondes. Elle ne se coupe jamais. Apple Music marche aussi. Ces durées sont en haut de `backend/internal/soundboard/music.go`.
- **Fichiers :** ils sont rangés dans `backend/data/sounds/` sur le Mac, pas dans MongoDB. Pour changer de Mac, copie ce dossier.

Pour vérifier l'effet sur Spotify, lance un morceau puis :

```bash
cd backend && SPOTIFY_LIVE=1 go test -run Live -v ./internal/soundboard
```

## Sans internet

Le serveur garde une copie locale dans `backend/data/`. Si MongoDB est injoignable, le spectacle se charge et tourne quand même. Les modifications sont écrites dans MongoDB au retour de la connexion. Seule la recherche de nouveaux appareils demande internet.

## Tests

```bash
cd backend && go test ./...
```

```bash
cd app && npx tsc --noEmit
```

```bash
cd firmware && c++ -std=c++17 -I lumieres_dmx test/rdm_test.cpp -o /tmp/rdm_test && /tmp/rdm_test
```
