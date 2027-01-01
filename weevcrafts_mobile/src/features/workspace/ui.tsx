import Feather from '@expo/vector-icons/Feather';
import { createContext, useContext, useState, type ReactNode } from 'react';
import {
  ActivityIndicator,
  Image,
  KeyboardAvoidingView,
  Linking,
  Modal,
  Platform,
  Pressable,
  RefreshControl,
  ScrollView,
  StyleSheet,
  Text,
  TextInput,
  View,
} from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { catalogOrigin } from '@/api/catalog';
import { hapticLight, hapticSelection } from '@/platform/haptics';
import { colors, fonts } from '@/ui/theme';

export const StudioContext = createContext(false);

export function upcomingDeliveryDates(count = 4): { label: string; value: string }[] {
  const istNowMs = Date.now() + 330 * 60_000;
  const result: { label: string; value: string }[] = [];
  for (let offset = 1; result.length < count && offset <= 14; offset++) {
    const dt = new Date(istNowMs + offset * 86_400_000);
    if (dt.getUTCDay() === 0) continue; // Shiprocket skips Sunday
    const iso = dt.toISOString().slice(0, 10);
    const label = offset === 1 ? `Tomorrow (${iso.slice(5)})` : iso;
    result.push({ label, value: iso });
  }
  return result;
}

export function nextSaturdayDate(): string {
  const istNowMs = Date.now() + 330 * 60_000;
  for (let offset = 1; offset <= 7; offset++) {
    const dt = new Date(istNowMs + offset * 86_400_000);
    if (dt.getUTCDay() === 6) return dt.toISOString().slice(0, 10);
  }
  return '';
}

export function WorkspacePage({
  children,
  onRefresh,
  refreshing = false,
  footer,
}: {
  children: ReactNode;
  footer?: ReactNode;
  onRefresh?: () => void;
  refreshing?: boolean;
}) {
  const insets = useSafeAreaInsets();
  const horizontalPadding = Math.max(20, insets.left + 12, insets.right + 12);
  return (
    <KeyboardAvoidingView
      style={styles.flex}
      behavior={Platform.OS === 'ios' ? 'padding' : undefined}
      keyboardVerticalOffset={Platform.OS === 'ios' ? 88 : 0}
    >
      <ScrollView
        keyboardShouldPersistTaps="handled"
        keyboardDismissMode="interactive"
        contentInsetAdjustmentBehavior="automatic"
        refreshControl={
          onRefresh ? (
            <RefreshControl
              refreshing={refreshing}
              onRefresh={() => {
                hapticLight();
                onRefresh();
              }}
              tintColor={colors.forest}
            />
          ) : undefined
        }
        contentContainerStyle={[
          styles.page,
          { paddingHorizontal: horizontalPadding, paddingBottom: Math.max(48, insets.bottom + 28) },
        ]}
      >
        {children}
      </ScrollView>
      {footer ? (
        <View style={{ backgroundColor: colors.paper, paddingHorizontal: horizontalPadding, paddingTop: 10, paddingBottom: Math.max(10, insets.bottom), borderTopWidth: 1, borderTopColor: colors.border }}>
          {footer}
        </View>
      ) : null}
    </KeyboardAvoidingView>
  );
}

export function Heading({ children }: { children: ReactNode }) {
  return (
    <Text accessibilityRole="header" style={styles.heading}>
      {children}
    </Text>
  );
}

export function Subheading({ children }: { children: ReactNode }) {
  return (
    <Text accessibilityRole="header" style={[styles.subheading, useContext(StudioContext) && styles.studioHeading]}>
      {children}
    </Text>
  );
}

export function Copy({ children }: { children: ReactNode }) {
  return <Text style={styles.copy}>{children}</Text>;
}

export function Card({ children, accent = false }: { children: ReactNode; accent?: boolean }) {
  return <View style={[styles.card, useContext(StudioContext) && styles.studioCard, accent && styles.cardAccent]}>{children}</View>;
}

