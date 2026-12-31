import { MaterialCommunityIcons } from '@expo/vector-icons';
import { LinearGradient } from 'expo-linear-gradient';
import React, { ReactNode, useEffect, useMemo, useRef, useState } from 'react';
import {
  ActivityIndicator, GestureResponderEvent, KeyboardTypeOptions, LayoutChangeEvent, PanResponder, Pressable,
  ScrollView, StyleProp, StyleSheet, Switch, Text, TextInput, View, ViewStyle,
} from 'react-native';

import { colors, page, radius, space, touch, type } from '../theme';

/** A screen: one scrolling column, readable even when the space is wide. */
export function Page({ children, form }: { children: ReactNode; form?: boolean }) {
  return (
    <ScrollView style={{ flex: 1 }} contentContainerStyle={[styles.page, form && styles.form]} keyboardShouldPersistTaps="handled"
      automaticallyAdjustKeyboardInsets showsVerticalScrollIndicator={false}>
      {children}
    </ScrollView>
  );
}

/** Title of a screen. With a way back, it is a page opened from another one. */
export function PageHeader({ title, onBack, backLabel = 'Retour', children }: {
  title: string; onBack?: () => void; backLabel?: string; children?: ReactNode;
}) {
  return (
    <View style={styles.pageHeader}>
      {onBack ? <IconButton icon="arrow-left" label={backLabel} onPress={onBack} style={{ backgroundColor: colors.surface2 }} /> : null}
      <Text accessibilityRole="header" numberOfLines={1} style={[onBack ? type.title : type.display, { flex: 1 }]}>{title}</Text>
      {children}
    </View>
  );
}

/** A card opening on touch, for what is set once and then left alone. */
export function Disclosure({ icon, title, summary, children }: { icon: string; title: string; summary?: string; children: ReactNode }) {
  const [open, setOpen] = useState(false);
  return (
    <View style={styles.disclosure}>
      <Pressable accessibilityRole="button" accessibilityLabel={title} accessibilityState={{ expanded: open }} onPress={() => setOpen(!open)}
        style={({ pressed }) => [styles.disclosureHead, pressed && { backgroundColor: colors.surface2 }]}>
        <View style={styles.disclosureIcon}><Icon name={icon} size={20} color={colors.text} /></View>
        <View style={{ flex: 1 }}>
          <Text style={type.strong}>{title}</Text>
          {summary && !open ? <Text numberOfLines={1} style={type.caption}>{summary}</Text> : null}
        </View>
        <Icon name={open ? 'chevron-up' : 'chevron-down'} size={22} color={colors.textMute} />
      </Pressable>
      {open ? <View style={styles.disclosureBody}>{children}</View> : null}
    </View>
  );
}

/** A line of a list leading somewhere. */
export function Row({ icon, iconColor = colors.textDim, title, caption, onPress, right, disabled }: {
  icon?: string; iconColor?: string; title: string; caption?: string; onPress?: () => void; right?: ReactNode; disabled?: boolean;
}) {
  return (
    <Pressable accessibilityRole="button" accessibilityLabel={title} disabled={disabled} onPress={onPress}
      style={({ pressed }) => [styles.row, pressed && { backgroundColor: colors.surface2 }]}>
      {icon ? <Icon name={icon} size={22} color={iconColor} /> : null}
      <View style={{ flex: 1 }}>
        <Text numberOfLines={2} style={type.body}>{title}</Text>
        {caption ? <Text numberOfLines={2} style={type.caption}>{caption}</Text> : null}
      </View>
      {right ?? <Icon name="chevron-right" size={22} color={colors.textMute} />}
    </Pressable>
  );
}

export type IconName = React.ComponentProps<typeof MaterialCommunityIcons>['name'];

export function Icon({ name, size = 20, color = colors.textDim }: { name: string; size?: number; color?: string }) {
  return <MaterialCommunityIcons accessibilityElementsHidden importantForAccessibility="no" name={name as IconName} size={size} color={color} />;
}

type ButtonKind = 'primary' | 'secondary' | 'ghost' | 'danger';

