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

export type ArtLicense = 'undraw' | 'mit' | 'cc0' | 'own' | 'pending';

export interface ArtAsset {

  alt: string;

  file?: string;

  src?: string;
  license: ArtLicense;

  source?: string;

  credit?: string;

  status: 'ready' | 'pending';
}

const assetUrls = import.meta.glob('./assets/*.svg', {
  eager: true,
  query: '?url',
  import: 'default',
}) as Record<string, string>;

function urlFor(file: string | undefined): string | undefined {
  if (!file) return undefined;

  return assetUrls[`./assets/${file}`];
}

type Definition = Omit<ArtAsset, 'src' | 'status'>;

const DEFINITIONS: Record<ArtTopic, Definition> = {
  'terminal-overview': {
    alt: 'A terminal session running inside a device container',
    file: 'terminal-overview.svg',
    license: 'mit',
    source: 'https://github.com/realvjy/illlustrations',
    credit: 'illlustrations by Vijay Verma (MIT)',
  },
  'terminal-getting-started': {
    alt: 'A person getting started with a command line',
    file: 'terminal-getting-started.svg',
    license: 'mit',
    source: 'https://github.com/realvjy/illlustrations',
    credit: 'illlustrations by Vijay Verma (MIT)',
  },
  'terminal-cli': {
    alt: 'The Vyzorix CLI listing the commands a session may run',
    file: 'terminal-cli.svg',
    license: 'mit',
    source: 'https://github.com/realvjy/illlustrations',
    credit: 'illlustrations by Vijay Verma (MIT)',
  },
  'terminal-toolbar': {
    alt: 'The terminal toolbar and the controls it carries',
    file: 'terminal-toolbar.svg',
    license: 'mit',
    source: 'https://github.com/realvjy/illlustrations',
    credit: 'illlustrations by Vijay Verma (MIT)',
  },
  'terminal-keys': {
    alt: 'A keyboard with the terminal shortcut keys highlighted',
    file: 'terminal-keys.svg',
    license: 'mit',
    source: 'https://github.com/realvjy/illlustrations',
    credit: 'illlustrations by Vijay Verma (MIT)',
  },
  'terminal-recording': {
    alt: 'A recorded terminal session',
    file: 'terminal-recording.svg',
    license: 'mit',
    source: 'https://github.com/realvjy/illlustrations',
    credit: 'illlustrations by Vijay Verma (MIT)',
  },
  'terminal-files': {
    alt: 'A file browser over the container filesystem',
    file: 'terminal-files.svg',
    license: 'mit',
    source: 'https://github.com/realvjy/illlustrations',
    credit: 'illlustrations by Vijay Verma (MIT)',
  },
  'terminal-adb': {
    alt: 'A phone paired to a wireless-debugging shell',
    file: 'terminal-adb.svg',
    license: 'mit',
    source: 'https://github.com/realvjy/illlustrations',
    credit: 'illlustrations by Vijay Verma (MIT)',
  },
  'terminal-docker': {
    alt: 'A container runtime with the Docker engine',
    file: 'terminal-docker.svg',
    license: 'mit',
    source: 'https://github.com/realvjy/illlustrations',
    credit: 'illlustrations by Vijay Verma (MIT)',
  },
  'terminal-security': {
    alt: 'A shield representing scoped access to a device',
    file: 'terminal-security.svg',
    license: 'mit',
    source: 'https://github.com/realvjy/illlustrations',
    credit: 'illlustrations by Vijay Verma (MIT)',
  },
  'empty-sessions': {
    alt: 'No open terminal sessions',
    file: 'empty-sessions.svg',
    license: 'mit',
    source: 'https://github.com/realvjy/illlustrations',
    credit: 'illlustrations by Vijay Verma (MIT)',
  },
  'empty-files': {
    alt: 'An empty folder',
    file: 'empty-files.svg',
    license: 'mit',
    source: 'https://github.com/realvjy/illlustrations',
    credit: 'illlustrations by Vijay Verma (MIT)',
  },
  'empty-recordings': {
    alt: 'No recorded sessions',
    file: 'empty-recordings.svg',
    license: 'mit',
    source: 'https://github.com/realvjy/illlustrations',
    credit: 'illlustrations by Vijay Verma (MIT)',
  },
  'error-offline': {
    alt: 'A device that is offline',
    file: 'error-offline.svg',
    license: 'mit',
    source: 'https://github.com/realvjy/illlustrations',
    credit: 'illlustrations by Vijay Verma (MIT)',
  },
  'error-access': {
    alt: 'A locked door representing no access',
    file: 'error-access.svg',
    license: 'mit',
    source: 'https://github.com/realvjy/illlustrations',
    credit: 'illlustrations by Vijay Verma (MIT)',
  },
  updates: {
    alt: 'An update being delivered to a device',
    file: 'updates.svg',
    license: 'mit',
    source: 'https://github.com/realvjy/illlustrations',
    credit: 'illlustrations by Vijay Verma (MIT)',
  },
  provisioning: {
    alt: 'A git repository provisioning a device',
    file: 'provisioning.svg',
    license: 'mit',
    source: 'https://github.com/realvjy/illlustrations',
    credit: 'illlustrations by Vijay Verma (MIT)',
  },
  telemetry: {
    alt: 'A telemetry dashboard',
    file: 'telemetry.svg',
    license: 'mit',
    source: 'https://github.com/realvjy/illlustrations',
    credit: 'illlustrations by Vijay Verma (MIT)',
  },
  commands: {
    alt: 'Commands being sent to a device',
    file: 'commands.svg',
    license: 'mit',
    source: 'https://github.com/realvjy/illlustrations',
    credit: 'illlustrations by Vijay Verma (MIT)',
  },
  overview: {
    alt: 'An overview of a device',
    file: 'overview.svg',
    license: 'mit',
    source: 'https://github.com/realvjy/illlustrations',
    credit: 'illlustrations by Vijay Verma (MIT)',
  },
  members: {
    alt: 'The members of an organization',
    file: 'members.svg',
    license: 'mit',
    source: 'https://github.com/realvjy/illlustrations',
    credit: 'illlustrations by Vijay Verma (MIT)',
  },
  credentials: {
    alt: 'Credentials and secrets',
    file: 'credentials.svg',
    license: 'mit',
    source: 'https://github.com/realvjy/illlustrations',
    credit: 'illlustrations by Vijay Verma (MIT)',
  },
  mfa: {
    alt: 'A second authentication factor',
    file: 'mfa.svg',
    license: 'pending',
  },
  providers: {
    alt: 'Connected service providers',
    file: 'providers.svg',
    license: 'mit',
    source: 'https://github.com/realvjy/illlustrations',
    credit: 'illlustrations by Vijay Verma (MIT)',
  },
  resources: {
    alt: 'Provisioned resources',
    file: 'resources.svg',
    license: 'mit',
    source: 'https://github.com/realvjy/illlustrations',
    credit: 'illlustrations by Vijay Verma (MIT)',
  },
  scheduler: {
    alt: 'A scheduled job',
    file: 'scheduler.svg',
    license: 'mit',
    source: 'https://github.com/realvjy/illlustrations',
    credit: 'illlustrations by Vijay Verma (MIT)',
  },
  sources: {
    alt: 'A git source',
    file: 'sources.svg',
    license: 'mit',
    source: 'https://github.com/realvjy/illlustrations',
    credit: 'illlustrations by Vijay Verma (MIT)',
  },
  'service-accounts': {
    alt: 'A service account',
    file: 'service-accounts.svg',
    license: 'mit',
    source: 'https://github.com/realvjy/illlustrations',
    credit: 'illlustrations by Vijay Verma (MIT)',
  },
  access: {
    alt: 'Access control',
    file: 'access.svg',
    license: 'mit',
    source: 'https://github.com/realvjy/illlustrations',
    credit: 'illlustrations by Vijay Verma (MIT)',
  },
  browse: {
    alt: 'Browsing files',
    file: 'browse.svg',
    license: 'mit',
    source: 'https://github.com/realvjy/illlustrations',
    credit: 'illlustrations by Vijay Verma (MIT)',
  },
};

export const ART: Record<ArtTopic, ArtAsset> = Object.fromEntries(
  ART_TOPICS.map((topic) => {
    const definition = DEFINITIONS[topic];
    const src = urlFor(definition.file);

    return [topic, { ...definition, src, status: src ? 'ready' : 'pending' }];
  }),
) as Record<ArtTopic, ArtAsset>;
