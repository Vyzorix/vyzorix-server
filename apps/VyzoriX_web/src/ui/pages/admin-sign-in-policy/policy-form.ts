import type { InstanceAuthSettings, RegistrationMode } from '@/hooks/authentication';

export interface PolicyForm {
  mode: RegistrationMode;
  domains: string;
  googleHd: string;
  githubOrgs: string;
  passwordSignIn: boolean;
  updatedAt: number;
}

export interface PolicyFormErrors {
  domains?: string;
  googleHd?: string;
  githubOrgs?: string;
}

export const PASSWORD_DISABLE_PHRASE = 'disable passwords';

const HOSTNAME = /^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)+$/;
const GITHUB_ORG = /^[a-z0-9](?:[a-z0-9-]{0,37}[a-z0-9])?$/;

export function fromPolicy(settings: InstanceAuthSettings): PolicyForm {
  return {
    mode: settings.registration_mode,
    domains: (settings.allowed_registration_domains ?? []).join('\n'),
    googleHd: (settings.google_allowed_hd ?? []).join('\n'),
    githubOrgs: (settings.github_allowed_orgs ?? []).join('\n'),
    passwordSignIn: settings.password_sign_in,
    updatedAt: settings.updated_at,
  };
}

export function toPolicyInput(form: PolicyForm) {
  return {
    registration_mode: form.mode,
    allowed_registration_domains: parseDomains(form.domains).values,
    google_allowed_hd: parseDomains(form.googleHd).values,
    github_allowed_orgs: parseOrgs(form.githubOrgs).values,
    password_sign_in: form.passwordSignIn,
    expected_updated_at: form.updatedAt,
  };
}

export function samePolicyForm(a: PolicyForm, b: PolicyForm): boolean {
  return (
    a.mode === b.mode &&
    a.domains === b.domains &&
    a.googleHd === b.googleHd &&
    a.githubOrgs === b.githubOrgs &&
    a.passwordSignIn === b.passwordSignIn
  );
}

function entries(value: string): string[] {
  return value
    .split(/[\n,]+/)
    .map((entry) => entry.trim())
    .filter(Boolean);
}

export function normalizeDomain(raw: string): string {
  return raw.trim().toLowerCase().replace(/^@/, '').replace(/\.$/, '');
}

export function normalizeOrg(raw: string): string {
  return raw.trim().toLowerCase();
}

export function parseDomains(value: string): { values: string[]; invalid: string[] } {
  const values: string[] = [];
  const invalid: string[] = [];
  const seen = new Set<string>();

  for (const entry of entries(value)) {
    const normalized = normalizeDomain(entry);
    if (!HOSTNAME.test(normalized)) {
      invalid.push(entry);
      continue;
    }
    if (seen.has(normalized)) continue;
    seen.add(normalized);
    values.push(normalized);
  }

  return { values, invalid };
}

export function parseOrgs(value: string): { values: string[]; invalid: string[] } {
  const values: string[] = [];
  const invalid: string[] = [];
  const seen = new Set<string>();

  for (const entry of entries(value)) {
    const normalized = normalizeOrg(entry);
    if (!GITHUB_ORG.test(normalized)) {
      invalid.push(entry);
      continue;
    }
    if (seen.has(normalized)) continue;
    seen.add(normalized);
    values.push(normalized);
  }

  return { values, invalid };
}

export function validatePolicy(form: PolicyForm): PolicyFormErrors {
  const errors: PolicyFormErrors = {};

  const domains = parseDomains(form.domains);
  if (domains.invalid.length > 0) {
    errors.domains = `Not a hostname: ${domains.invalid.join(', ')}. Use a form such as example.com.`;
  }

  const google = parseDomains(form.googleHd);
  if (google.invalid.length > 0) {
    errors.googleHd = `Not a hostname: ${google.invalid.join(', ')}. Use a form such as example.com.`;
  }

  const orgs = parseOrgs(form.githubOrgs);
  if (orgs.invalid.length > 0) {
    errors.githubOrgs = `Not a GitHub organisation: ${orgs.invalid.join(', ')}. Use a form such as acme.`;
  }

  return errors;
}