export function Button({
  label, icon, kind = 'secondary', onPress, disabled, loading, style, compact,
}: {
  label: string; icon?: string; kind?: ButtonKind; onPress?: () => void; disabled?: boolean; loading?: boolean;
  style?: StyleProp<ViewStyle>; compact?: boolean;
}) {
  const fg = kind === 'primary' ? colors.onAccent : kind === 'danger' ? colors.danger : colors.text;
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityLabel={label}
      accessibilityState={{ disabled: !!disabled || !!loading }}
      disabled={disabled || loading}
      onPress={onPress}
      style={({ pressed }) => [
        styles.button,
        compact && styles.buttonCompact,
        kind === 'primary' && { backgroundColor: colors.accent },
        kind === 'secondary' && { backgroundColor: colors.surface3 },
        kind === 'danger' && { backgroundColor: colors.dangerSoft },
        pressed && styles.pressed,
        disabled && { opacity: 0.42 },
        style,
      ]}
    >
      {loading ? <ActivityIndicator size="small" color={fg} /> : icon ? <Icon name={icon} size={18} color={fg} /> : null}
      <Text numberOfLines={1} style={{ color: fg, fontSize: 15, fontWeight: '600' }}>{label}</Text>
    </Pressable>
  );
}

export function IconButton({
  icon, label, onPress, color = colors.text, active, size = 22, style, disabled,
}: {
  icon: string; label: string; onPress?: () => void; color?: string; active?: boolean; size?: number;
  style?: StyleProp<ViewStyle>; disabled?: boolean;
}) {
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityLabel={label}
      accessibilityState={{ selected: !!active, disabled: !!disabled }}
      disabled={disabled}
      onPress={onPress}
      style={({ pressed }) => [
        styles.iconButton,
        active && { backgroundColor: colors.accentSoft },
        pressed && { backgroundColor: colors.surface3 },
        disabled && { opacity: 0.35 },
        style,
      ]}
    >
      <Icon name={icon} size={size} color={active ? colors.accent : color} />
    </Pressable>
  );
}

export function Chip({
  label, active, onPress, icon, dot, onLongPress, tone,
}: {
  label: string; active?: boolean; onPress?: () => void; icon?: string; dot?: string; onLongPress?: () => void;
  tone?: 'included';
}) {
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityLabel={label}
      accessibilityState={{ selected: !!active }}
      onPress={onPress}
      onLongPress={onLongPress}
      style={({ pressed }) => [
        styles.chip,
        tone === 'included' && { borderColor: colors.textMute },
        active && { backgroundColor: colors.accent, borderColor: colors.accent },
        pressed && styles.pressed,
      ]}
    >
      {dot ? <View style={[styles.dot, { backgroundColor: dot }]} /> : null}
      {icon ? <Icon name={icon} size={16} color={active ? colors.onAccent : colors.textDim} /> : null}
      <Text numberOfLines={1} style={{ color: active ? colors.onAccent : colors.text, fontSize: 14, fontWeight: '500' }}>
        {label}
      </Text>
    </Pressable>
  );
}

export function Card({ children, style }: { children: ReactNode; style?: StyleProp<ViewStyle> }) {
  return <View style={[styles.card, style]}>{children}</View>;
}

export function Section({ title, right, children }: { title: string; right?: ReactNode; children: ReactNode }) {
  return (
    <View style={{ gap: space.md }}>
      <View style={styles.sectionHead}>
        <Text accessibilityRole="header" style={styles.sectionTitle}>{title}</Text>
        {right}
      </View>
      {children}
    </View>
  );
}

export function Field({
  label, value, onChangeText, placeholder, keyboardType, helper, error, onEndEditing, autoFocus, clear,
}: {
  label: string; value: string; onChangeText: (t: string) => void; placeholder?: string;
  keyboardType?: KeyboardTypeOptions; helper?: string; error?: string; onEndEditing?: () => void; autoFocus?: boolean;
  clear?: boolean;
}) {
  return (
    <View style={{ gap: space.xs }}>
      <Text style={type.label}>{label}</Text>
      <View>
        <TextInput
          accessibilityLabel={label}
          value={value}
          onChangeText={onChangeText}
          onEndEditing={onEndEditing}
          placeholder={placeholder}
          placeholderTextColor={colors.textMute}
          keyboardType={keyboardType}
          autoCorrect={false}
          autoCapitalize="none"
          autoFocus={autoFocus}
          returnKeyType="done"
          keyboardAppearance="dark"
          style={[styles.input, error ? { borderColor: colors.danger } : null, clear && value ? { paddingRight: touch } : null]}
        />
        {clear && value ? (
          <IconButton icon="close-circle" label="Effacer" size={18} color={colors.textMute} onPress={() => onChangeText('')} style={{ position: 'absolute', right: 0, top: 0 }} />
        ) : null}
      </View>
      {error ? <Text style={{ color: colors.danger, fontSize: 13 }}>{error}</Text> : helper ? <Text style={type.caption}>{helper}</Text> : null}
    </View>
  );
}

