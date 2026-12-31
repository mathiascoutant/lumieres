import AsyncStorage from '@react-native-async-storage/async-storage';
import Constants from 'expo-constants';
import { File as LocalFile } from 'expo-file-system';
import { Platform } from 'react-native';

import {
  BarcodeResult, CatalogDetails, CatalogEntry, DetectionReport, Fixture, Profile, Scene, Settings, ShowCatalog, Sound, Stage,
} from '../types';

const STORAGE_KEY = 'serverUrl';
const DEFAULT_PORT = 8080;

let baseUrl = guessServerUrl();

// In development the server runs on the machine serving the JS bundle. The installed
// app looks for the name the server takes on the local network, whatever the Wi-Fi.
function guessServerUrl(): string {
  const host = Constants.expoConfig?.hostUri?.split(':')[0];
  return `http://${host || 'lumieres.local'}:${DEFAULT_PORT}`;
}

export async function loadServerUrl(): Promise<string> {
  try {
    const saved = await AsyncStorage.getItem(STORAGE_KEY);
    if (saved) baseUrl = saved;
  } catch {
    // The guessed address still works when storage is unavailable.
  }
  return baseUrl;
}

export function getServerUrl(): string {
  return baseUrl;
}

export async function setServerUrl(url: string): Promise<void> {
  const clean = url.trim().replace(/\/+$/, '');
  baseUrl = /^https?:\/\//.test(clean) ? clean : `http://${clean}`;
  await AsyncStorage.setItem(STORAGE_KEY, baseUrl);
}

export function socketUrl(): string {
  return `${baseUrl.replace(/^http/, 'ws')}/ws`;
}

async function request<T>(path: string, method = 'GET', body?: unknown): Promise<T> {
  const form = body instanceof FormData;
  let response: Response;
  try {
    response = await fetch(baseUrl + path, {
      method,
      headers: body === undefined || form ? undefined : { 'Content-Type': 'application/json' },
      body: body === undefined ? undefined : form ? body : JSON.stringify(body),
    });
  } catch {
    throw new Error(`Serveur injoignable (${baseUrl}). Vérifie qu'il tourne et que tu es sur le même Wi-Fi.`);
  }
  if (response.status === 204) return undefined as T;
  const data = await response.json().catch(() => null);
  if (!response.ok) throw new Error(data?.error ?? `Erreur serveur (${response.status})`);
  return data as T;
}

export interface Bootstrap {
  fixtures: Fixture[];
  scenes: Scene[];
  profiles: Profile[];
  /** Missing from a server older than the sound board. */
  sounds?: Sound[];
  stage: Stage;
  settings: Settings;
  show: ShowCatalog;
}

/** A file picked on the device, about to be sent. */
export interface PickedFile {
  uri: string;
  name: string;
  /** Only in a browser. */
  file?: Blob;
}

export type SoundDraft = Omit<Sound, 'id' | 'durationMs' | 'createdAt'>;

function saveSound(id: string | null, draft: SoundDraft, audio?: PickedFile, image?: PickedFile): Promise<Sound> {
  const form = new FormData();
  form.append('meta', JSON.stringify(draft));
  const attach = (field: string, f?: PickedFile) => {
    if (!f) return;
    if (Platform.OS === 'web' && f.file) form.append(field, f.file, f.name);
    else form.append(field, new LocalFile(f.uri) as unknown as Blob);
  };
  attach('audio', audio);
  attach('image', image);
  return id ? request<Sound>(`/api/sounds/${id}`, 'PUT', form) : request<Sound>('/api/sounds', 'POST', form);
}

export const soundImageUrl = (s: Pick<Sound, 'id' | 'image'>) => `${baseUrl}/api/sounds/${s.id}/image?v=${encodeURIComponent(s.image)}`;

export const api = {
  linkSpotify: (clientId: string) => request<void>('/api/spotify', 'POST', { clientId }),
  unlinkSpotify: () => request<void>('/api/spotify', 'DELETE'),
  bootstrap: () => request<Bootstrap>('/api/bootstrap'),
  createFixtures: (list: Omit<Fixture, 'id'>[]) => request<Fixture[]>('/api/fixtures', 'POST', list),
  updateFixture: (f: Fixture) => request<Fixture>(`/api/fixtures/${f.id}`, 'PUT', f),
  deleteFixture: (id: string) => request<void>(`/api/fixtures/${id}`, 'DELETE'),
  createScene: (s: Omit<Scene, 'id'>) => request<Scene>('/api/scenes', 'POST', s),
  updateScene: (s: Scene) => request<Scene>(`/api/scenes/${s.id}`, 'PUT', s),
  deleteScene: (id: string) => request<void>(`/api/scenes/${id}`, 'DELETE'),
  createProfile: (p: Omit<Profile, 'id' | 'builtin'>) => request<Profile>('/api/profiles', 'POST', p),
  saveSound,
  deleteSound: (id: string) => request<void>(`/api/sounds/${id}`, 'DELETE'),
  saveStage: (s: Stage) => request<Stage>('/api/stage', 'PUT', s),
  saveSettings: (s: Settings) => request<Settings>('/api/settings', 'PUT', s),
  searchCatalog: (q: string) => request<CatalogEntry[]>(`/api/catalog/search?q=${encodeURIComponent(q)}`),
  catalogDetails: (ref: string) => request<CatalogDetails>(`/api/catalog/details?ref=${encodeURIComponent(ref)}`),
  startDetection: () => request<void>('/api/detection/scan', 'POST'),
  detectedDevices: () => request<DetectionReport>('/api/detection/devices'),
  scanBarcode: (code: string) => request<BarcodeResult>(`/api/catalog/barcode/${encodeURIComponent(code)}`),
  linkBarcode: (code: string, ref: string, name: string) =>
    request<unknown>(`/api/catalog/barcode/${encodeURIComponent(code)}`, 'PUT', { ref, name }),
};
