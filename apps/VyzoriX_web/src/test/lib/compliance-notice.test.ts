import { describe, expect, it } from 'vitest';
import { complianceNoticeText, type CompliancePosture } from '@/hooks/compliance/use-compliance-posture';

function posture(overrides: Partial<CompliancePosture>): CompliancePosture {
  return {
    region: '',
    restricted: false,
    allowed_countries: [],
    caller_country: '',
    permitted: true,
    ...overrides,
  };
}

describe('complianceNoticeText', () => {
  it('states plainly when no restriction is configured', () => {
    const text = complianceNoticeText(posture({}));
    expect(text).toContain('Vyzorix respects regional law and data-residency rules.');
    expect(text).toContain('No regional restriction is configured for this deployment.');
  });

  it('names the region and the country restriction', () => {
    const text = complianceNoticeText(
      posture({ region: 'eu', restricted: true, allowed_countries: ['DE', 'FR'], caller_country: 'US', permitted: false }),
    );
    expect(text).toContain('This deployment serves data from the European Union.');
    expect(text).toContain('Console access is limited to permitted countries.');
    expect(text).toContain('not available from your region');
  });

  it('does not claim unavailability when the visitor is permitted', () => {
    const text = complianceNoticeText(
      posture({ region: 'eu', restricted: true, allowed_countries: ['DE'], caller_country: 'DE', permitted: true }),
    );
    expect(text).not.toContain('not available from your region');
  });
});
