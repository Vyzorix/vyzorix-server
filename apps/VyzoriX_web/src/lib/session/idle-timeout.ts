export const MAX_IDLE_TIMEOUT_MINUTES = 525600;

const UNIT_MINUTES: Record<string, number> = {
  s: 1 / 60,
  sec: 1 / 60,
  secs: 1 / 60,
  second: 1 / 60,
  seconds: 1 / 60,
  m: 1,
  min: 1,
  mins: 1,
  minute: 1,
  minutes: 1,
  h: 60,
  hr: 60,
  hrs: 60,
  hour: 60,
  hours: 60,
  d: 1440,
  day: 1440,
  days: 1440,
  mo: 43200,
  month: 43200,
  months: 43200,
};

export function parseIdleTimeout(raw: string): number | null {
  const match = raw.trim().toLowerCase().match(/^(\d+(?:\.\d+)?)\s*([a-z]+)$/);
  if (!match) return null;

  const amount = Number(match[1]);
  const unitKey = match[2];
  if (!unitKey) return null;
  const unit = UNIT_MINUTES[unitKey];
  if (!Number.isFinite(amount) || unit === undefined || amount <= 0) return null;

  const minutes = Math.ceil(amount * unit);
  if (minutes < 1 || minutes > MAX_IDLE_TIMEOUT_MINUTES) return null;
  return minutes;
}

export function formatIdleTimeout(minutes: number): string {
  if (minutes === 0) return 'Never';
  const units = [
    { size: 43200, one: 'month', many: 'months' },
    { size: 1440, one: 'day', many: 'days' },
    { size: 60, one: 'hour', many: 'hours' },
    { size: 1, one: 'minute', many: 'minutes' },
  ];
  for (const unit of units) {
    if (minutes % unit.size === 0) {
      const value = minutes / unit.size;
      return `${value} ${value === 1 ? unit.one : unit.many}`;
    }
  }
  return `${minutes} minutes`;
}