export function Alert({ children, tone = 'error' }: { children?: string | null; tone?: 'error' | 'info' | 'success' }) {
  if (!children) return null;
  return (
    <View
      accessibilityRole="alert"
      accessibilityLiveRegion={tone === 'error' ? 'assertive' : 'polite'}
      style={[
        styles.banner,
        tone === 'error' && styles.bannerError,
        tone === 'success' && styles.bannerSuccess,
        tone === 'info' && styles.bannerInfo,
      ]}
    >
      <Feather
        name={tone === 'success' ? 'check-circle' : tone === 'info' ? 'info' : 'alert-circle'}
        size={17}
        color={tone === 'success' ? colors.forest : tone === 'info' ? colors.ink : colors.clay}
        aria-hidden
      />
      <Text
        style={[
          styles.alert,
          tone === 'success' && { color: colors.forest },
          tone === 'info' && { color: colors.ink },
        ]}
      >
        {children}
      </Text>
    </View>
  );
}

export function Action({
  label,
  onPress,
  disabled,
  secondary = false,
  danger = false,
  compact = false,
  accessibilityLabel,
}: {
  label: string;
  onPress: () => void;
  disabled?: boolean;
  secondary?: boolean;
  danger?: boolean;
  compact?: boolean;
  accessibilityLabel?: string;
}) {
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityLabel={accessibilityLabel ?? label}
      accessibilityState={{ disabled: !!disabled }}
      disabled={disabled}
      onPress={() => {
        hapticLight();
        onPress();
      }}
      style={({ pressed }) => [
        styles.action,
        compact && styles.compactAction,
        secondary && styles.secondary,
        danger && styles.danger,
        (pressed || disabled) && styles.inactive,
      ]}
    >
      <Text
        style={[
          styles.actionText,
          secondary && styles.secondaryText,
          danger && styles.dangerText,
          compact && styles.compactActionText,
        ]}
      >
        {label}
      </Text>
    </Pressable>
  );
}

export function Field({
  label,
  hint,
  error,
  rightAccessory,
  ...props
}: React.ComponentProps<typeof TextInput> & {
  label: string;
  hint?: string;
  error?: string;
  rightAccessory?: ReactNode;
}) {
  return (
    <View style={styles.field}>
      <Text style={styles.label}>{label}</Text>
      <View style={[styles.inputWrap, !!error && styles.inputWrapError]}>
        <TextInput
          {...props}
          accessibilityLabel={label}
          placeholderTextColor={colors.muted}
          style={[styles.inputInner, props.multiline && styles.inputMultiline, props.style]}
        />
        {rightAccessory}
      </View>
      {error ? <Text style={styles.fieldError}>{error}</Text> : hint ? <Text style={workspaceStyles.muted}>{hint}</Text> : null}
    </View>
  );
}

export function ChipBar<T extends string>({
  options,
  value,
  onChange,
}: {
  options: { label: string; value: T; count?: number }[];
  value: T;
  onChange: (next: T) => void;
}) {
  return (
    <ScrollView horizontal showsHorizontalScrollIndicator={false} contentContainerStyle={styles.chipRow}>
      {options.map((opt) => {
        const selected = opt.value === value;
        const text = typeof opt.count === 'number' ? `${opt.label} (${opt.count})` : opt.label;
        return (
          <Pressable
            key={opt.value}
            accessibilityRole="button"
            accessibilityState={{ selected }}
            onPress={() => {
              hapticSelection();
              onChange(opt.value);
            }}
            style={[styles.chip, selected && styles.chipSelected]}
          >
            <Text style={[styles.chipText, selected && styles.chipTextSelected]}>{text}</Text>
          </Pressable>
        );
      })}
    </ScrollView>
  );
}

