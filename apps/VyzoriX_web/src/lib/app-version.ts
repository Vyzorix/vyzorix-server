const raw = ((import.meta.env.VITE_APP_VERSION as string | undefined) ?? '').trim();

export const APP_VERSION = raw || 'dev';

export const APP_VERSION_LABEL = /^\d/.test(APP_VERSION) ? `v${APP_VERSION}` : APP_VERSION;
