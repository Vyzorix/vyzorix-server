const modules = import.meta.glob('../assets/screens/**/*.{png,jpg,jpeg,webp,avif}', {
  eager: true,
  import: 'default',
  query: '?url',
});

export type ScreenshotTopic =
  | 'devices'
  | 'terminal'
  | 'telemetry'
  | 'logs'
  | 'alerts'
  | 'updates'
  | 'provisioning'
  | 'permissions'
  | 'dashboard';

const byTopic: Record<string, string[]> = {};

for (const [path, url] of Object.entries(modules)) {
  if (typeof url !== 'string') continue;
  const match = path.match(/screens\/([^/]+)\//);
  if (!match?.[1]) continue;
  (byTopic[match[1]] ??= []).push(url);
}

for (const topic of Object.keys(byTopic)) {
  byTopic[topic]?.sort();
}

export function screenshots(topic: ScreenshotTopic): string[] {
  return byTopic[topic] ?? [];
}

export function screenshot(topic: ScreenshotTopic, index = 0): string | undefined {
  return byTopic[topic]?.[index];
}

export function hasScreenshot(topic: ScreenshotTopic): boolean {
  return (byTopic[topic]?.length ?? 0) > 0;
}
