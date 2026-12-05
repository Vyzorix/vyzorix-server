import type { i18n } from 'i18next';
import type { VyzorLocaleResources } from './vyzor-i18n-types';

type LocaleLoader = () => Promise<VyzorLocaleResources>;

const localeLoaders: Record<string, LocaleLoader> = {
  en: async () => {
    const [common, permissions, updates] = await Promise.all([
      import('./locales/en/vyzor-common-en'),
      import('./locales/en/vyzor-permissions-en'),
      import('./locales/en/vyzor-updates-en'),
    ]);
    return {
      common: { ...common.vyzorCommonEn, ...permissions.permissionsEn } as unknown as Record<string, string>,
      updates: updates.vyzorUpdatesEn as unknown as Record<string, string>,
    };
  },
  fr: async () => {
    const [common, permissions, updates] = await Promise.all([
      import('./locales/fr/vyzor-common-fr'),
      import('./locales/fr/vyzor-permissions-fr'),
      import('./locales/fr/vyzor-updates-fr'),
    ]);
    return {
      common: { ...common.vyzorCommonFr, ...permissions.permissionsFr } as unknown as Record<string, string>,
      updates: updates.vyzorUpdatesFr as unknown as Record<string, string>,
    };
  },
  es: async () => {
    const [common, permissions, updates] = await Promise.all([
      import('./locales/es/vyzor-common-es'),
      import('./locales/es/vyzor-permissions-es'),
      import('./locales/es/vyzor-updates-es'),
    ]);
    return {
      common: { ...common.vyzorCommonEs, ...permissions.permissionsEs } as unknown as Record<string, string>,
      updates: updates.vyzorUpdatesEs as unknown as Record<string, string>,
    };
  },
  pt: async () => {
    const [common, permissions, updates] = await Promise.all([
      import('./locales/pt/vyzor-common-pt'),
      import('./locales/pt/vyzor-permissions-pt'),
      import('./locales/pt/vyzor-updates-pt'),
    ]);
    return {
      common: { ...common.vyzorCommonPt, ...permissions.permissionsPt } as unknown as Record<string, string>,
      updates: updates.vyzorUpdatesPt as unknown as Record<string, string>,
    };
  },
  ar: async () => {
    const [common, permissions, updates] = await Promise.all([
      import('./locales/ar/vyzor-common-ar'),
      import('./locales/ar/vyzor-permissions-ar'),
      import('./locales/ar/vyzor-updates-ar'),
    ]);
    return {
      common: { ...common.vyzorCommonAr, ...permissions.permissionsAr } as unknown as Record<string, string>,
      updates: updates.vyzorUpdatesAr as unknown as Record<string, string>,
    };
  },
  ru: async () => {
    const [common, permissions, updates] = await Promise.all([
      import('./locales/ru/vyzor-common-ru'),
      import('./locales/ru/vyzor-permissions-ru'),
      import('./locales/ru/vyzor-updates-ru'),
    ]);
    return {
      common: { ...common.vyzorCommonRu, ...permissions.permissionsRu } as unknown as Record<string, string>,
      updates: updates.vyzorUpdatesRu as unknown as Record<string, string>,
    };
  },
  sw: async () => {
    const [common, permissions, updates] = await Promise.all([
      import('./locales/sw/vyzor-common-sw'),
      import('./locales/sw/vyzor-permissions-sw'),
      import('./locales/sw/vyzor-updates-sw'),
    ]);
    return {
      common: { ...common.vyzorCommonSw, ...permissions.permissionsSw } as unknown as Record<string, string>,
      updates: updates.vyzorUpdatesSw as unknown as Record<string, string>,
    };
  },
};

export async function loadLocale(locale: string): Promise<VyzorLocaleResources | null> {
  const loader = localeLoaders[locale];
  if (!loader) return null;
  return loader();
}

export async function loadLocaleInto(
  i18nInstance: i18n,
  locale: string,
): Promise<boolean> {
  const resources = await loadLocale(locale);
  if (!resources) return false;

  for (const ns of Object.keys(resources) as Array<keyof VyzorLocaleResources>) {
    if (!i18nInstance.hasResourceBundle(locale, ns)) {
      i18nInstance.addResourceBundle(locale, ns, resources[ns]);
    }
  }
  return true;
}
