import { useEffect, useState } from 'react';

export interface CompliancePosture {
  region: string;
  restricted: boolean;
  allowed_countries: string[];
  caller_country: string;
  permitted: boolean;
}

const REGION_LABELS: Record<string, string> = {
  eu: 'the European Union',
  uk: 'the United Kingdom',
  us: 'the United States',
  ca: 'Canada',
  apac: 'Asia-Pacific',
  au: 'Australia',
  jp: 'Japan',
  kr: 'South Korea',
  sg: 'Singapore',
  in: 'India',
  br: 'Brazil',
  ch: 'Switzerland',
  ae: 'the United Arab Emirates',
  za: 'South Africa',
  ke: 'Kenya',
};

/**
 * The public compliance notice's text. It says what the deployment declares and
 * what that means for the visitor; it never implies a guarantee the deployment
 * has not made.
 */
export function complianceNoticeText(posture: CompliancePosture): string {
  const region = (posture.region ?? '').toLowerCase();
  const regionLabel = region ? REGION_LABELS[region] ?? region.toUpperCase() : '';
  const allowed = posture.allowed_countries ?? [];

  const sentences = ['Vyzorix respects regional law and data-residency rules.'];
  if (regionLabel) {
    sentences.push(`This deployment serves data from ${regionLabel}.`);
  }
  if (allowed.length > 0) {
    sentences.push('Console access is limited to permitted countries.');
  }
  if (posture.permitted === false) {
    sentences.push('The console is not available from your region; this site is informational only.');
  }
  if (!posture.restricted) {
    sentences.push('No regional restriction is configured for this deployment.');
  }

  return sentences.join(' ');
}

/**
 * Reads the deployment's public compliance posture. It uses a plain fetch rather
 * than the authenticated client: the landing page has no session and the notice
 * is optional, so a failure simply leaves it out.
 */
export function useCompliancePosture() {
  const [data, setData] = useState<CompliancePosture | null>(null);

  useEffect(() => {
    let cancelled = false;
    void (async () => {
      try {
        const response = await fetch('/v1/compliance/posture', {
          headers: { Accept: 'application/json' },
        });
        if (!response.ok) return;
        const body = (await response.json()) as CompliancePosture;
        if (!cancelled) setData(body);
      } catch {
        // The notice is optional; a static or offline host simply has none.
      }
    })();

    return () => {
      cancelled = true;
    };
  }, []);

  return { data };
}
