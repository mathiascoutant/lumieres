import { TextStyle } from 'react-native';

/**
 * A neutral interface: on a lighting console, the colour comes from the light itself
 * (the wash behind the screens), from the scenes and from the sounds.
 */
export const colors = {
  bg: '#08090C',
  surface: '#14161B',
  surface2: '#1E2128',
  surface3: '#2C3039',
  border: 'rgba(255,255,255,0.07)',
  text: '#F7F8FA',
  textDim: '#B0B6C2',
  textMute: '#8C93A1',
  accent: '#F7F8FA',
  accentSoft: 'rgba(255,255,255,0.12)',
  onAccent: '#0B0C10',
  faderFill: 'rgba(255,255,255,0.20)',
  danger: '#FF5147',
  dangerSoft: 'rgba(255,81,71,0.16)',
  success: '#34D45E',
  warning: '#FFC53D',
  scrim: 'rgba(8,9,12,0.72)',
};

export const space = { xs: 4, sm: 8, md: 12, lg: 16, xl: 24, xxl: 32 };
export const radius = { sm: 12, md: 16, lg: 22, xl: 28, pill: 999 };
export const touch = 44;
/** Margin of every screen, and what the grids count on. */
export const page = 20;

export const type = {
  display: { fontSize: 32, lineHeight: 38, fontWeight: '700', color: colors.text, letterSpacing: -0.9 } as TextStyle,
  title: { fontSize: 24, lineHeight: 30, fontWeight: '700', color: colors.text, letterSpacing: -0.6 } as TextStyle,
  heading: { fontSize: 19, lineHeight: 24, fontWeight: '700', color: colors.text, letterSpacing: -0.3 } as TextStyle,
  body: { fontSize: 16, lineHeight: 22, color: colors.text } as TextStyle,
  strong: { fontSize: 16, lineHeight: 22, fontWeight: '600', color: colors.text } as TextStyle,
  label: { fontSize: 14, lineHeight: 19, fontWeight: '500', color: colors.textDim } as TextStyle,
  caption: { fontSize: 13, lineHeight: 18, color: colors.textMute } as TextStyle,
  value: { fontSize: 14, fontWeight: '600', color: colors.text, fontVariant: ['tabular-nums'] } as TextStyle,
};

export const sceneColors = ['#FF9F0A', '#FF5147', '#FF4D73', '#C76BF5', '#8482FF', '#32ADE6', '#30D158', '#E5E5EA'];
