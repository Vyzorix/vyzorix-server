import type { IllustrationName } from './catalog';

export const ART_TOPICS = [
  'terminal-overview',
  'terminal-getting-started',
  'terminal-cli',
  'terminal-toolbar',
  'terminal-keys',
  'terminal-recording',
  'terminal-files',
  'terminal-adb',
  'terminal-docker',
  'terminal-security',

  'empty-sessions',
  'empty-files',
  'empty-recordings',
  'error-offline',
  'error-access',

  'updates',
  'provisioning',
  'telemetry',
  'commands',
  'overview',
  'members',
  'credentials',
  'mfa',
  'providers',
  'resources',
  'scheduler',
  'sources',

  'service-accounts',
  'access',
  'browse',
] as const;

export type ArtTopic = (typeof ART_TOPICS)[number];

export type ArtLicense = 'lucide-isc' | 'own' | 'pending';

export interface ArtAsset {
  alt: string;
  name: IllustrationName;
  status: 'ready' | 'pending';
  license: ArtLicense;
  source?: string;
  credit?: string;
}

const SOURCE = 'https://lucide.dev';
const CREDIT = 'Vyzorix in-house illustration (geometry from Lucide, ISC)';

interface Definition {
  alt: string;
  name: IllustrationName;
}

const DEFINITIONS: Record<ArtTopic, Definition> = {
  'terminal-overview': { alt: 'A terminal session running inside a device container', name: 'terminal' },
  'terminal-getting-started': { alt: 'A person getting started with a command line', name: 'rocket' },
  'terminal-cli': { alt: 'The Vyzorix CLI listing the commands a session may run', name: 'square-terminal' },
  'terminal-toolbar': { alt: 'The terminal toolbar and the controls it carries', name: 'cog' },
  'terminal-keys': { alt: 'A keyboard with the terminal shortcut keys highlighted', name: 'keyboard' },
  'terminal-recording': { alt: 'A recorded terminal session', name: 'video' },
  'terminal-files': { alt: 'A file browser over the container filesystem', name: 'folder-open' },
  'terminal-adb': { alt: 'A phone paired to a wireless-debugging shell', name: 'usb' },
  'terminal-docker': { alt: 'A container runtime with the Docker engine', name: 'container' },
  'terminal-security': { alt: 'A shield representing scoped access to a device', name: 'shield-check' },

  'empty-sessions': { alt: 'No open terminal sessions', name: 'hourglass' },
  'empty-files': { alt: 'An empty folder', name: 'folder' },
  'empty-recordings': { alt: 'No recorded sessions', name: 'film' },
  'error-offline': { alt: 'A device that is offline', name: 'cloud-off' },
  'error-access': { alt: 'A locked door representing no access', name: 'lock' },

  updates: { alt: 'An update being delivered to a device', name: 'refresh-cw' },
  provisioning: { alt: 'A git repository provisioning a device', name: 'workflow' },
  telemetry: { alt: 'A telemetry dashboard', name: 'gauge' },
  commands: { alt: 'Commands being sent to a device', name: 'command' },
  overview: { alt: 'An overview of a device', name: 'layout-dashboard' },
  members: { alt: 'The members of an organization', name: 'users' },
  credentials: { alt: 'Credentials and secrets', name: 'key-round' },
  mfa: { alt: 'A second authentication factor', name: 'fingerprint' },
  providers: { alt: 'Connected service providers', name: 'plug' },
  resources: { alt: 'Provisioned resources', name: 'boxes' },
  scheduler: { alt: 'A scheduled job', name: 'calendar-clock' },
  sources: { alt: 'A git source', name: 'folder-git-2' },

  'service-accounts': { alt: 'A service account', name: 'user-cog' },
  access: { alt: 'Access control', name: 'door-open' },
  browse: { alt: 'Browsing files', name: 'folder-search' },
};

export const ART: Record<ArtTopic, ArtAsset> = Object.fromEntries(
  ART_TOPICS.map((topic) => {
    const definition = DEFINITIONS[topic];
    return [
      topic,
      { alt: definition.alt, name: definition.name, status: 'ready', license: 'lucide-isc', source: SOURCE, credit: CREDIT },
    ];
  }),
) as Record<ArtTopic, ArtAsset>;
