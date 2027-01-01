import { StudioRow, studioTitle } from './studio';
import { StudioState } from './studio-parts';
import Feather from '@expo/vector-icons/Feather';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { router } from 'expo-router';
import { type ComponentRef, useRef, useState } from 'react';
import { deleteAvatarPhoto, pickAndUploadAvatar } from './avatar';
import { Linking, Modal, Platform, Pressable, ScrollView, StyleSheet, Switch, Text, TextInput, View } from 'react-native';
import { catalogOrigin } from '@/api/catalog';
import type {
  ActiveSessionItem,
  CustomerProfile,
  NotificationItem,
  PrivacyCenter,
} from '@/api/customer';
import { WorkspaceError, workspaceRequest } from '@/api/workspace';
import {
  GoogleSignInCancelledError,
  refreshGoogleFirebaseIdToken,
  signInWithGoogleFirebase,
} from '@/platform/google-auth';
import { hapticError, hapticLight, hapticSuccess } from '@/platform/haptics';
import { registerNativePushToken } from '@/platform/notifications';
import { clearGrowthHistory } from '@/platform/storage';
import { colors, fonts } from '@/ui/theme';
import { supportedLanguages, type SupportedLanguage, translate } from '@/i18n';
import { useAccount, useWorkspaceQuery } from './session';
import {
  AccountAvatar,
  Action,
  Alert,
  Card,
  ChipBar,
  ConfirmActionModal,
  Copy,
  Field,
  ReadResult,
  SheetModal,
  SiteAction,
  StatusBadge,
  Subheading,
  workspaceStyles,
} from './ui';

function suggestUsernameFromGoogle(email?: string, displayName?: string): string {
  const raw = (email ? email.split('@')[0] : displayName) || 'weevcraft';
  let clean = raw.toLowerCase().replace(/[^a-z0-9_]/g, '_').replace(/^_+/, '');
  if (!/^[a-z]/.test(clean)) clean = `w_${clean}`;
  return clean.slice(0, 28);
}

