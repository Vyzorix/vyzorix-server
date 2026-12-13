import { createVyzorStore } from '@/lib/state';

export type Density = 'comfortable' | 'compact' | 'spacious';
export type TextScale = 'small' | 'default' | 'large';
export type TimeFormat = '12h' | '24h';
export type ByteUnits = 'binary' | 'decimal';
export type LandingPage = 'last' | 'home' | 'devices' | 'logs';
export type DefaultTimeRange = '15m' | '1h' | '6h' | '24h' | '7d';
export type TablePageSize = 25 | 50 | 100;
export type IdleTimeoutMinutes = number;
export type OnboardingSource =
  | ''
  | 'search'
  | 'github'
  | 'friend'
  | 'social'
  | 'blog'
  | 'event'
  | 'other'
  | 'prefer_not_to_say';
export type StepUpAction =
  | 'api-keys'
  | 'sessions'
  | 'secret-rotate'
  | 'password-change'
  | 'mfa-disable'
  | 'org-delete'
  | 'member-role-change'
  | 'terminal';

export interface PreferencesState {
  density: Density;
  textScale: TextScale;
  reduceMotion: boolean;
  timeFormat: TimeFormat;
  relativeTimestamps: boolean;
  byteUnits: ByteUnits;
  thousandsSeparator: boolean;
  landingPage: LandingPage;
  defaultTimeRange: DefaultTimeRange;
  tablePageSize: TablePageSize;
  liveUpdates: boolean;
  confirmDestructive: boolean;
  idleTimeoutMinutes: IdleTimeoutMinutes;
  trustedBrowserDays: number;
  notifyEmail: boolean;
  notifyInApp: boolean;
  stepUpActions: StepUpAction[];
  highContrast: boolean;
  underlineLinks: boolean;
  alwaysShowFocus: boolean;
  onboardingSource: OnboardingSource;
  onboardingDetail: string;
  onboardingCompleted: boolean;
  setPreference: <K extends keyof PreferenceValues>(key: K, value: PreferenceValues[K]) => void;
  resetPreferences: () => void;
}

export type PreferenceValues = Omit<PreferencesState, 'setPreference' | 'resetPreferences'>;

export const PREFERENCE_DEFAULTS: PreferenceValues = {
  density: 'comfortable',
  textScale: 'default',
  reduceMotion: false,
  timeFormat: '24h',
  relativeTimestamps: true,
  byteUnits: 'binary',
  thousandsSeparator: true,
  landingPage: 'last',
  defaultTimeRange: '1h',
  tablePageSize: 50,
  liveUpdates: true,
  confirmDestructive: true,
  idleTimeoutMinutes: 30,
  trustedBrowserDays: 30,
  notifyEmail: true,
  notifyInApp: true,
  stepUpActions: ['api-keys'],
  highContrast: false,
  underlineLinks: false,
  alwaysShowFocus: false,
  onboardingSource: '',
  onboardingDetail: '',
  onboardingCompleted: true,
};

export const usePreferencesStore = createVyzorStore<PreferencesState>(
  'PreferencesStore',
  (set) => ({
    ...PREFERENCE_DEFAULTS,
    setPreference: (key, value) => set({ [key]: value } as Partial<PreferencesState>),
    resetPreferences: () => set({ ...PREFERENCE_DEFAULTS }),
  }),
  {
    persist: {
      name: 'vyzorix-preferences',
      partialize: (state) => {
        const persisted: Record<string, unknown> = {};
        for (const key of Object.keys(PREFERENCE_DEFAULTS)) {
          persisted[key] = (state as unknown as Record<string, unknown>)[key];
        }
        return persisted as Partial<PreferencesState>;
      },
    },
  },
);