export function SearchField({
  value,
  onChangeText,
  placeholder = 'Search…',
  accessibilityLabel = 'Search',
}: {
  value: string;
  onChangeText: (text: string) => void;
  placeholder?: string;
  accessibilityLabel?: string;
}) {
  return (
    <View style={styles.searchWrap}>
      <Feather name="search" size={16} color={colors.muted} aria-hidden />
      <TextInput
        value={value}
        onChangeText={onChangeText}
        placeholder={placeholder}
        placeholderTextColor={colors.muted}
        accessibilityLabel={accessibilityLabel}
        autoCapitalize="none"
        autoCorrect={false}
        returnKeyType="search"
        style={styles.searchInput}
      />
      {value ? (
        <Pressable
          accessibilityRole="button"
          accessibilityLabel="Clear search"
          hitSlop={8}
          onPress={() => {
            hapticLight();
            onChangeText('');
          }}
        >
          <Feather name="x-circle" size={16} color={colors.muted} />
        </Pressable>
      ) : null}
    </View>
  );
}

export function DetailRow({ label, value }: { label: string; value: ReactNode }) {
  return (
    <View style={styles.detailRow}>
      <Text style={styles.detailLabel}>{label}</Text>
      {typeof value === 'string' || typeof value === 'number' ? (
        <Text style={styles.detailValue}>{String(value)}</Text>
      ) : (
        <View style={styles.detailRight}>{value}</View>
      )}
    </View>
  );
}

export function SectionHeader({
  title,
  subtitle,
  right,
}: {
  title: string;
  subtitle?: string;
  right?: ReactNode;
}) {
  return (
    <View style={styles.sectionHeader}>
      <View style={{ flex: 1, gap: 2 }}>
        <Subheading>{title}</Subheading>
        {subtitle ? <Text style={workspaceStyles.muted}>{subtitle}</Text> : null}
      </View>
      {right}
    </View>
  );
}

export function SheetModal({
  visible,
  title,
  subtitle,
  onClose,
  children,
}: {
  visible: boolean;
  title: string;
  subtitle?: string;
  onClose: () => void;
  children: ReactNode;
}) {
  return (
    <Modal visible={visible} transparent animationType="fade" onRequestClose={onClose}>
      <View style={styles.modalBackdrop}>
        <KeyboardAvoidingView behavior={Platform.OS === 'ios' ? 'padding' : undefined} style={styles.sheetWrap}>
          <View style={styles.sheetCard}>
            <View style={[workspaceStyles.between, { alignItems: 'center' }]}>
              <View style={{ flex: 1, gap: 2 }}>
                <Text style={styles.subheading}>{title}</Text>
                {subtitle ? <Text style={workspaceStyles.muted}>{subtitle}</Text> : null}
              </View>
              <Pressable
                accessibilityRole="button"
                accessibilityLabel={`Close ${title}`}
                hitSlop={10}
                onPress={() => {
                  hapticLight();
                  onClose();
                }}
                style={{ padding: 4 }}
              >
                <Feather name="x" size={20} color={colors.muted} />
              </Pressable>
            </View>
            <ScrollView keyboardShouldPersistTaps="handled" style={styles.sheetScroll} contentContainerStyle={styles.sheetBody}>
              {children}
            </ScrollView>
          </View>
        </KeyboardAvoidingView>
      </View>
    </Modal>
  );
}

export function StatusBadge({ status, tone }: { status: string; tone?: 'forest' | 'clay' | 'muted' }) {
  const autoTone =
    tone ??
    (/approved|active|delivered|paid|captured|verified|published|ready|resolved|completed|enabled/i.test(status)
      ? 'forest'
      : /reject|fail|cancel|suspend|block|open|pending|missing|error|unhealthy/i.test(status)
        ? 'clay'
        : 'muted');
  return (
    <View
      style={[
        styles.badge,
        autoTone === 'forest' && styles.badgeForest,
        autoTone === 'clay' && styles.badgeClay,
      ]}
    >
      <Text
        style={[
          styles.badgeText,
          autoTone === 'forest' && styles.badgeTextForest,
          autoTone === 'clay' && styles.badgeTextClay,
        ]}
      >
        {statusLabel(status)}
      </Text>
    </View>
  );
}