export function ToggleRow({ label, helper, value, onChange }: { label: string; helper?: string; value: boolean; onChange: (v: boolean) => void }) {
  return (
    <View style={styles.toggleRow}>
      <View style={{ flex: 1 }}>
        <Text style={type.body}>{label}</Text>
        {helper ? <Text style={type.caption}>{helper}</Text> : null}
      </View>
      <Switch accessibilityLabel={label} value={value} onValueChange={onChange} trackColor={{ true: colors.success, false: colors.surface3 }} thumbColor="#fff" />
    </View>
  );
}

export function Segmented<T extends string>({
  options, value, onChange,
}: { options: { value: T; label: string; icon?: string }[]; value: T; onChange: (v: T) => void }) {
  return (
    <View style={styles.segmented}>
      {options.map((o) => {
        const active = o.value === value;
        return (
          <Pressable
            key={o.value}
            accessibilityRole="button"
            accessibilityLabel={o.label}
            accessibilityState={{ selected: active }}
            onPress={() => onChange(o.value)}
            style={[styles.segment, active && { backgroundColor: colors.surface3 }]}
          >
            {o.icon ? <Icon name={o.icon} size={16} color={active ? colors.accent : colors.textDim} /> : null}
            <Text numberOfLines={1} style={{ color: active ? colors.text : colors.textDim, fontSize: 13, fontWeight: '600' }}>{o.label}</Text>
          </Pressable>
        );
      })}
    </View>
  );
}

/** Plus / minus control with a typed value, for numbers needing precision such as a DMX address. */
export function Stepper({
  label, value, min, max, step = 1, onChange, format, helper,
}: {
  label: string; value: number; min: number; max: number; step?: number; onChange: (v: number) => void;
  format?: (v: number) => string; helper?: string;
}) {
  const [text, setText] = useState(String(value));
  useEffect(() => setText(String(value)), [value]);
  const clamp = (v: number) => Math.min(max, Math.max(min, Math.round(v / step) * step));
  const commit = () => {
    const n = parseFloat(text.replace(',', '.'));
    if (Number.isNaN(n)) setText(String(value));
    else onChange(clamp(n));
  };
  return (
    <View style={{ gap: space.xs }}>
      <Text style={type.label}>{label}</Text>
      <View style={styles.stepper}>
        <IconButton icon="minus" label={`Diminuer ${label}`} disabled={value <= min} onPress={() => onChange(clamp(value - step))} />
        {format ? (
          <Text style={[type.value, styles.stepperValue]}>{format(value)}</Text>
        ) : (
          <TextInput
            accessibilityLabel={label}
            value={text}
            onChangeText={setText}
            onEndEditing={commit}
            keyboardType="decimal-pad"
            keyboardAppearance="dark"
            selectTextOnFocus
            style={[type.value, styles.stepperValue, { fontSize: 16 }]}
          />
        )}
        <IconButton icon="plus" label={`Augmenter ${label}`} disabled={value >= max} onPress={() => onChange(clamp(value + step))} />
      </View>
      {helper ? <Text style={type.caption}>{helper}</Text> : null}
    </View>
  );
}

/**
 * Wide fader with its label inside, easy to use without looking. A vertical swipe stays
 * with the scrolling panel behind it: the fader only takes over once the finger clearly
 * moves sideways, and a tap jumps. Colour faders (gradient) have a thin track and a thumb.
 */
