import { createInstance, type i18n as I18nInstance } from 'i18next';
import { initReactI18next } from 'react-i18next';
import { vyzorCommonEn } from './locales/en/vyzor-common-en';
import { permissionsEn } from './locales/en/vyzor-permissions-en';
import { vyzorUpdatesEn } from './locales/en/vyzor-updates-en';
import { loadLocaleInto } from './vyzor-i18n-loader';
import { VYZOR_I18N_NAMESPACES } from './vyzor-i18n-types';

export const VYZOR_I18N_DEFAULT_NS = 'common' as const;
export const VYZOR_I18N_FALLBACK_LNG = 'en' as const;

export const VYZOR_AVAILABLE_LANGUAGES = [
  { label: 'English', englishLabel: 'English', value: 'en', direction: 'ltr' },
  { label: 'Français', englishLabel: 'French', value: 'fr', direction: 'ltr' },
  { label: 'Español', englishLabel: 'Spanish', value: 'es', direction: 'ltr' },
  { label: 'Português', englishLabel: 'Portuguese', value: 'pt', direction: 'ltr' },
  { label: 'العربية', englishLabel: 'Arabic', value: 'ar', direction: 'rtl' },
  { label: 'Русский', englishLabel: 'Russian', value: 'ru', direction: 'ltr' },
  { label: 'Kiswahili', englishLabel: 'Swahili', value: 'sw', direction: 'ltr' },
] as const;

export type VyzorLanguage = (typeof VYZOR_AVAILABLE_LANGUAGES)[number];
export type VyzorLanguageValue = VyzorLanguage['value'];

/** Runtime guard for a persisted or user-supplied locale. */
export function isVyzorLanguage(value: string): value is VyzorLanguageValue {
  return VYZOR_AVAILABLE_LANGUAGES.some((language) => language.value === value);
}

/** Writing direction for a locale; Arabic is the only RTL language today. */
export function vyzorLanguageDirection(value: string): 'ltr' | 'rtl' {
  return VYZOR_AVAILABLE_LANGUAGES.find((language) => language.value === value)?.direction ?? 'ltr';
}

export function createVyzorI18n(): I18nInstance {
  const instance = createInstance();
  instance.use(initReactI18next).init({
    resources: {
      en: {

        common: { ...vyzorCommonEn, ...permissionsEn } as unknown as Record<string, string>,
        updates: vyzorUpdatesEn as unknown as Record<string, string>,
      },
    },
    lng: VYZOR_I18N_FALLBACK_LNG,
    fallbackLng: VYZOR_I18N_FALLBACK_LNG,
    supportedLngs: VYZOR_AVAILABLE_LANGUAGES.map((language) => language.value),
    ns: [...VYZOR_I18N_NAMESPACES],
    defaultNS: VYZOR_I18N_DEFAULT_NS,
    fallbackNS: VYZOR_I18N_DEFAULT_NS,
    interpolation: { escapeValue: false },
    react: { useSuspense: false },
  });
  return instance;
}

let defaultI18n: I18nInstance | null = null;

export function getDefaultVyzorI18n(): I18nInstance {
  if (!defaultI18n) {
    defaultI18n = createVyzorI18n();
  }
  return defaultI18n;
}

export async function changeVyzorLanguage(
  i18nInstance: I18nInstance,
  locale: string,
): Promise<boolean> {
  const loaded = await loadLocaleInto(i18nInstance, locale);
  if (!loaded) return false;
  await i18nInstance.changeLanguage(locale);
  return true;
}