export function SignInView({ initialResetToken = '', initialOobCode = '' }: { initialResetToken?: string; initialOobCode?: string } = {}) {
  const { signIn, adoptSession, guestCartToken, sessionNotice, preferredLanguage, setPreferredLanguage } = useAccount();
  const [mode, setMode] = useState<'login' | 'register' | 'reset'>(initialResetToken || initialOobCode ? 'reset' : 'login');
  const [identifier, setIdentifier] = useState('');
  const [password, setPassword] = useState('');
  const [showPassword, setShowPassword] = useState(false);
  const [busy, setBusy] = useState(false);
  const [googleBusy, setGoogleBusy] = useState(false);
  const [error, setError] = useState('');
  const passwordRef = useRef<ComponentRef<typeof TextInput>>(null);

  const [googleSignupOpen, setGoogleSignupOpen] = useState(false);
  const [googleToken, setGoogleToken] = useState('');
  const [googleEmail, setGoogleEmail] = useState('');
  const [googleUsername, setGoogleUsername] = useState('');
  const [googleAccepted, setGoogleAccepted] = useState(false);
  const [googleSignupErr, setGoogleSignupErr] = useState('');
  const [googlePolicy, setGooglePolicy] = useState<LegalPolicyKind | null>(null);

  const [googleLinkOpen, setGoogleLinkOpen] = useState(false);
  const [linkPassword, setLinkPassword] = useState('');
  const [linkErr, setLinkErr] = useState('');

  const [dismissed,setDismissed]=useState(false);
  if (!dismissed && sessionNotice && /session (ended|expired)/i.test(sessionNotice)) {
    return <StudioState icon="lock" title="Sign in again" body={sessionNotice} action="Back to sign in" onPress={()=>setDismissed(true)}/>;
  }
  if (mode === 'register') {
    return <RegisterView onBack={() => setMode('login')} />;
  }
  if (mode === 'reset') {
    return <PasswordResetView initialToken={initialResetToken} initialOobCode={initialOobCode} onBack={() => setMode('login')} />;
  }

  const exchangeGoogleSession = async (opts: {
    idToken: string;
    username?: string;
    acceptedTerms?: boolean;
    linkPassword?: string;
  }) => {
    const headers: Record<string, string> = {};
    if (guestCartToken) headers['X-Weevcrafts-Guest-Cart'] = guestCartToken;
    const payload = await workspaceRequest('/auth/firebase/session', {
      method: 'POST',
      headers,
      body: {
        id_token: opts.idToken,
        username: opts.username ?? '',
        accepted_terms: opts.acceptedTerms === true,
        link_password: opts.linkPassword ?? '',
      },
    });
    await adoptSession(payload);
  };

  const startGoogleSignIn = async () => {
    if (busy || googleBusy) return;
    setGoogleBusy(true);
    setError('');
    setGoogleSignupErr('');
    setLinkErr('');
    try {
      const result = await signInWithGoogleFirebase();
      setGoogleToken(result.idToken);
      setGoogleEmail(result.email ?? '');
      setGoogleUsername(suggestUsernameFromGoogle(result.email, result.displayName));
      try {
        await exchangeGoogleSession({ idToken: result.idToken, acceptedTerms: false });
        hapticSuccess();
      } catch (err) {
        if (err instanceof WorkspaceError) {
          if (err.code === 'TERMS_REQUIRED' || err.code === 'USERNAME_REQUIRED') {
            setGoogleAccepted(false);
            setGoogleSignupOpen(true);
            return;
          }
          if (err.code === 'LINK_REQUIRED') {
            setLinkPassword('');
            setGoogleLinkOpen(true);
            return;
          }
          if (err.code === 'FIREBASE_UNAVAILABLE') {
            setError('Google sign-in is not enabled on this server. Sign in with your username/email and password.');
            return;
          }
        }
        throw err;
      }
    } catch (cause) {
      if (cause instanceof GoogleSignInCancelledError) return;
      hapticError();
      setError((cause as Error).message);
    } finally {
      setGoogleBusy(false);
    }
  };

  const completeGoogleSignup = async () => {
    if (googleBusy) return;
    if (!googleAccepted) {
      setGoogleSignupErr('Please accept the Terms of Service and Privacy Policy.');
      return;
    }
    setGoogleBusy(true);
    setGoogleSignupErr('');
    try {
      const freshToken = (await refreshGoogleFirebaseIdToken()) || googleToken;
      await exchangeGoogleSession({
        idToken: freshToken,
        username: googleUsername.trim().toLowerCase(),
        acceptedTerms: true,
      });
      setGoogleSignupOpen(false);
      hapticSuccess();
    } catch (cause) {
      hapticError();
      setGoogleSignupErr((cause as Error).message);
    } finally {
      setGoogleBusy(false);
    }
  };

  const completeGoogleLink = async () => {
    if (googleBusy || !linkPassword) return;
    setGoogleBusy(true);
    setLinkErr('');
    try {
      const freshToken = (await refreshGoogleFirebaseIdToken()) || googleToken;
      await exchangeGoogleSession({
        idToken: freshToken,
        linkPassword,
      });
      setGoogleLinkOpen(false);
      setLinkPassword('');
      hapticSuccess();
    } catch (cause) {
      hapticError();
      setLinkErr((cause as Error).message);
    } finally {
      setGoogleBusy(false);
    }
  };

  const submit = async () => {
    if (busy || !identifier.trim() || !password) return;
    setBusy(true);
    setError('');
    try {
      await signIn(identifier, password);
      hapticSuccess();
      setPassword('');
    } catch (cause) {
      hapticError();
      setError((cause as Error).message);
    } finally {
      setBusy(false);
    }
  };

  return (
    <>
      <Card>
        <Text style={workspaceStyles.emphasis}>Language</Text>
        <ChipBar
          value={preferredLanguage}
          onChange={(value) => void setPreferredLanguage(value as SupportedLanguage)}
          options={supportedLanguages.map((item) => ({ label: item.nativeLabel, value: item.value }))}
        />
      </Card>
      <Card>
        <Text accessibilityRole="header" style={studioTitle}>Welcome back</Text><Copy>Sign in to Weevcrafts</Copy>
        <Copy>Shop handcrafted goods or open your artisan studio.</Copy>
        <Alert>{error || sessionNotice}</Alert>
        <Field
          label="Username or email"
          value={identifier}
          onChangeText={(v) => {
            setIdentifier(v);
            if (error) setError('');
          }}
          editable={!busy && !googleBusy}
          autoCapitalize="none"
          autoCorrect={false}
          autoComplete="username"
          returnKeyType="next"
          onSubmitEditing={() => passwordRef.current?.focus()}
        />
        <Field
          ref={passwordRef}
          label="Password"
          value={password}
          onChangeText={(v) => {
            setPassword(v);
            if (error) setError('');
          }}
          editable={!busy && !googleBusy}
          autoComplete="current-password"
          secureTextEntry={!showPassword}
          returnKeyType="go"
          onSubmitEditing={() => {
            void submit();
          }}
          rightAccessory={
            <Pressable
              accessibilityRole="button"
              accessibilityLabel={showPassword ? 'Hide password' : 'Show password'}
              onPress={() => setShowPassword(!showPassword)}
              style={{ minWidth: 44, minHeight: 44, alignItems: 'center', justifyContent: 'center' }}
            >
              <Feather name={showPassword ? 'eye-off' : 'eye'} size={18} color={colors.muted} />
            </Pressable>
          }
        />
        <Action
          label={busy ? 'Signing in…' : 'Sign in'}
          onPress={() => {
            void submit();
          }}
          disabled={busy || googleBusy || !identifier.trim() || !password}
        />

        <View style={authStyles.dividerRow}>
          <View style={authStyles.dividerLine} />
          <Text style={authStyles.dividerLabel}>or</Text>
          <View style={authStyles.dividerLine} />
        </View>

        <Pressable
          accessibilityRole="button"
          accessibilityLabel="Continue with Google"
          accessibilityState={{ disabled: busy || googleBusy }}
          disabled={busy || googleBusy}
          onPress={() => {
            hapticLight();
            void startGoogleSignIn();
          }}
          style={({ pressed }) => [
            authStyles.googleButton,
            (pressed || busy || googleBusy) && { opacity: 0.65 },
          ]}
        >
          <View style={authStyles.googleBadge}>
            <Text style={authStyles.googleBadgeText}>G</Text>
          </View>
          <Text style={authStyles.googleButtonText}>
            {googleBusy ? 'Connecting with Google…' : 'Continue with Google'}
          </Text>
        </Pressable>
      </Card>
      <View style={[workspaceStyles.row, { justifyContent: 'space-between' }]}>
        <Action label="Create account" secondary compact onPress={() => setMode('register')} />
        <Action label="Reset password" secondary compact onPress={() => setMode('reset')} />
      </View>
      <View style={[workspaceStyles.row, { justifyContent: 'center', paddingTop: 6, gap: 16 }]}>
        <Pressable accessibilityRole="button" onPress={() => void Linking.openURL(catalogOrigin() + '/privacy')}>
          <Text style={workspaceStyles.muted}>Privacy Policy</Text>
        </Pressable>
        <Pressable accessibilityRole="button" onPress={() => void Linking.openURL(catalogOrigin() + '/terms')}>
          <Text style={workspaceStyles.muted}>Terms</Text>
        </Pressable>
        <Pressable accessibilityRole="button" onPress={() => router.push('/policies')}>
          <Text style={workspaceStyles.muted}>Help & FAQ</Text>
        </Pressable>
      </View>

      <SheetModal
        visible={googleSignupOpen}
        title="Choose a username"
        subtitle={googleEmail ? `Google account: ${googleEmail}` : undefined}
        onClose={() => setGoogleSignupOpen(false)}
      >
        <Alert>{googleSignupErr}</Alert>
        <Field
          label="Choose a username"
          hint="3–32 characters, starting with a letter (letters, digits, underscores)"
          value={googleUsername}
          onChangeText={setGoogleUsername}
          autoCapitalize="none"
          autoCorrect={false}
        />
        <View style={[workspaceStyles.row, { paddingVertical: 6, alignItems: 'flex-start' }]}>
          <Pressable
            accessibilityRole="checkbox"
            accessibilityLabel="I agree to the WeevCrafts Terms of Service and Privacy Policy"
            accessibilityState={{ checked: googleAccepted }}
            hitSlop={8}
            onPress={() => {
              hapticLight();
              setGoogleAccepted(!googleAccepted);
            }}
            style={{ paddingTop: 2 }}
          >
            <Feather name={googleAccepted ? 'check-square' : 'square'} size={20} color={colors.forest} />
          </Pressable>
          <Text style={[workspaceStyles.muted, { flex: 1 }]}>
            <Text onPress={() => { hapticLight(); setGoogleAccepted(!googleAccepted); }}>
              I agree to the WeevCrafts{' '}
            </Text>
            <Text accessibilityRole="link" onPress={() => { hapticLight(); setGooglePolicy('terms'); }} style={authStyles.legalLink}>
              Terms of Service
            </Text>
            <Text onPress={() => { hapticLight(); setGoogleAccepted(!googleAccepted); }}> and </Text>
            <Text accessibilityRole="link" onPress={() => { hapticLight(); setGooglePolicy('privacy'); }} style={authStyles.legalLink}>
              Privacy Policy
            </Text>
            <Text onPress={() => { hapticLight(); setGoogleAccepted(!googleAccepted); }}>.</Text>
          </Text>
        </View>
        <Action
          label={googleBusy ? 'Creating account…' : 'Create account'}
          disabled={googleBusy || !googleUsername.trim() || !googleAccepted}
          onPress={() => void completeGoogleSignup()}
        />
      </SheetModal>

      <SheetModal
        visible={googleLinkOpen}
        title="Connect Google"
        subtitle="Enter your current WeevCrafts password once to link Google sign-in."
        onClose={() => setGoogleLinkOpen(false)}
      >
        <Alert>{linkErr}</Alert>
        <Field
          label="Current WeevCrafts password"
          value={linkPassword}
          onChangeText={setLinkPassword}
          secureTextEntry
        />
        <Action
          label={googleBusy ? 'Connecting…' : 'Connect account securely'}
          disabled={googleBusy || !linkPassword}
          onPress={() => void completeGoogleLink()}
        />
      </SheetModal>

      <LegalPolicyModal policy={googlePolicy} onClose={() => setGooglePolicy(null)} />
    </>
  );
}