export function Slider({
  label, value, min = 0, max = 255, step = 1, onChange, onEnd, format, gradient, tint, compact,
}: {
  label: string; value: number; min?: number; max?: number; step?: number; onChange: (v: number) => void;
  onEnd?: (v: number) => void; format?: (v: number) => string; gradient?: readonly string[]; tint?: string; compact?: boolean;
}) {
  const [local, setLocal] = useState<number | null>(null);
  const latest = useRef({ value, min, max, step, onChange, onEnd, width: 1, start: 0, last: value });
  Object.assign(latest.current, { value, min, max, step, onChange, onEnd });

  const update = (raw: number) => {
    const p = latest.current;
    const v = Math.min(p.max, Math.max(p.min, Math.round(raw / p.step) * p.step));
    if (v !== p.last) {
      p.last = v;
      setLocal(v);
      p.onChange(v);
    }
  };

  const responder = useMemo(() => PanResponder.create({
    onMoveShouldSetPanResponderCapture: (_, g) => Math.abs(g.dx) > 5 && Math.abs(g.dx) > Math.abs(g.dy) * 1.2,
    onPanResponderGrant: () => {
      latest.current.start = latest.current.value;
      latest.current.last = latest.current.value;
    },
    onPanResponderMove: (_, g) => {
      const p = latest.current;
      update(p.start + (g.dx / p.width) * (p.max - p.min));
    },
    onPanResponderTerminationRequest: () => false,
    onPanResponderRelease: () => {
      latest.current.onEnd?.(latest.current.last);
      setLocal(null);
    },
    onPanResponderTerminate: () => setLocal(null),
  }), []);

  const shown = local ?? value;
  const ratio = max > min ? Math.min(1, Math.max(0, (shown - min) / (max - min))) : 0;
  const text = format ? format(shown) : `${Math.round(ratio * 100)} %`;
  const onLayout = (e: LayoutChangeEvent) => { latest.current.width = Math.max(1, e.nativeEvent.layout.width); };
  const onTap = (e: GestureResponderEvent) => {
    const p = latest.current;
    p.last = p.value;
    update(p.min + (e.nativeEvent.locationX / p.width) * (p.max - p.min));
    p.onEnd?.(p.last);
    setLocal(null);
  };

  return (
    <View style={{ gap: space.xs }} accessible accessibilityRole="adjustable" accessibilityLabel={label} accessibilityValue={{ text }}
      accessibilityActions={[{ name: 'increment' }, { name: 'decrement' }]}
      onAccessibilityAction={(e) => {
        const delta = (max - min) / 20;
        const next = Math.min(max, Math.max(min, value + (e.nativeEvent.actionName === 'increment' ? delta : -delta)));
        onChange(next);
        onEnd?.(next);
      }}>
      {gradient ? (
        <View style={styles.sliderHead}>
          <Text numberOfLines={1} style={[type.label, { flex: 1 }]}>{label}</Text>
          <Text style={type.value}>{text}</Text>
        </View>
      ) : null}
      <View {...responder.panHandlers} onLayout={onLayout}>
        {gradient ? (
          <Pressable onPress={onTap} style={styles.colorHit}>
            <View pointerEvents="none" style={styles.colorTrack}>
              <LinearGradient colors={gradient as [string, string, ...string[]]} start={{ x: 0, y: 0 }} end={{ x: 1, y: 0 }} style={StyleSheet.absoluteFill} />
            </View>
            <View pointerEvents="none" style={[styles.colorThumb, { left: `${ratio * 100}%` }]} />
          </Pressable>
        ) : (
          <Pressable onPress={onTap} style={[styles.fader, compact && { height: 48 }]}>
            <View pointerEvents="none" style={[styles.faderFill, { width: `${ratio * 100}%` }, tint ? { backgroundColor: tint, opacity: 0.55 } : null]} />
            <View pointerEvents="none" style={[styles.faderEdge, { left: `${ratio * 100}%` }]} />
            <View pointerEvents="none" style={styles.faderText}>
              <Text numberOfLines={1} style={styles.faderLabel}>{label}</Text>
              <Text style={styles.faderValue}>{text}</Text>
            </View>
          </Pressable>
        )}
      </View>
    </View>
  );
}

export function EmptyState({ icon, title, text, children }: { icon: string; title: string; text?: string; children?: ReactNode }) {
  return (
    <View style={styles.empty}>
      <Icon name={icon} size={36} color={colors.textMute} />
      <Text style={[type.heading, { textAlign: 'center' }]}>{title}</Text>
      {text ? <Text style={[type.body, { color: colors.textDim, textAlign: 'center' }]}>{text}</Text> : null}
      {children}
    </View>
  );
}

export function Notice({ tone = 'info', icon, children }: { tone?: 'info' | 'warning' | 'danger'; icon?: string; children: ReactNode }) {
  const color = tone === 'danger' ? colors.danger : tone === 'warning' ? colors.warning : colors.textDim;
  return (
    <View style={[styles.notice, tone === 'danger' && { backgroundColor: colors.dangerSoft }]}>
      <Icon name={icon ?? (tone === 'info' ? 'information-outline' : 'alert-outline')} size={18} color={color} />
      <Text style={{ flex: 1, color: tone === 'info' ? colors.textDim : color, fontSize: 14, lineHeight: 20 }}>{children}</Text>
    </View>
  );
}

