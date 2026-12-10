export const DOCS_BASE = 'https://vyzorix.github.io/documentation';

export const DOCS_INDEX = `${DOCS_BASE}/document-index/`;
export const DOCS_OVERVIEW = `${DOCS_BASE}/overview/`;
export const DOCS_UPDATES = `${DOCS_BASE}/updates/`;
export const DOCS_ASSETS = `${DOCS_BASE}/assets/`;

export interface KindDoc {

  label: string;
  href: string;

  blurb: string;
}

export const KIND_DOCS: Record<string, KindDoc> = {
  apk: {
    label: 'The Android service',
    href: `${DOCS_BASE}/android/`,
    blurb: 'How the agent is installed and updated, and why the final install needs a tap.',
  },
  cli: {
    label: 'The on-device CLI',
    href: `${DOCS_BASE}/device-cli/`,
    blurb: 'The supervisor and the app-* CLI that run inside the container.',
  },
  adb: {
    label: 'Using a device',
    href: `${DOCS_BASE}/android-usage/`,
    blurb: 'The wireless-debugging shell tier and the Android APIs it exposes.',
  },
  docker: {
    label: 'The Debian container',
    href: `${DOCS_BASE}/container/`,
    blurb: 'How to install Docker in the container and switch the runtime on.',
  },
  runsc: {
    label: 'The Debian container',
    href: `${DOCS_BASE}/container/`,
    blurb: 'gVisor (runsc): the sandboxed runtime the container can use.',
  },
  'container-tier': {
    label: 'The Debian container',
    href: `${DOCS_BASE}/container/`,
    blurb: 'The full runtime tier: the userspace plus the container engines.',
  },
  'rootfs-core': {
    label: 'The Debian container',
    href: `${DOCS_BASE}/container/`,
    blurb: 'What the rootfs contains, and what survives a replacement.',
  },
  'rootfs-extended': {
    label: 'The Debian container',
    href: `${DOCS_BASE}/container/`,
    blurb: 'The optional tooling tier: git, python3, tmux and friends.',
  },
  builder: {
    label: 'The builder',
    href: `${DOCS_BASE}/builder/`,
    blurb: 'How artifacts are built, digested and published.',
  },
  template: {
    label: 'Deploying an application',
    href: `${DOCS_BASE}/deploy/`,
    blurb: 'A working self-host template to copy — deploy it as an app, it is not installed on a device.',
  },
  vfd: {
    label: 'Deploying an application',
    href: `${DOCS_BASE}/deploy/`,
    blurb: 'A working self-host template to copy — deploy it as an app, it is not installed on a device.',
  },
  manifest: {
    label: 'The manifest',
    href: `${DOCS_BASE}/manifest/`,
    blurb: 'The checksums and manifest a device verifies before it installs.',
  },
  other: {
    label: 'Document index',
    href: DOCS_INDEX,
    blurb: 'Browse every guide.',
  },
};