const LEGAL_POLICIES = {
  terms: {
    title: 'Terms of Service',
    sections: [
      {
        heading: 'Using the marketplace',
        body: 'Customers provide accurate account details and use the marketplace lawfully. Makers provide honest product information and fulfilment updates.',
      },
      {
        heading: 'Craft and product claims',
        body: 'Listings should describe materials, origin, dimensions and care accurately.',
      },
      {
        heading: 'Questions and disputes',
        body: 'Start with customer care so we can understand the situation and help the relevant parties.',
      },
    ],
  },
  privacy: {
    title: 'Privacy Policy',
    sections: [
      {
        heading: 'What we use',
        body: 'Account, delivery, order and preference information helps us provide the service. Support teams only receive the context they need.',
      },
      {
        heading: 'Your profile',
        body: 'We save your name and phone number as account details. A profile photo is optional and stays private to your signed-in account. You can replace or remove it from Profile.',
      },
      {
        heading: 'Account sign-in',
        body: 'Google Firebase processes Google sign-in for customers and sellers and may also process account email and password sign-in. Your email and sign-in profile name are shared with this identity service. Profile phone numbers, private photos and commerce records remain in our application storage.',
      },
      {
        heading: 'Optional browser services',
        body: 'Browser notifications require your permission and use a private delivery token to send generic account-update notices. You can disable them from Notifications. Optional Firebase performance diagnostics collect technical page, device and network information only after you enable them for a visit; we do not add your name, email, phone or order details to diagnostics.',
      },
      {
        heading: 'Account deletion',
        body: 'Deletion clears your profile phone and photo and removes saved account details. Order, payment and consent history may be retained under the applicable record-retention requirements.',
      },
      {
        heading: 'Your choices',
        body: 'Visit privacy preferences to review communication choices or request access, correction or deletion.',
      },
      {
        heading: 'Questions or grievances',
        body: 'Contact our team with a privacy question and we will route it correctly.',
      },
    ],
  },
} as const;

type LegalPolicyKind = keyof typeof LEGAL_POLICIES;

function LegalPolicyModal({
  policy,
  onClose,
}: {
  policy: LegalPolicyKind | null;
  onClose: () => void;
}) {
  if (!policy) return null;
  const doc = LEGAL_POLICIES[policy];
  return (
    <Modal visible transparent animationType="fade" onRequestClose={onClose}>
      <View style={authStyles.modalBackdrop}>
        <View style={authStyles.modalCard}>
          <View style={[workspaceStyles.between, { alignItems: 'center' }]}>
            <Subheading>{doc.title}</Subheading>
            <Pressable
              accessibilityRole="button"
              accessibilityLabel={`Close ${doc.title}`}
              onPress={() => {
                hapticLight();
                onClose();
              }}
              hitSlop={10}
              style={authStyles.modalCloseIcon}
            >
              <Feather name="x" size={20} color={colors.muted} />
            </Pressable>
          </View>
          <ScrollView style={authStyles.modalScroll} contentContainerStyle={authStyles.modalBody}>
            {doc.sections.map((section) => (
              <View key={section.heading} style={authStyles.policySection}>
                <Text style={authStyles.policyHeading}>{section.heading}</Text>
                <Copy>{section.body}</Copy>
              </View>
            ))}
          </ScrollView>
          <Action
            label="Close"
            onPress={() => {
              hapticLight();
              onClose();
            }}
          />
        </View>
      </View>
    </Modal>
  );
}

