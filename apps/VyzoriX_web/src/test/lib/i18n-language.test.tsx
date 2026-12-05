import { describe, it, expect } from 'vitest';
import { render, screen, act } from '@testing-library/react';
import {
  createVyzorI18n,
  changeVyzorLanguage,
  isVyzorLanguage,
  loadLocale,
  vyzorLanguageDirection,
  VYZOR_AVAILABLE_LANGUAGES,
  VYZOR_I18N_DEFAULT_NS,
} from '@/lib/i18n';
import { I18nextProvider, useTranslation } from 'react-i18next';
import { vyzorCommonEn } from '@/lib/i18n/locales/en/vyzor-common-en';
import { vyzorCommonFr } from '@/lib/i18n/locales/fr/vyzor-common-fr';

function Probe() {
  const { t } = useTranslation(VYZOR_I18N_DEFAULT_NS);
  return <span data-testid="out">{t('prefs.language')}</span>;
}

describe('i18n', () => {
  it('en and fr expose the same keys', () => {
    const en = Object.keys(vyzorCommonEn).sort();
    const fr = Object.keys(vyzorCommonFr).sort();
    const missingInFr = en.filter((k) => !(k in vyzorCommonFr));
    const extraInFr = fr.filter((k) => !(k in vyzorCommonEn));
    expect(missingInFr).toEqual([]);
    expect(extraInFr).toEqual([]);
  });

  it('re-renders translated text when the language changes', async () => {
    const i18n = createVyzorI18n();
    render(
      <I18nextProvider i18n={i18n}>
        <Probe />
      </I18nextProvider>,
    );
    expect(screen.getByTestId('out').textContent).toBe('Interface language');

    await act(async () => {
      await changeVyzorLanguage(i18n, 'fr');
    });
    expect(screen.getByTestId('out').textContent).toBe("Langue de l'interface");
  });
});

describe('locale registry', () => {
  it('recognises the configured languages and rejects unknown ones', () => {
    for (const language of VYZOR_AVAILABLE_LANGUAGES) {
      expect(isVyzorLanguage(language.value)).toBe(true);
    }
    expect(isVyzorLanguage('de')).toBe(false);
  });

  it('marks Arabic as right-to-left and the rest as left-to-right', () => {
    expect(vyzorLanguageDirection('ar')).toBe('rtl');
    for (const language of VYZOR_AVAILABLE_LANGUAGES) {
      if (language.value !== 'ar') expect(vyzorLanguageDirection(language.value)).toBe('ltr');
    }
    expect(vyzorLanguageDirection('unknown')).toBe('ltr');
  });

  it('loads every configured locale with all English keys', async () => {
    const englishKeys = Object.keys(vyzorCommonEn);
    for (const language of VYZOR_AVAILABLE_LANGUAGES) {
      const resources = await loadLocale(language.value);
      expect(resources, language.value).not.toBeNull();
      for (const key of englishKeys) {
        expect(resources?.common, `${language.value} is missing ${key}`).toHaveProperty(key);
      }
      expect(Object.keys(resources?.updates ?? {}).length).toBeGreaterThan(0);
    }
  });

  it('switches the i18next instance to a newly added locale', async () => {
    const i18n = createVyzorI18n();
    await act(async () => {
      await changeVyzorLanguage(i18n, 'es');
    });
    expect(i18n.language).toBe('es');
    await act(async () => {
      await changeVyzorLanguage(i18n, 'ar');
    });
    expect(i18n.language).toBe('ar');
  });
});
