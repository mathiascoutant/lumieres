export type ChannelType =
  | 'dimmer' | 'red' | 'green' | 'blue' | 'white' | 'amber' | 'uv' | 'strobe' | 'pan' | 'tilt'
  | 'speed' | 'fog' | 'fan' | 'pattern' | 'color' | 'mode' | 'generic';

export type Category = 'par' | 'bar' | 'wash' | 'moving' | 'strobe' | 'fog' | 'laser' | 'other';
export type Mount = 'truss' | 'tbar-left' | 'tbar-right' | 'floor';

export interface ChannelRange {
  from: number;
  to: number;
  label: string;
  kind?: 'open' | 'closed' | 'strobe';
}

export interface Channel {
  key: string;
  type: ChannelType;
  label: string;
  default: number;
  ranges?: ChannelRange[];
}

export interface Placement {
  mount: Mount;
  x: number;
  z: number;
  tilt: number;
  pan: number;
}

export interface Fixture {
  id: string;
  name: string;
  model: string;
  mode: string;
  ref: string;
  rdmUid?: string;
  category: Category;
  address: number;
  channels: Channel[];
  beamAngle: number;
  placement: Placement;
  /** What the hold-to-fire button sends, in percent. Absent: everything at 100 %. */
  fog?: FogSettings;
}

export interface FogSettings {
  /** Low-lying fog: its own button, and longer bursts. */
  heavy: boolean;
  output: number;
  fan: number;
}

export interface Profile {
  id: string;
  name: string;
  category: Category;
  channels: Channel[];
  beamAngle: number;
  builtin: boolean;
}

export type Look = Record<string, Record<string, number>>;

export interface Step {
  id: string;
  name: string;
  durationMs: number;
  fadeMs: number;
  looks: Look;
  /** Part of the music this step belongs to when the scene follows the music. */
  section?: MusicSection;
}

export type MusicSection = 'calme' | 'groove' | 'montee' | 'drop';

export type MusicSource = 'spotify' | 'micro';

export interface Music {
  listening: boolean;
  error?: string;
  source: MusicSource;
  /** Name of the input heard, e.g. "Spotify". */
  device: string;
  bpm: number;
  level: number;
  bass: number;
  section: MusicSection;
  beats: number;
  /** Character of the sound, 0-1. */
  bright: number;
  rough: number;
  pulse: number;
}

/** What the user can retouch in the look of a style of the automatic show. */
export interface Ambiance {
  colors: string[];
  intensity: number;
  strobe: number;
  laser: number;
  speed: number;
  /** Blackout of about half a second before the big drops. */
  dropBlackout?: boolean;
}

export interface ShowStyle {
  id: string;
  name: string;
  defaults: Ambiance;
}

export interface ShowColor {
  id: string;
  name: string;
  hex: string;
}

export interface ShowCatalog {
  styles: ShowStyle[];
  colors: ShowColor[];
}

/** Track played on the Mac, with its genres from the public music databases. */
export interface NowPlaying {
  app: string;
  title: string;
  artist: string;
  album: string;
  playing: boolean;
  looking: boolean;
  genres: string[] | null;
  bpm: number;
  id: string;
  position: number;
  duration: number;
  /** Time-synced lyrics were found: the structure of the track is known ahead. */
  lyrics: boolean;
}

export interface NextTrack {
  id: string;
  title: string;
  artist: string;
  artwork: string;
  durationMs: number;
}

/** The music playing on the Mac. `next` stays empty when nothing follows, or when it is not known. */
export interface Player {
  app: string;
  id: string;
  title: string;
  artist: string;
  artwork: string;
  playing: boolean;
  position: number;
  duration: number;
  next: NextTrack[];
}

export interface AutoStatus {
  style: string;
  styleName: string;
  /** morceau: genre of the track · oreille: guessed from the sound · choisi: forced. */
  from: '' | 'morceau' | 'oreille' | 'choisi';
  forced: string;
  track?: NowPlaying;
  /** What the show expects next, e.g. a drop in 6 s. */
  next: { label: string; in: number };
  leadMs: number;
  /** The track was heard before: its drops and choruses are known ahead. */
  learned?: boolean;
}

export interface Scene {
  id: string;
  name: string;
  color: string;
  loop: boolean;
  /** Tempo the step durations were written for. */
  bpm?: number;
  steps: Step[];
}

/** A shortcut of the sound board. */
export interface Sound {
  id: string;
  name: string;
  icon: string;
  /** The user's own icon, '' to show the built-in one. */
  image: string;
  color: string;
  volume: number;
  fileName: string;
  durationMs: number;
  createdAt: number;
}

export interface Stage {
  roomWidth: number;
  roomLength: number;
  roomHeight: number;
  stageWidth: number;
  stageDepth: number;
  stageHeight: number;
  houseLights: number;
  truss: { x: number; z: number; height: number; width: number };
}

export interface Settings {
  artnetTarget: string;
  universe: number;
  ambiances?: Record<string, Ambiance>;
  /** Lights sent ahead of the beat, in ms. */
  leadMs?: number;
}

export interface Status {
  master: number;
  blackout: boolean;
  playback: {
    sceneId: string;
    stepIndex: number;
    stepCount: number;
    stepElapsedMs: number;
    stepDurationMs: number;
    finished: boolean;
  } | null;
  liveIds: string[];
  preview: boolean;
  followMusic: boolean;
  music?: Music;
  autoShow: boolean;
  auto?: AutoStatus;
  /** The sound playing over the music; elapsedMs stays 0 while the music fades down. */
  sound?: { id: string; elapsedMs: number; durationMs: number } | null;
  player?: Player | null;
  spotify?: { linked: boolean; clientId: string; redirectUrl: string; error?: string };
  output: { online: boolean; nodeIp: string; nodeName: string; target: string };
  db: { connected: boolean; pending: number };
}

export interface CatalogEntry {
  ref: string;
  name: string;
  exact: boolean;
}

export interface CatalogMode {
  name: string;
  channels: Channel[];
}

export interface CatalogDetails {
  ref: string;
  name: string;
  manufacturer: string;
  model: string;
  category: Category;
  beamAngle: number;
  modes: CatalogMode[];
}

export interface BarcodeResult {
  code: string;
  product: { title: string; brand: string; model: string } | null;
  matches: CatalogEntry[];
}

export interface DetectedDevice {
  uid: string;
  manufacturer: string;
  model: string;
  label: string;
  personalityName: string;
  address: number;
  footprint: number;
  personality: number;
  personalityCount: number;
  match: CatalogEntry | null;
  fixtureId: string;
}

export interface DetectionReport {
  state: 'idle' | 'scanning' | 'done';
  truncated: boolean;
  devices: DetectedDevice[];
}