export function StepHeader({
  step,
  total,
  title,
  subtitle,
}: {
  step: number;
  total: number;
  title: string;
  subtitle?: string;
}) {
  return (
    <View style={styles.stepHeader}>
      <Text style={styles.stepKicker}>
        STEP {step} OF {total}
      </Text>
      <Text style={styles.subheading}>{title}</Text>
      {subtitle ? <Text style={workspaceStyles.muted}>{subtitle}</Text> : null}
    </View>
  );
}

export function StatGrid({ items }: { items: { label: string; value: string | number; onPress?: () => void }[] }) {
  return (
    <View style={styles.statGrid}>
      {items.map((item) => (
        <Pressable
          key={item.label}
          disabled={!item.onPress}
          onPress={() => {
            if (item.onPress) {
              hapticLight();
              item.onPress();
            }
          }}
          style={({ pressed }) => [styles.statCard, pressed && item.onPress && styles.inactive]}
        >
          <Text style={styles.statValue}>{String(item.value)}</Text>
          <Text style={styles.statLabel}>{item.label}</Text>
        </Pressable>
      ))}
    </View>
  );
}

export function ConfirmActionModal({
  visible,
  title,
  message,
  confirmLabel = 'Confirm',
  danger = false,
  requireReason = false,
  reasonLabel = 'Audit reason',
  minReasonLength = 4,
  extraContent,
  confirmDisabled = false,
  busy = false,
  onCancel,
  onConfirm,
}: {
  visible: boolean;
  title: string;
  message: string;
  confirmLabel?: string;
  danger?: boolean;
  requireReason?: boolean;
  reasonLabel?: string;
  minReasonLength?: number;
  extraContent?: ReactNode;
  confirmDisabled?: boolean;
  busy?: boolean;
  onCancel: () => void;
  onConfirm: (reason: string) => void;
}) {
  const [reason, setReason] = useState('');
  const valid = (!requireReason || reason.trim().length >= minReasonLength) && !confirmDisabled;
  return (
    <Modal visible={visible} transparent animationType="fade" onRequestClose={onCancel}>
      <View style={styles.modalBackdrop}>
        <KeyboardAvoidingView behavior={Platform.OS === 'ios' ? 'padding' : undefined} style={styles.modalCardWrap}>
          <View style={styles.modalCard}>
            <Text style={styles.subheading}>{title}</Text>
            <Text style={styles.copy}>{message}</Text>
            {extraContent}
            {requireReason ? (
              <Field
                label={reasonLabel}
                value={reason}
                onChangeText={setReason}
                placeholder={`Enter at least ${minReasonLength} characters`}
                multiline
                editable={!busy}
              />
            ) : null}
            <View style={workspaceStyles.row}>
              <Action label="Cancel" secondary disabled={busy} onPress={onCancel} />
              <Action
                label={busy ? 'Saving…' : confirmLabel}
                danger={danger}
                disabled={busy || !valid}
                onPress={() => {
                  const trimmed = reason.trim();
                  setReason('');
                  onConfirm(trimmed);
                }}
              />
            </View>
          </View>
        </KeyboardAvoidingView>
      </View>
    </Modal>
  );
}

export function SiteAction({ label, path }: { label: string; path: string }) {
  const [error, setError] = useState('');
  const open = async () => {
    setError('');
    try {
      const target = /^https?:\/\//i.test(path) ? path : catalogOrigin() + path;
      await Linking.openURL(target);
    } catch {
      setError('The link could not be opened.');
    }
  };
  return (
    <View style={styles.field}>
      <Action
        label={label}
        onPress={() => {
          void open();
        }}
        secondary
      />
      <Alert>{error}</Alert>
    </View>
  );
}

export function Loading({ label }: { label: string }) {
  return <ActivityIndicator color={colors.forest} style={styles.loading} accessibilityLabel={label} />;
}

function avatarPathForRole(role?: string): string {
  if (role === 'seller') return '/seller/account/avatar';
  if (role === 'customer') return '/customer/profile/avatar';
  return '/ops/profile/avatar';
}

