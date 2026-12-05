import { useEffect, useState, type ReactNode } from 'react';
import { I18nextProvider } from 'react-i18next';
import type { i18n as I18nInstance } from 'i18next';
import {
  getDefaultVyzorI18n,
  changeVyzorLanguage,
  isVyzorLanguage,
  vyzorLanguageDirection,
  VYZOR_I18N_FALLBACK_LNG,
} from '@/lib/i18n';
import { useVyzorI18nStore } from '@/stores/vyzor-i18n-store';

interface VyzorI18nProviderProps {
  children: ReactNode;
}

export function VyzorI18nProvider({ children }: VyzorI18nProviderProps) {
  const [instance] = useState<I18nInstance>(() => getDefaultVyzorI18n());
  const storedLocale = useVyzorI18nStore((s) => s.locale);
  const setLocale = useVyzorI18nStore((s) => s.setLocale);
  // A persisted value from an older build may name a language that no longer
  // exists; fall back instead of leaving the UI on the wrong dictionary.
  const locale = isVyzorLanguage(storedLocale) ? storedLocale : VYZOR_I18N_FALLBACK_LNG;
  const [ready, setReady] = useState(instance.isInitialized);

  useEffect(() => {
    if (storedLocale !== locale) setLocale(locale);
  }, [storedLocale, locale, setLocale]);

  // Arabic is RTL; the whole document flips so native controls and text align
  // correctly. CSS that assumes physical left/right may need logical properties.
  useEffect(() => {
    if (typeof document === 'undefined') return;
    document.documentElement.lang = locale;
    document.documentElement.dir = vyzorLanguageDirection(locale);
  }, [locale]);

  useEffect(() => {
    if (!instance.isInitialized) return;
    if (instance.language === locale) {
      setReady(true);
      return;
    }
    let cancelled = false;
    changeVyzorLanguage(instance, locale).then(() => {
      if (!cancelled) setReady(true);
    });
    return () => {
      cancelled = true;
    };
  }, [instance, locale]);

  return (
    <I18nextProvider i18n={instance}>
      {ready ? children : null}
    </I18nextProvider>
  );
}
