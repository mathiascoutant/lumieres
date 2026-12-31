import React, { ReactNode } from 'react';
import { StyleSheet, Text, View } from 'react-native';

import { colors, space, type } from '../theme';
import { Button, Icon, IconButton } from '../ui';

/** Head of a board of pads. Changing pads is a mode of its own: otherwise a touch only plays them. */
export function BoardHeader({ title, addLabel, onAdd, editing, onEditing, children }: {
  title: string; addLabel: string; onAdd: () => void; editing: boolean; onEditing?: (on: boolean) => void; children?: ReactNode;
}) {
  return (
    <View style={styles.head}>
      <Text accessibilityRole="header" numberOfLines={1} style={[type.heading, { flex: 1 }]}>{title}</Text>
      {children}
      {editing && onEditing ? <Button compact kind="primary" label="Terminé" onPress={() => onEditing(false)} /> : null}
      {!editing && onEditing ? <IconButton icon="pencil" size={20} label={`Modifier : ${title}`} color={colors.textDim} onPress={() => onEditing(true)} /> : null}
      <IconButton icon="plus" size={24} label={addLabel} onPress={onAdd} style={{ backgroundColor: colors.surface2 }} />
    </View>
  );
}

export function EditBadge() {
  return <View pointerEvents="none" style={styles.badge}><Icon name="pencil" size={18} color={colors.onAccent} /></View>;
}

const styles = StyleSheet.create({
  head: { flexDirection: 'row', alignItems: 'center', gap: space.xs, minHeight: 44 },
  badge: {
    position: 'absolute', top: space.md, right: space.md, width: 34, height: 34, borderRadius: 17, alignItems: 'center',
    justifyContent: 'center', backgroundColor: colors.accent,
  },
});