export function AccountAvatar({
  role,
  hasAvatar,
  displayName,
  avatarVersion = 0,
  token,
  size = 44,
  showEditBadge = false,
  onPress,
  accessibilityLabel,
}: {
  role?: string;
  hasAvatar?: boolean;
  displayName?: string;
  avatarVersion?: number;
  token?: string;
  size?: number;
  showEditBadge?: boolean;
  onPress?: () => void;
  accessibilityLabel?: string;
}) {
  const [failedKey, setFailedKey] = useState('');
  const avatarKey = `${avatarVersion}:${hasAvatar ? 1 : 0}:${token ?? ''}`;
  const failed = failedKey === avatarKey;
  const initial = (displayName?.trim() || 'W')[0].toUpperCase();
  const radius = size / 2;
  const circle =
    hasAvatar && token && !failed && Platform.OS !== 'web' ? (
      <Image
        key={avatarKey}
        source={{
          uri: `${catalogOrigin()}/api/v1/mobile${avatarPathForRole(role)}?v=${avatarVersion}`,
          headers: { Authorization: `Bearer ${token}` },
        }}
        style={{
          width: size,
          height: size,
          borderRadius: radius,
          backgroundColor: colors.forest,
          borderWidth: showEditBadge ? 2 : 0,
          borderColor: colors.surface,
        }}
        accessibilityLabel={`${displayName || 'Account'} profile photo`}
        onError={() => setFailedKey(avatarKey)}
      />
    ) : (
      <View
        style={{
          width: size,
          height: size,
          borderRadius: radius,
          backgroundColor: colors.forest,
          alignItems: 'center',
          justifyContent: 'center',
          borderWidth: showEditBadge ? 2 : 0,
          borderColor: colors.surface,
        }}
      >
        <Text style={{ fontFamily: fonts.strong, fontSize: Math.round(size * 0.4), color: '#FFFFFF' }}>{initial}</Text>
      </View>
    );

  const badgeSize = Math.max(22, Math.round(size * 0.36));
  const content = (
    <View style={{ width: size, height: size, position: 'relative' }}>
      {circle}
      {showEditBadge ? (
        <View
          style={{
            position: 'absolute',
            right: -2,
            bottom: -2,
            width: badgeSize,
            height: badgeSize,
            borderRadius: badgeSize / 2,
            backgroundColor: colors.surface,
            borderWidth: 1,
            borderColor: colors.border,
            alignItems: 'center',
            justifyContent: 'center',
          }}
        >
          <Feather name="camera" size={Math.max(11, Math.round(badgeSize * 0.54))} color={colors.forest} aria-hidden />
        </View>
      ) : null}
    </View>
  );

  if (!onPress) return content;
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityLabel={accessibilityLabel || 'Upload profile photo'}
      hitSlop={6}
      onPress={() => {
        hapticLight();
        onPress();
      }}
      style={({ pressed }) => [pressed && { opacity: 0.8 }]}
    >
      {content}
    </Pressable>
  );
}

export function ReadResult<T>({
  query,
  empty,
  children,
}: {
  query: { isPending: boolean; error: Error | null; data: T | undefined; refetch: () => unknown };
  empty?: string;
  children: (data: T) => ReactNode;
}) {
  const studio=useContext(StudioContext);
  if (query.isPending) return <Loading label="Loading workspace" />;
  if(studio && query.error?.message.includes('Could not reach WeevCrafts'))return <Card>
    <Feather name="wifi-off" color={colors.forest} size={24}/>
    <Subheading>Connection lost</Subheading>
    <Copy>Reconnect to load the latest details. Check the current status before repeating an action.</Copy>
    <Action label="Retry" onPress={()=>void query.refetch()}/>
  </Card>;
  if (query.error)
    return (
      <Card>
        <Alert>{query.error.message}</Alert>
        <Action
          label="Retry"
          secondary
          onPress={() => {
            void query.refetch();
          }}
        />
      </Card>
    );
  if (query.data == null || (empty && Array.isArray(query.data) && !query.data.length)) {
    return (
      <Card>
        <Copy>{empty ?? 'No results yet.'}</Copy>
      </Card>
    );
  }
  return <>{children(query.data)}</>;
}