function RegisterView({ onBack }: { onBack: () => void }) {
  const { adoptSession, guestCartToken } = useAccount();
  const [username, setUsername] = useState('');
  const [displayName, setDisplayName] = useState('');
  const [email, setEmail] = useState('');
  const [phone, setPhone] = useState('');
  const [password, setPassword] = useState('');
  const [confirm, setConfirm] = useState('');
  const [accepted, setAccepted] = useState(false);
  const [activePolicy, setActivePolicy] = useState<LegalPolicyKind | null>(null);

  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');

  const submit = async () => {
    if (busy) return;
    if (password.length < 12) {
      setError('Password must be at least 12 characters.');
      return;
    }
    if (password !== confirm) {
      setError('Passwords do not match.');
      return;
    }
    if (!accepted) {
      setError('Please accept the Terms of Service and Privacy Policy.');
      return;
    }
    setBusy(true);
    setError('');
    try {
      const headers: Record<string, string> = {};
      if (guestCartToken) headers['X-Weevcrafts-Guest-Cart'] = guestCartToken;
      const body: Record<string, unknown> = {
        account_role: 'customer',
        username: username.trim().toLowerCase(),
        display_name: displayName.trim(),
        email: email.trim(),
        phone: phone.trim(),
        whatsapp_same_as_phone: true,
        password,
        confirm_password: confirm,
        accepted_terms: true,
      };
      const payload = await workspaceRequest('/auth/register', { method: 'POST', headers, body });
      await adoptSession(payload);
      hapticSuccess();
    } catch (e) {
      hapticError();
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  return (
    <>
      <Action label="Back to sign in" secondary onPress={onBack} />
      <Card>
        <Text style={studioTitle}>Create account</Text><Copy>Create a shopping account. Existing sellers can sign in to open their studio.</Copy>
        <Alert>{error}</Alert>
        <Field label="Username" value={username} onChangeText={setUsername} autoCapitalize="none" autoCorrect={false} />
        <Field label="Full name" value={displayName} onChangeText={setDisplayName} />
        <Field label="Email" value={email} onChangeText={setEmail} autoCapitalize="none" keyboardType="email-address" />
        <Field label="Phone number" value={phone} onChangeText={setPhone} keyboardType="phone-pad" />

        <Field
          label="Password"
          hint="Minimum 12 characters"
          value={password}
          onChangeText={setPassword}
          secureTextEntry
        />
        <Field label="Confirm password" value={confirm} onChangeText={setConfirm} secureTextEntry />

        <View style={[workspaceStyles.row, { paddingVertical: 6, alignItems: 'flex-start' }]}>
          <Pressable
            accessibilityRole="checkbox"
            accessibilityLabel="I agree to the WeevCrafts Terms of Service and Privacy Policy"
            accessibilityState={{ checked: accepted }}
            hitSlop={8}
            onPress={() => {
              hapticLight();
              setAccepted(!accepted);
            }}
            style={{ paddingTop: 2 }}
          >
            <Feather name={accepted ? 'check-square' : 'square'} size={20} color={colors.forest} />
          </Pressable>
          <Text style={[workspaceStyles.muted, { flex: 1 }]}>
            <Text
              onPress={() => {
                hapticLight();
                setAccepted(!accepted);
              }}
            >
              I agree to the WeevCrafts{' '}
            </Text>
            <Text
              accessibilityRole="link"
              onPress={() => {
                hapticLight();
                setActivePolicy('terms');
              }}
              style={authStyles.legalLink}
            >
              Terms of Service
            </Text>
            <Text
              onPress={() => {
                hapticLight();
                setAccepted(!accepted);
              }}
            >
              {' '}
              and{' '}
            </Text>
            <Text
              accessibilityRole="link"
              onPress={() => {
                hapticLight();
                setActivePolicy('privacy');
              }}
              style={authStyles.legalLink}
            >
              Privacy Policy
            </Text>
            <Text
              onPress={() => {
                hapticLight();
                setAccepted(!accepted);
              }}
            >
              .
            </Text>
          </Text>
        </View>

        <Action
          label={busy ? 'Creating account…' : 'Create account'}
          disabled={busy || !username.trim() || !email.trim() || !password || !accepted}
          onPress={() => {
            void submit();
          }}
        />
      </Card>
      <LegalPolicyModal policy={activePolicy} onClose={() => setActivePolicy(null)} />
    </>
  );
}

export function PasswordResetView({ initialToken = '', initialOobCode = '', onBack }: { initialToken?: string; initialOobCode?: string; onBack: () => void }) {
  const [step, setStep] = useState<'request' | 'confirm'>(initialToken || initialOobCode ? 'confirm' : 'request');
  const [email, setEmail] = useState('');
  const [token, setToken] = useState(initialToken);
  const [oobCode, setOobCode] = useState(initialOobCode);
  const [password, setPassword] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [done, setDone] = useState('');

  const requestReset = async () => {
    setBusy(true);
    setError('');
    try {
      await workspaceRequest('/auth/password-reset/request', { method: 'POST', body: { email: email.trim() } });
      setDone('If that email is registered, reset or password setup instructions have been sent.');
      setStep('confirm');
      hapticSuccess();
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  const confirmReset = async () => {
    if (password.length < 12) {
      setError('New password must be at least 12 characters.');
      return;
    }
    setBusy(true);
    setError('');
    try {
      await workspaceRequest('/auth/password-reset/confirm', {
        method: 'POST',
        body: {
          ...(token.trim() ? { token: token.trim() } : {}),
          ...(oobCode.trim() ? { oob_code: oobCode.trim() } : {}),
          password,
        },
      });
      setDone('Password updated. You can sign in now.');
      hapticSuccess();
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  const hasCodeOrToken = Boolean(token.trim() || oobCode.trim());

  return (
    <>
      <Action label="Back to sign in" secondary onPress={onBack} />
      <Card>
        <Text style={studioTitle}>{step==='request'?'Reset password':'Set new password'}</Text>
        <Alert>{error}</Alert>
        <Alert tone="success">{done}</Alert>
        {step === 'request' ? (
          <>
            <Field label="Account email" value={email} onChangeText={setEmail} autoCapitalize="none" keyboardType="email-address" />
            <Action label={busy ? 'Sending…' : 'Send reset link'} disabled={busy || !email.trim()} onPress={() => void requestReset()} />
            <Action label="I already have a reset token" secondary onPress={() => setStep('confirm')} />
          </>
        ) : (
          <>
            {oobCode && !token ? (
              <Field label="Verification code" value={oobCode} onChangeText={setOobCode} autoCapitalize="none" />
            ) : (
              <Field label="Reset token" value={token} onChangeText={setToken} autoCapitalize="none" />
            )}
            <Field label="New password (min 12 chars)" value={password} onChangeText={setPassword} secureTextEntry />
            <Action label={busy ? 'Updating…' : 'Confirm new password'} disabled={busy || !hasCodeOrToken || !password} onPress={() => void confirmReset()} />
          </>
        )}
      </Card>
    </>
  );
}

export function ProfileAndSecurityScreen() {
  const { account, avatarVersion, bumpAvatarVersion, request, refreshSession, signOut, preferredLanguage, setPreferredLanguage } = useAccount();
  const client = useQueryClient();
  const seller = account?.role === 'seller';
  const profilePath = seller
    ? '/seller/account'
    : account?.role === 'customer'
      ? '/customer/profile'
      : '/ops/profile';
  const [panel, setPanel] = useState<'profile' | 'password' | null>(null);
  const profileQuery = useWorkspaceQuery<CustomerProfile>(profilePath, !!account);

  const [displayName, setDisplayName] = useState<string | null>(null);
  const [phone, setPhone] = useState<string | null>(null);
  const [language, setLanguage] = useState<SupportedLanguage | null>(null);
  const [currentPassword, setCurrentPassword] = useState('');
  const [newPassword, setNewPassword] = useState('');
  const [confirmPassword, setConfirmPassword] = useState('');
  const [showCurrentPassword, setShowCurrentPassword] = useState(false);
  const [showNewPassword, setShowNewPassword] = useState(false);
  const [showConfirmPassword, setShowConfirmPassword] = useState(false);
  const [notice, setNotice] = useState('');
  const [error, setError] = useState('');

  const effectiveDisplayName = displayName ?? profileQuery.data?.display_name ?? account?.displayName ?? '';
  const effectivePhone = phone ?? profileQuery.data?.phone ?? account?.phone ?? '';
  const effectiveLanguage = language ?? (profileQuery.data?.language === 'hi' || profileQuery.data?.language === 'te' ? profileQuery.data.language : preferredLanguage);
  const hasPassword = profileQuery.data?.has_password ?? account?.hasPassword ?? true;

  const removeAvatar = async () => {
    setError('');
    setNotice('');
    try {
      await deleteAvatarPhoto(profilePath, request);
      hapticSuccess();
      setNotice('Profile photo removed.');
      bumpAvatarVersion();
      await refreshSession();
      await client.invalidateQueries({ queryKey: ['workspace', account?.generation, profilePath] });
    } catch (e) {
      hapticError();
      setError((e as Error).message);
    }
  };

  const saveProfile = useMutation({
    mutationFn: () =>
      request(profilePath, {
        method: 'PATCH',
        body: { display_name: effectiveDisplayName.trim(), phone: effectivePhone.trim(), language: effectiveLanguage },
      }),
    onSuccess: async () => {
      hapticSuccess();
      setNotice(translate('profileSaved', effectiveLanguage));
      setError('');
      await setPreferredLanguage(effectiveLanguage);
      await refreshSession();
      await client.invalidateQueries({ queryKey: ['workspace', account?.generation, profilePath] });
    },
    onError: (e: Error) => {
      hapticError();
      setError(e.message);
    },
  });

  const uploadAvatar = async () => {
    setError('');
    setNotice('');
    try {
      const outcome = await pickAndUploadAvatar(profilePath, request);
      if (outcome === 'uploaded') {
        hapticSuccess();
        setNotice('Profile photo updated.');
        bumpAvatarVersion();
        await refreshSession();
        await client.invalidateQueries({ queryKey: ['workspace', account?.generation, profilePath] });
      }
    } catch (e) {
      hapticError();
      setError((e as Error).message);
    }
  };

  const changePassword = useMutation({
    mutationFn: () =>
      request('/auth/password', {
        method: 'POST',
        body: {
          ...(hasPassword ? { current_password: currentPassword } : {}),
          new_password: newPassword,
          confirm_password: confirmPassword,
        },
      }),
    onSuccess: async () => {
      hapticSuccess();
      setCurrentPassword('');
      setNewPassword('');
      setConfirmPassword('');
      await signOut();
    },
    onError: (e: Error) => {
      hapticError();
      setError(e.message);
    },
  });

  return (
    <>
      <Alert>{error}</Alert>
      <Alert tone="success">{notice}</Alert>
      {seller ? <>
        <Card><Subheading>{account.displayName || 'Account'}</Subheading><Copy>{account.email}</Copy></Card>
        <Card>
          <StudioRow icon="user" label="My profile" onPress={()=>setPanel('profile')}/>
          <StudioRow icon="lock" label={hasPassword ? 'Change password' : 'Set a password'} onPress={()=>setPanel('password')}/>
          <StudioRow icon="smartphone" label="Devices & sessions" onPress={()=>router.push('/workspace/sessions')}/>
          <StudioRow icon="shield" label="Privacy centre" onPress={()=>router.push('/workspace/privacy')}/>
        </Card>
      </> : null}
      {!seller || panel==='profile' ? (
        <ReadResult query={profileQuery}>
          {(p) => {
            const hasAvatarPhoto = Boolean(p.has_avatar || account?.hasAvatar);
            return (
              <Card>
                <Subheading>{seller ? 'My profile' : 'Profile details'}</Subheading>
                <View style={{ flexDirection: 'row', alignItems: 'center', gap: 14 }}>
                  <AccountAvatar
                    role={account?.role}
                    hasAvatar={hasAvatarPhoto}
                    displayName={effectiveDisplayName}
                    avatarVersion={avatarVersion}
                    token={account?.token}
                    size={68}
                    showEditBadge
                    accessibilityLabel="Upload profile photo"
                    onPress={() => void uploadAvatar()}
                  />
                  <View style={{ flex: 1, gap: 4 }}>
                    <Text style={{ fontFamily: fonts.strong, fontSize: 17, color: colors.ink }} numberOfLines={1}>
                      {effectiveDisplayName || (p.username ? `@${p.username}` : 'Account')}
                    </Text>
                    <Text style={workspaceStyles.muted} numberOfLines={1} ellipsizeMode="middle">
                      {p.email}
                    </Text>
                    <View style={{ flexDirection: 'row', alignItems: 'center', flexWrap: 'wrap', gap: 10 }}>
                      <StatusBadge status={p.email_verified ? 'Verified' : 'Unverified'} tone={p.email_verified ? 'forest' : 'muted'} />
                      <Pressable
                        accessibilityRole="button"
                        onPress={() => {
                          hapticLight();
                          void uploadAvatar();
                        }}
                        style={({ pressed }) => [pressed && { opacity: 0.7 }]}
                      >
                        <Text style={{ fontFamily: fonts.strong, fontSize: 13.5, color: colors.forest }}>Change photo</Text>
                      </Pressable>
                      {hasAvatarPhoto ? (
                        <Pressable
                          accessibilityRole="button"
                          onPress={() => {
                            hapticLight();
                            void removeAvatar();
                          }}
                          style={({ pressed }) => [pressed && { opacity: 0.7 }]}
                        >
                          <Text style={{ fontFamily: fonts.strong, fontSize: 13, color: colors.clay }}>Remove</Text>
                        </Pressable>
                      ) : null}
                    </View>
                  </View>
                </View>
                {!p.email_verified ? (
                  <Action
                    label="Send verification email"
                    secondary
                    compact
                    onPress={() => {
                      void request('/auth/email-verification/request', { method: 'POST' })
                        .then(() => setNotice('Verification email sent.'))
                        .catch((e: Error) => setError(e.message));
                    }}
                  />
                ) : null}
                <Field
                  label="Display name"
                  value={effectiveDisplayName}
                  onChangeText={setDisplayName}
                />
                <Field
                  label="Phone (optional)"
                  value={effectivePhone}
                  onChangeText={setPhone}
                  keyboardType="phone-pad"
                  placeholder="+91 98765 43210"
                  hint="Used for delivery and courier updates"
                />
                <Text style={{ color: colors.ink, fontFamily: 'DMSans_600SemiBold', fontSize: 14 }}>{translate('language', effectiveLanguage)}</Text>
                <ChipBar
                  value={effectiveLanguage}
                  onChange={(value) => setLanguage(value as SupportedLanguage)}
                  options={supportedLanguages.map((item) => ({ label: item.nativeLabel, value: item.value }))}
                />
                <Action
                  label={saveProfile.isPending ? 'Saving…' : 'Save profile'}
                  disabled={saveProfile.isPending}
                  onPress={() => saveProfile.mutate()}
                />
              </Card>
            );
          }}
        </ReadResult>
      ) : null}

      {!seller || panel==='password' ? <Card>
        <Subheading>{hasPassword ? 'Change password' : 'Set a password'}</Subheading>
        <Copy>
          {hasPassword
            ? 'Changing your password ends all active sessions across web and mobile.'
            : 'You signed in with Google. Add a password of at least 12 characters so you can also sign in with your email address.'}
        </Copy>
        {hasPassword ? (
          <Field
            label="Current password"
            value={currentPassword}
            onChangeText={setCurrentPassword}
            secureTextEntry={!showCurrentPassword}
            rightAccessory={
              <Pressable
                accessibilityRole="button"
                accessibilityLabel={showCurrentPassword ? 'Hide current password' : 'Show current password'}
                hitSlop={8}
                onPress={() => setShowCurrentPassword((v) => !v)}
              >
                <Feather name={showCurrentPassword ? 'eye-off' : 'eye'} size={18} color={colors.muted} />
              </Pressable>
            }
          />
        ) : null}
        <Field
          label="New password (min 12 chars)"
          value={newPassword}
          onChangeText={setNewPassword}
          secureTextEntry={!showNewPassword}
          rightAccessory={
            <Pressable
              accessibilityRole="button"
              accessibilityLabel={showNewPassword ? 'Hide new password' : 'Show new password'}
              hitSlop={8}
              onPress={() => setShowNewPassword((v) => !v)}
            >
              <Feather name={showNewPassword ? 'eye-off' : 'eye'} size={18} color={colors.muted} />
            </Pressable>
          }
        />
        <Field
          label="Confirm new password"
          value={confirmPassword}
          onChangeText={setConfirmPassword}
          secureTextEntry={!showConfirmPassword}
          rightAccessory={
            <Pressable
              accessibilityRole="button"
              accessibilityLabel={showConfirmPassword ? 'Hide confirm password' : 'Show confirm password'}
              hitSlop={8}
              onPress={() => setShowConfirmPassword((v) => !v)}
            >
              <Feather name={showConfirmPassword ? 'eye-off' : 'eye'} size={18} color={colors.muted} />
            </Pressable>
          }
        />
        <Action
          label={changePassword.isPending ? 'Updating…' : hasPassword ? 'Update password' : 'Set password'}
          disabled={changePassword.isPending || (hasPassword && !currentPassword) || newPassword.length < 12 || newPassword !== confirmPassword}
          onPress={() => changePassword.mutate()}
        />
      </Card> : null}
    </>
  );
}

function routeNotificationLink(linkUrl?: string) {
  if (!linkUrl) return;
  try {
    const parsed = new URL(linkUrl, 'https://weevcrafts.com');
    const p = parsed.pathname;
    if (p.startsWith('/products/')) {
      const slug = decodeURIComponent(p.slice('/products/'.length)).split('/')[0];
      if (slug) router.push({ pathname: '/products/[slug]', params: { slug } });
      return;
    }
    if (p.startsWith('/orders/')) {
      const orderNumber = decodeURIComponent(p.slice('/orders/'.length)).split('/')[0];
      router.push({ pathname: '/workspace/[section]', params: { section: 'orders', ...(orderNumber ? { orderNumber } : {}) } });
      return;
    }
    if (p.startsWith('/seller-admin/orders') || p.startsWith('/seller-admin/fulfillment')) {
      router.push({ pathname: '/workspace/[section]', params: { section: 'fulfillment' } });
      return;
    }
    if (p.startsWith('/seller-admin/earnings')) {
      router.push({ pathname: '/workspace/[section]', params: { section: 'sellerEarnings' } });
      return;
    }
    if (p.startsWith('/makers/')) {
      const id = decodeURIComponent(p.slice('/makers/'.length)).split('/')[0];
      if (id) router.push({ pathname: '/makers/[id]', params: { id } });
      return;
    }
    if (p.startsWith('/admin/support') || p.startsWith('/support-portal')) {
      router.push({ pathname: '/workspace/[section]', params: { section: 'support' } });
    }
  } catch {
    // Ignore unsupported relative paths
  }
}

export function NotificationsScreen() {
  const { account, request, refreshSession } = useAccount();
  const client = useQueryClient();
  const [filter, setFilter] = useState<'all' | 'unread' | 'orders' | 'support'>('all');
  const [before, setBefore] = useState<number | null>(null);
  const [pushMsg, setPushMsg] = useState('');
  const [pushBusy, setPushBusy] = useState(false);
  const [markBusy, setMarkBusy] = useState(false);
  const [prefsBusy, setPrefsBusy] = useState(false);
  const [error, setError] = useState('');

  const query = useWorkspaceQuery<{ unread_count: number; items: NotificationItem[]; next_before?: number }>(
    `/notifications?filter=${filter}${before ? `&before=${before}` : ''}`,
  );
  const pushStatus = useWorkspaceQuery<{ enabled: boolean; device_count: number }>('/push');
  const seller=account?.role==='seller';
  const isCustomer = seller || account?.role === 'customer';
  const [prefs,setPrefs]=useState(false);
  const [detail,setDetail]=useState<NotificationItem|null>(null);
  const path=seller?'/seller/notification-preferences':'/customer/notification-preferences';
  const prefsQuery = useWorkspaceQuery<{ order_updates: boolean; maker_messages: boolean; maker_stories: boolean }>(
    path,
    isCustomer,
  );

  const togglePref = async (key: 'order_updates' | 'maker_messages' | 'maker_stories', nextVal: boolean) => {
    if (!prefsQuery.data || prefsBusy) return;
    setPrefsBusy(true);
    setError('');
    try {
      await request(path, {
        method: 'PUT',
        body: { ...prefsQuery.data, [key]: nextVal },
      });
      hapticSuccess();
      await prefsQuery.refetch();
    } catch (e) {
      hapticError();
      setError((e as Error).message);
    } finally {
      setPrefsBusy(false);
    }
  };

  const enablePush = async () => {
    if (pushBusy) return;
    setPushBusy(true);
    setError('');
    setPushMsg('');
    try {
      const result = await registerNativePushToken();
      if (!result.ok) {
        setPushMsg(result.reason);
        return;
      }
      await request('/push', {
        method: 'POST',
        body: { token: result.token, platform: result.platform, device_id: Platform.OS },
      });
      hapticSuccess();
      setPushMsg('Push notifications enabled for this device.');
      await client.invalidateQueries({ queryKey: ['workspace', account?.generation, '/push'] });
    } catch (e) {
      hapticError();
      setError((e as Error).message);
    } finally {
      setPushBusy(false);
    }
  };

  const markAllRead = async () => {
    if (markBusy) return;
    setMarkBusy(true);
    setError('');
    try {
      await request('/notifications/read', { method: 'POST', body: { all: true } });
      await client.invalidateQueries({ queryKey: ['workspace', account?.generation] });
      await refreshSession();
      hapticSuccess();
    } catch (e) {
      hapticError();
      setError((e as Error).message);
    } finally {
      setMarkBusy(false);
    }
  };

  return (
    <>
      <Alert>{error}</Alert>
      <Alert tone="info">{pushMsg}</Alert>
      {seller ? <Action secondary label={prefs?'Back to notifications':'Alert preferences'} onPress={()=>setPrefs(!prefs)}/> : null}
      <SheetModal title="Notification details" visible={!!detail} onClose={()=>setDetail(null)}>
        {detail ? <><Subheading>{detail.title}</Subheading><Copy>{detail.body}</Copy>
          <Copy>{new Date(detail.created_at).toLocaleString()}</Copy>
          {detail.link_url ? <Action label="Open" onPress={()=>{setDetail(null);routeNotificationLink(detail.link_url);}}/> : null}
        </> : null}
      </SheetModal>
      {!seller || prefs ? <>
      <Card>
        <View style={workspaceStyles.between}>
          <Subheading>Device alerts</Subheading>
          <StatusBadge status={pushStatus.data?.enabled ? 'enabled' : 'disabled'} />
        </View>
        <View style={workspaceStyles.row}>
          <Action
            label={pushBusy ? 'Enabling…' : 'Enable push alerts'}
            compact
            disabled={pushBusy}
            onPress={() => void enablePush()}
          />
          <Action
            label={markBusy ? 'Updating…' : 'Mark all read'}
            secondary
            compact
            disabled={markBusy}
            onPress={() => void markAllRead()}
          />
        </View>
      </Card>

      {isCustomer && prefsQuery.data ? (
        <Card>
          <Subheading>Alert preferences</Subheading>
          <View style={workspaceStyles.between}>
            <Copy>Order updates (dispatch & delivery)</Copy>
            <Switch
              value={prefsQuery.data.order_updates}
              disabled={prefsBusy}
              onValueChange={(v) => void togglePref('order_updates', v)}
              trackColor={{ false: colors.border, true: colors.forest }}
            />
          </View>
          <View style={workspaceStyles.between}>
            <Copy>Maker & support replies</Copy>
            <Switch
              value={prefsQuery.data.maker_messages}
              disabled={prefsBusy}
              onValueChange={(v) => void togglePref('maker_messages', v)}
              trackColor={{ false: colors.border, true: colors.forest }}
            />
          </View>
          <View style={workspaceStyles.between}>
            <Copy>New maker stories & drops</Copy>
            <Switch
              value={prefsQuery.data.maker_stories}
              disabled={prefsBusy}
              onValueChange={(v) => void togglePref('maker_stories', v)}
              trackColor={{ false: colors.border, true: colors.forest }}
            />
          </View>
        </Card>
      ) : null}

      </> : null}
      {seller && prefs ? null : <>
      <ChipBar
        value={filter}
        onChange={(next) => {
          setBefore(null);
          setFilter(next);
        }}
        options={[
          { label: 'All', value: 'all' },
          { label: 'Unread', value: 'unread' },
          ...(account?.role === 'seller'
            ? [
                { label: 'Orders', value: 'orders' as const },
                { label: 'Support', value: 'support' as const },
              ]
            : []),
        ]}
      />

      <ReadResult query={query}>
        {({ items, next_before }) =>
          !items?.length ? (
            <Card>
              <Copy>You have no notifications here.</Copy>
            </Card>
          ) : (
            <>
              {items.map((item) => (
                <Card key={item.id} accent={item.unread}>
                  <View style={workspaceStyles.between}>
                    <Text style={workspaceStyles.emphasis}>{item.title}</Text>
                    {item.unread ? <StatusBadge status="unread" tone="clay" /> : null}
                  </View>
                  {seller ? <Action secondary compact label="View notification" onPress={()=>setDetail(item)}/> : <Copy>{item.body}</Copy>}
                  <View style={workspaceStyles.between}>
                    <Text style={workspaceStyles.muted}>{new Date(item.created_at).toLocaleDateString()}</Text>
                    <View style={workspaceStyles.row}>
                      {item.link_url ? (
                        <Action
                          label="Open"
                          compact
                          secondary
                          onPress={() => routeNotificationLink(item.link_url)}
                        />
                      ) : null}
                      {item.unread ? (
                        <Action
                          label="Mark read"
                          secondary
                          compact
                          onPress={() => {
                            void request('/notifications/read', {
                              method: 'POST',
                              body: { notification_id: item.id },
                            }).then(() => {
                              void query.refetch();
                              void refreshSession();
                            }).catch((e:Error)=>setError(e.message));
                          }}
                        />
                      ) : null}
                    </View>
                  </View>
                </Card>
              ))}
              {next_before ? (
                <Action label="Load older notifications" secondary onPress={() => setBefore(next_before)} />
              ) : null}
            </>
          )
        }
      </ReadResult></>}
    </>
  );
}

export function SessionsScreen() {
  const { request, signOut } = useAccount();
  const query = useWorkspaceQuery<ActiveSessionItem[]>('/auth/sessions');
  const [ending,setEnding]=useState(false);
  const [busyId, setBusyId] = useState<string | null>(null);
  const [error, setError] = useState('');

  const revokeOne = async (id: string, current: boolean) => {
    if (busyId) return;
    setBusyId(id);
    setError('');
    try {
      await request(`/auth/sessions/${encodeURIComponent(id)}`, { method: 'DELETE' });
      if (current) await signOut();
      else await query.refetch();
      hapticSuccess();
    } catch (e) {
      hapticError();
      setError((e as Error).message);
    } finally {
      setBusyId(null);
    }
  };

  const revokeAll = async () => {
    if (busyId) return;
    setBusyId('all');
    setError('');
    try {
      await request('/auth/sessions/revoke-all', { method: 'POST' });
      await signOut();
    } catch (e) {
      hapticError();
      setError((e as Error).message);
    } finally {
      setBusyId(null);
    }
  };

  return (
    <>
      <Alert>{error}</Alert>
      <Action
        label={busyId === 'all' ? 'Revoking sessions…' : 'Revoke all sessions (sign out everywhere)'}
        danger
        disabled={!!busyId}
        onPress={() => setEnding(true)}
      />
      <ConfirmActionModal visible={ending} title="End all sessions?" message="This signs you out here and on every other device." confirmLabel="Revoke all sessions" danger busy={!!busyId} onCancel={()=>setEnding(false)} onConfirm={()=>{setEnding(false);void revokeAll();}}
      />
      <ReadResult query={query} empty="No active sessions.">
        {(sessions) =>
          sessions.map((s) => (
            <Card key={s.id} accent={s.current}>
              <View style={workspaceStyles.between}>
                <Text style={workspaceStyles.emphasis}>{s.current ? 'This device' : 'Active session'}</Text>
                {s.current ? <StatusBadge status="active" /> : null}
              </View>
              <Text style={workspaceStyles.muted} numberOfLines={2}>
                {s.user_agent || 'Mobile / Web client'}
              </Text>
              <Text style={workspaceStyles.muted}>Last active {new Date(s.last_seen_at).toLocaleString()}</Text>
              <Action
                label={busyId === s.id ? 'Updating…' : s.current ? 'Sign out' : 'Revoke session'}
                secondary
                compact
                disabled={!!busyId}
                onPress={() => void revokeOne(s.id, s.current)}
              />
            </Card>
          ))
        }
      </ReadResult>
    </>
  );
}

export function PrivacyCenterScreen() {
  const { account, request, signOut } = useAccount();
  const seller=account?.role==='seller';
  const [history,setHistory]=useState(false);
  const [confirmRequest,setConfirmRequest]=useState(false);
  const isCustomer=seller || account?.role==='customer';
  const privacyPath=seller?'/seller/privacy':'/customer/privacy';
  const query = useWorkspaceQuery<PrivacyCenter>(privacyPath, isCustomer);
  const [reqType, setReqType] = useState<'access' | 'correction' | 'grievance' | 'deletion'>('access');
  const [details, setDetails] = useState('');
  const [confirmDeleteId, setConfirmDeleteId] = useState<number | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');

  if (!isCustomer) {
    return (
      <Card>
        <Subheading>Account privacy & data deletion</Subheading>
        <Copy>
          Staff and seller accounts are bound to company audit, tax, and order fulfillment records. To request role
          offboarding or account deletion, contact your Super Admin or privacy support team.
        </Copy>
        <SiteAction label="Open Privacy Policy" path="/privacy" />
      </Card>
    );
  }

  const submitPrivacyRequest = async () => {
    setBusy(true);
    setError('');
    setNotice('');
    try {
      const created = await request<{ id: number }>(privacyPath+'/requests', {
        method: 'POST',
        body: {
          request_type: reqType,
          details: details.trim() || `In-app ${reqType} request`,
        },
      });
      setDetails('');
      if (!seller && reqType === 'deletion') {
        setConfirmDeleteId(created.id);
      } else {
        setNotice(`Submitted ${reqType} request #${created.id}.`);
      }
      hapticSuccess();
      await query.refetch();
    } catch (e) {
      hapticError();
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  const executeDeletion = async () => {
    if (seller || !confirmDeleteId) return;
    setBusy(true);
    setError('');
    try {
      await request('/customer/privacy/delete', {
        method: 'POST',
        body: { request_id: confirmDeleteId },
      });
      setConfirmDeleteId(null);
      hapticSuccess();
      await signOut();
      router.replace('/account');
    } catch (e) {
      hapticError();
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  return (
    <>
      <Alert>{error}</Alert>
      <Alert tone="success">{notice}</Alert>
      <ReadResult query={query}>
        {(center) => (
          <>
            <Card>
              <Subheading>Marketing & data preferences</Subheading>
              <View style={workspaceStyles.between}>
                <Copy>Marketing updates: {(center.email_marketing ?? center.marketing_enabled) ? 'Enabled' : 'Disabled'}</Copy>
                <Action
                  label={(center.email_marketing ?? center.marketing_enabled) ? 'Turn off' : 'Turn on'}
                  secondary
                  compact
                  onPress={() => {
                    void request(privacyPath+'/marketing', {
                      method: 'POST',
                      body: { enabled: !(center.email_marketing ?? center.marketing_enabled) },
                    }).then(() => {
                      setNotice('Marketing preference updated.');
                      void query.refetch();
                    }).catch((e:Error)=>setError(e.message));
                  }}
                />
              </View>
              <SiteAction label="Privacy policy" path="/privacy"/>
              {!seller ? (
                <Action
                  secondary
                  label="Clear recently viewed and compare history"
                  onPress={() => {
                    void clearGrowthHistory(String(account?.userId ?? 'guest')).then(() => setNotice('On-device browsing history cleared.'));
                  }}
                />
              ) : null}
              <Action secondary label="Consent history" onPress={()=>setHistory(true)}/>
              <SheetModal title="Consent history" visible={history} onClose={()=>setHistory(false)}>
                {!center.consents?.length ? <Copy>No consent records.</Copy> : null}
                {center.consents?.map((c,i)=><View key={i} style={workspaceStyles.between}><Copy>{c.purpose} · {c.created_at?.slice(0,10)}</Copy><StatusBadge status={c.granted?'granted':'declined'}/></View>)}
              </SheetModal>
              {center.consents?.filter((c,i,rows)=>rows.findIndex(x=>x.purpose===c.purpose)===i).map((c) => (
                <View key={c.purpose} style={workspaceStyles.between}>
                  <Copy>{c.purpose}</Copy>
                  <Action
                    label={c.granted ? 'Granted' : 'Declined'}
                    secondary={!c.granted}
                    compact
                    onPress={() => {
                      void request(privacyPath+'/consent', {
                        method: 'POST',
                        body: { purpose: c.purpose, granted: !c.granted },
                      }).then(() => {
                        setNotice('Consent preference saved.');
                        void query.refetch();
                      }).catch((e:Error)=>setError(e.message));
                    }}
                  />
                </View>
              ))}
            </Card>

            <Card accent>
              <Subheading>Privacy requests</Subheading>
              {seller ? <Copy>Request a copy, correction or deletion of your data. The team reviews deletion requests against open orders and payouts.</Copy> : <Copy>
                Request a copy of your data, ask for a correction, file a privacy grievance, or permanently delete your
                account. Completed tax invoices and legal order records are retained as required by Indian commerce law.
              </Copy>}
              <ChipBar
                value={reqType}
                onChange={setReqType}
                options={[
                  { label: 'Access data', value: 'access' },
                  { label: 'Correction', value: 'correction' },
                  { label: 'Grievance', value: 'grievance' },
                  { label: 'Delete account', value: 'deletion' },
                ]}
              />
              <Field
                label="Request details"
                value={details}
                onChangeText={setDetails}
                placeholder={reqType === 'deletion' ? 'Tell us why you are leaving (optional)' : 'Describe your privacy request'}
                multiline
              />
              <Action
                label={busy ? 'Submitting…' : reqType === 'deletion' ? seller?'Request account deletion':'Delete my account' : `Submit ${reqType} request`}
                danger={reqType === 'deletion'}
                disabled={busy}
                onPress={() => seller && reqType==='deletion' ? setConfirmRequest(true) : void submitPrivacyRequest()}
              />
              <ConfirmActionModal title="Delete account?" visible={confirmRequest} onCancel={()=>setConfirmRequest(false)}
                message="This sends a deletion request for review. Check outstanding orders and payouts first." danger confirmLabel="Submit request" busy={busy}
                onConfirm={()=>{setConfirmRequest(false);void submitPrivacyRequest();}}
              />
            </Card>

            {center.requests?.length ? (
              <Card>
                <Subheading>Privacy requests</Subheading>
                {center.requests.map((r) => (
                  <View key={r.id} style={workspaceStyles.between}>
                    <Copy>
                      #{r.id} · {(r.type ?? r.request_type)} · {r.status}
                    </Copy>
                    {!seller && (r.type ?? r.request_type) === 'deletion' && r.status === 'pending' ? (
                      <Action label="Execute" danger compact onPress={() => setConfirmDeleteId(r.id)} />
                    ) : null}
                  </View>
                ))}
              </Card>
            ) : null}
          </>
        )}
      </ReadResult>

      <ConfirmActionModal
        visible={confirmDeleteId !== null}
        title="Confirm permanent account deletion"
        message="This permanently removes your personal account data and signs you out immediately. Active pending orders may block deletion until resolved."
        confirmLabel="Permanently delete"
        busy={busy}
        onCancel={() => setConfirmDeleteId(null)}
        onConfirm={() => void executeDeletion()}
      />
    </>
  );
}

const authStyles = StyleSheet.create({
  dividerRow: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 10,
    marginVertical: 2,
  },
  dividerLine: {
    flex: 1,
    height: StyleSheet.hairlineWidth,
    backgroundColor: colors.border,
  },
  dividerLabel: {
    color: colors.muted,
    fontFamily: fonts.body,
    fontSize: 13,
  },
  googleButton: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'center',
    gap: 10,
    minHeight: 46,
    borderRadius: 12,
    borderWidth: 1,
    borderColor: colors.border,
    backgroundColor: colors.surface,
    paddingHorizontal: 16,
  },
  googleBadge: {
    width: 22,
    height: 22,
    borderRadius: 11,
    backgroundColor: '#F3F6FA',
    borderWidth: StyleSheet.hairlineWidth,
    borderColor: '#D6DFEA',
    alignItems: 'center',
    justifyContent: 'center',
  },
  googleBadgeText: {
    color: '#4285F4',
    fontFamily: fonts.strong,
    fontSize: 13.5,
  },
  googleButtonText: {
    color: colors.ink,
    fontFamily: fonts.strong,
    fontSize: 15,
  },
  legalLink: {
    color: colors.forest,
    fontFamily: fonts.strong,
    textDecorationLine: 'underline',
  },
  modalBackdrop: {
    flex: 1,
    backgroundColor: 'rgba(23, 35, 30, 0.45)',
    justifyContent: 'center',
    padding: 20,
  },
  modalCard: {
    backgroundColor: colors.surface,
    borderRadius: 18,
    padding: 18,
    gap: 12,
    maxHeight: '80%',
    borderWidth: StyleSheet.hairlineWidth,
    borderColor: colors.border,
  },
  modalCloseIcon: {
    padding: 4,
  },
  modalScroll: {
    maxHeight: 420,
  },
  modalBody: {
    gap: 12,
    paddingVertical: 4,
  },
  policySection: {
    gap: 4,
  },
  policyHeading: {
    color: colors.ink,
    fontFamily: fonts.strong,
    fontSize: 15,
  },
});
