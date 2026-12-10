const modules = import.meta.glob('../assets/onboarding/agent/**/*.{png,jpg,jpeg,webp,avif}', {
  eager: true,
  import: 'default',
  query: '?url',
});

export const AGENT_STEP_TOPICS = [
  'install',
  'sideload-warning',
  'accessibility-restricted',
  'grant-restricted',
  'notification-start',
  'pairing-code',
] as const;

export type AgentStepTopic = (typeof AGENT_STEP_TOPICS)[number];

const byTopic: Record<string, string[]> = {};

for (const [path, url] of Object.entries(modules)) {
  if (typeof url !== 'string') continue;
  const match = path.match(/onboarding\/agent\/([^/]+)\//);
  if (!match?.[1]) continue;
  (byTopic[match[1]] ??= []).push(url);
}

for (const topic of Object.keys(byTopic)) {
  byTopic[topic]?.sort();
}

export function agentStepScreenshot(topic: AgentStepTopic, index = 0): string | undefined {
  return byTopic[topic]?.[index];
}