export function statusLabel(value: string) {
  if (!value || typeof value !== "string") return '';
  return value.replaceAll('_', ' ').replace(/^\w/, (first) => first.toUpperCase());
}

export const workspaceStyles = StyleSheet.create({
  row: { flexDirection: 'row', gap: 8, flexWrap: 'wrap', alignItems: 'center' },
  between: { flexDirection: 'row', justifyContent: 'space-between', alignItems: 'center', gap: 8, flexWrap: 'wrap' },
  emphasis: { color: colors.forest, fontFamily: fonts.strong, fontSize: 17 },
  muted: { color: colors.muted, fontFamily: fonts.body, fontSize: 14, lineHeight: 20 },
});

const styles = StyleSheet.create({
  flex: { flex: 1, backgroundColor: colors.paper },
  page: { width: '100%', maxWidth: 660, alignSelf: 'center', gap: 12, paddingTop: 14 },
  heading: { color: colors.ink, fontFamily: fonts.title, fontSize: 25, lineHeight: 31 },
  subheading: { color: colors.ink, fontFamily: fonts.strong, fontSize: 17.5, lineHeight: 23 },
  copy: { color: colors.muted, fontFamily: fonts.body, fontSize: 14.5, lineHeight: 21 },
  banner: {
    flexDirection: 'row',
    alignItems: 'flex-start',
    gap: 8,
    padding: 12,
    borderRadius: 12,
  },
  bannerError: { backgroundColor: '#FDF1EE' },
  bannerSuccess: { backgroundColor: '#EAF4EF' },
  bannerInfo: { backgroundColor: '#EEF1EF' },
  alert: { flex: 1, color: colors.clay, fontFamily: fonts.strong, fontSize: 14, lineHeight: 19 },
  card: {
    padding: 16,
    gap: 10,
    borderRadius: 14,
    backgroundColor: colors.surface,
    shadowColor: '#000',
    shadowOpacity: 0.035,
    shadowRadius: 8,
    shadowOffset: { width: 0, height: 2 },
  },
  studioCard: { borderWidth: 1, borderColor: colors.border, borderRadius: 16, shadowOpacity: 0 },
  studioHeading: { fontFamily: fonts.title, fontSize: 22, lineHeight: 29, color: colors.forest },
  cardAccent: { backgroundColor: colors.surfaceSoft },
  action: {
    maxWidth: '100%',
    minHeight: 46,
    minWidth: 44,
    paddingHorizontal: 16,
    paddingVertical: 11,
    borderRadius: 12,
    backgroundColor: colors.forest,
    alignItems: 'center',
    justifyContent: 'center',
  },
  compactAction: { minHeight: 44, paddingHorizontal: 13, paddingVertical: 7, borderRadius: 10 },
  secondary: { backgroundColor: colors.surfaceSoft },
  danger: { backgroundColor: colors.clay },
  actionText: { fontFamily: fonts.strong, color: colors.surface, fontSize: 15, textAlign: 'center' },
  compactActionText: { fontSize: 13.5 },
  secondaryText: { color: colors.forest },
  dangerText: { color: colors.surface },
  inactive: { opacity: 0.55 },
  field: { gap: 5 },
  label: { color: colors.ink, fontFamily: fonts.strong, fontSize: 13.5 },
  inputWrap: {
    flexDirection: 'row',
    alignItems: 'center',
    borderWidth: StyleSheet.hairlineWidth,
    borderColor: colors.border,
    borderRadius: 12,
    backgroundColor: colors.paper,
    paddingHorizontal: 13,
    minHeight: 46,
  },
  inputWrapError: { borderColor: colors.clay, borderWidth: 1 },
  inputInner: {
    flex: 1,
    paddingVertical: 10,
    color: colors.ink,
    fontFamily: fonts.body,
    fontSize: 15.5,
  },
  inputMultiline: { minHeight: 82, textAlignVertical: 'top' },
  fieldError: { color: colors.clay, fontFamily: fonts.body, fontSize: 13 },
  chipRow: { gap: 6, paddingVertical: 2 },
  chip: {
    minHeight: 33,
    paddingHorizontal: 10,
    justifyContent: 'center',
    borderRadius: 999,
    backgroundColor: colors.surface,
    borderWidth: StyleSheet.hairlineWidth,
    borderColor: colors.border,
  },
  chipSelected: { backgroundColor: colors.forest, borderColor: colors.forest },
  chipText: { fontFamily: fonts.strong, fontSize: 12.5, color: colors.ink },
  chipTextSelected: { color: colors.surface },
  badge: {
    paddingHorizontal: 10,
    paddingVertical: 4,
    borderRadius: 999,
    backgroundColor: colors.paper,
    alignSelf: 'flex-start',
  },
  badgeForest: { backgroundColor: '#E4F2EC' },
  badgeClay: { backgroundColor: '#FCECE8' },
  badgeText: { fontFamily: fonts.strong, fontSize: 12, color: colors.muted },
  badgeTextForest: { color: colors.forest },
  badgeTextClay: { color: colors.clay },
  stepHeader: { gap: 4, paddingBottom: 8, borderBottomWidth: StyleSheet.hairlineWidth, borderBottomColor: colors.border },
  stepKicker: { fontFamily: fonts.strong, fontSize: 11.5, letterSpacing: 0.8, color: colors.forest },
  statGrid: { flexDirection: 'row', flexWrap: 'wrap', gap: 10 },
  statCard: {
    flexGrow: 1,
    minWidth: '46%',
    padding: 15,
    borderRadius: 14,
    backgroundColor: colors.surface,
    shadowColor: '#000',
    shadowOpacity: 0.035,
    shadowRadius: 6,
    shadowOffset: { width: 0, height: 2 },
    gap: 3,
  },
  statValue: { fontFamily: fonts.strong, fontSize: 22, color: colors.ink },
  statLabel: { fontFamily: fonts.body, fontSize: 13, color: colors.muted },
  modalBackdrop: {
    flex: 1,
    backgroundColor: 'rgba(23, 35, 30, 0.48)',
    justifyContent: 'center',
    padding: 20,
  },
  modalCardWrap: { width: '100%', maxWidth: 460, alignSelf: 'center' },
  modalCard: {
    backgroundColor: colors.surface,
    borderRadius: 18,
    padding: 20,
    gap: 12,
  },
  sheetWrap: { width: '100%', maxWidth: 540, alignSelf: 'center', maxHeight: '88%' },
  sheetCard: {
    backgroundColor: colors.surface,
    borderRadius: 18,
    padding: 18,
    gap: 12,
    borderWidth: StyleSheet.hairlineWidth,
    borderColor: colors.border,
  },
  sheetScroll: { maxHeight: 500 },
  sheetBody: { gap: 12, paddingBottom: 8 },
  searchWrap: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 8,
    backgroundColor: colors.surface,
    borderRadius: 12,
    paddingHorizontal: 13,
    height: 44,
    borderWidth: StyleSheet.hairlineWidth,
    borderColor: colors.border,
  },
  searchInput: {
    flex: 1,
    color: colors.ink,
    fontFamily: fonts.body,
    fontSize: 14.5,
    paddingVertical: 8,
  },
  detailRow: {
    flexDirection: 'row',
    justifyContent: 'space-between',
    alignItems: 'center',
    gap: 10,
    paddingVertical: 4,
  },
  detailLabel: { maxWidth: '48%', flexShrink: 1, color: colors.muted, fontFamily: fonts.body, fontSize: 13.5 },
  detailValue: { color: colors.ink, fontFamily: fonts.strong, fontSize: 13.5, textAlign: 'right', flexShrink: 1 },
  detailRight: { flexShrink: 1, alignItems: 'flex-end' },
  sectionHeader: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: 10,
    paddingTop: 4,
  },
  loading: { paddingVertical: 24 },
});