const styles = StyleSheet.create({
  page: { padding: page, paddingBottom: space.xxl, gap: space.xl },
  form: { width: '100%', maxWidth: 720, alignSelf: 'center' },
  pageHeader: { flexDirection: 'row', alignItems: 'center', gap: space.md, minHeight: 48 },
  pressed: { opacity: 0.8, transform: [{ scale: 0.97 }] },
  disclosure: { backgroundColor: colors.surface, borderRadius: radius.lg, overflow: 'hidden' },
  disclosureHead: { flexDirection: 'row', alignItems: 'center', gap: space.md, padding: space.lg, minHeight: 72 },
  disclosureIcon: { width: 40, height: 40, borderRadius: radius.sm, alignItems: 'center', justifyContent: 'center', backgroundColor: colors.surface3 },
  disclosureBody: { paddingHorizontal: space.lg, paddingBottom: space.lg, paddingTop: space.xs, gap: space.lg },
  row: {
    minHeight: 60, backgroundColor: colors.surface, borderRadius: radius.md, paddingHorizontal: space.lg, paddingVertical: space.sm,
    flexDirection: 'row', alignItems: 'center', gap: space.md,
  },
  button: {
    minHeight: 50, paddingHorizontal: space.xl, borderRadius: radius.pill, flexDirection: 'row',
    alignItems: 'center', justifyContent: 'center', gap: space.sm,
  },
  buttonCompact: { minHeight: touch, paddingHorizontal: space.lg },
  iconButton: { width: touch, height: touch, borderRadius: radius.pill, alignItems: 'center', justifyContent: 'center' },
  chip: {
    minHeight: touch, paddingHorizontal: space.lg, borderRadius: radius.pill, borderWidth: 1, borderColor: 'transparent',
    backgroundColor: colors.surface2, flexDirection: 'row', alignItems: 'center', gap: space.sm, maxWidth: 300,
  },
  dot: { width: 12, height: 12, borderRadius: 6 },
  card: { backgroundColor: colors.surface, borderRadius: radius.lg, padding: space.lg, gap: space.lg },
  sectionHead: { flexDirection: 'row', alignItems: 'center', justifyContent: 'space-between', minHeight: 28 },
  sectionTitle: type.heading,
  input: {
    minHeight: 52, borderRadius: radius.md, borderWidth: 1, borderColor: 'transparent', backgroundColor: colors.surface2,
    color: colors.text, fontSize: 17, paddingHorizontal: space.lg,
  },
  toggleRow: { flexDirection: 'row', alignItems: 'center', gap: space.md, minHeight: touch },
  segmented: { flexDirection: 'row', backgroundColor: colors.surface2, borderRadius: radius.pill, padding: 4, gap: 2 },
  segment: {
    flex: 1, minHeight: touch, borderRadius: radius.pill, alignItems: 'center', justifyContent: 'center',
    flexDirection: 'row', gap: 6, paddingHorizontal: 6,
  },
  stepper: { flexDirection: 'row', alignItems: 'center', backgroundColor: colors.surface2, borderRadius: radius.pill, padding: 3 },
  stepperValue: { flex: 1, textAlign: 'center', paddingVertical: 8, color: colors.text },
  sliderHead: { flexDirection: 'row', alignItems: 'center', gap: space.sm },
  fader: { height: 56, borderRadius: radius.md, backgroundColor: colors.surface2, overflow: 'hidden', justifyContent: 'center' },
  faderFill: { position: 'absolute', left: 0, top: 0, bottom: 0, backgroundColor: colors.faderFill },
  faderEdge: { position: 'absolute', top: 14, bottom: 14, width: 3, marginLeft: -7, borderRadius: 2, backgroundColor: colors.text },
  faderText: { flexDirection: 'row', alignItems: 'center', justifyContent: 'space-between', paddingHorizontal: space.lg, gap: space.md },
  faderLabel: { flex: 1, color: colors.text, fontSize: 15, fontWeight: '500' },
  faderValue: { color: colors.text, fontSize: 15, fontWeight: '600', fontVariant: ['tabular-nums'] },
  colorHit: { height: touch, justifyContent: 'center' },
  colorTrack: { height: 28, borderRadius: 14, overflow: 'hidden', backgroundColor: colors.surface3 },
  colorThumb: {
    position: 'absolute', width: 12, height: 40, borderRadius: 6, marginLeft: -6, backgroundColor: '#fff',
    shadowColor: '#000', shadowOpacity: 0.5, shadowRadius: 5, shadowOffset: { width: 0, height: 1 },
  },
  empty: { alignItems: 'center', gap: space.md, paddingVertical: space.xl, paddingHorizontal: space.lg },
  notice: { flexDirection: 'row', gap: space.sm, backgroundColor: colors.surface2, borderRadius: radius.md, padding: space.md },
});
