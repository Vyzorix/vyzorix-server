import type { ComponentType } from 'react';
import {
  ActionsIcon,
  BracketsIcon,
  BranchIcon,
  ChangelogIcon,
  CheckCircleIcon,
  CoffeeIcon,
  ConnectionBrokenIcon,
  ConnectionIcon,
  CpuIcon,
  DocumentIcon,
  DocumentsIcon,
  DoorIcon,
  EcosystemIcon,
  HourglassIcon,
  ListOrderedIcon,
  LockIcon,
  NorthStarIcon,
  PeopleIcon,
  PersonIcon,
  ReadIcon,
  ReportIcon,
  SearchIcon,
  SettingsIcon,
  StackIcon,
  TerminalIcon,
  VideoIcon,
  WorkflowIcon,
  type OctovisualProps,
} from '@primer/octovisuals-react';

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

export type ArtVisual = ComponentType<OctovisualProps>;

export type ArtLicense = 'octovisuals' | 'own' | 'pending';

export interface ArtAsset {
  alt: string;
  icon?: ArtVisual;
  license: ArtLicense;
  source?: string;
  credit?: string;
  status: 'ready' | 'pending';
}

const SOURCE = 'https://www.npmjs.com/package/@primer/octovisuals-react';
const CREDIT = 'GitHub Primer Octovisuals (@primer/octovisuals-react, UNLICENSED)';

function octovisual(alt: string, icon: ArtVisual): Omit<ArtAsset, 'status'> {
  return { alt, icon, license: 'octovisuals', source: SOURCE, credit: CREDIT };
}

const DEFINITIONS: Record<ArtTopic, Omit<ArtAsset, 'status'>> = {
  'terminal-overview': octovisual('A terminal session running inside a device container', TerminalIcon),
  'terminal-getting-started': octovisual('A person getting started with a command line', CoffeeIcon),
  'terminal-cli': octovisual('The Vyzorix CLI listing the commands a session may run', BracketsIcon),
  'terminal-toolbar': octovisual('The terminal toolbar and the controls it carries', SettingsIcon),
  'terminal-keys': octovisual('A keyboard with the terminal shortcut keys highlighted', ListOrderedIcon),
  'terminal-recording': octovisual('A recorded terminal session', VideoIcon),
  'terminal-files': octovisual('A file browser over the container filesystem', DocumentsIcon),
  'terminal-adb': octovisual('A phone paired to a wireless-debugging shell', ConnectionIcon),
  'terminal-docker': octovisual('A container runtime with the Docker engine', StackIcon),
  'terminal-security': octovisual('A shield representing scoped access to a device', LockIcon),

  'empty-sessions': octovisual('No open terminal sessions', HourglassIcon),
  'empty-files': octovisual('An empty folder', DocumentIcon),
  'empty-recordings': octovisual('No recorded sessions', ReadIcon),
  'error-offline': octovisual('A device that is offline', ConnectionBrokenIcon),
  'error-access': octovisual('A locked door representing no access', DoorIcon),

  updates: octovisual('An update being delivered to a device', ChangelogIcon),
  provisioning: octovisual('A git repository provisioning a device', WorkflowIcon),
  telemetry: octovisual('A telemetry dashboard', ReportIcon),
  commands: octovisual('Commands being sent to a device', ActionsIcon),
  overview: octovisual('An overview of a device', NorthStarIcon),
  members: octovisual('The members of an organization', PeopleIcon),
  credentials: octovisual('Credentials and secrets', LockIcon),
  mfa: octovisual('A second authentication factor', CheckCircleIcon),
  providers: octovisual('Connected service providers', EcosystemIcon),
  resources: octovisual('Provisioned resources', CpuIcon),
  scheduler: octovisual('A scheduled job', HourglassIcon),
  sources: octovisual('A git source', BranchIcon),

  'service-accounts': octovisual('A service account', PersonIcon),
  access: octovisual('Access control', DoorIcon),
  browse: octovisual('Browsing files', SearchIcon),
};

export const ART: Record<ArtTopic, ArtAsset> = Object.fromEntries(
  ART_TOPICS.map((topic) => {
    const definition = DEFINITIONS[topic];
    return [topic, { ...definition, status: definition.icon ? 'ready' : 'pending' }];
  }),
) as Record<ArtTopic, ArtAsset>;
