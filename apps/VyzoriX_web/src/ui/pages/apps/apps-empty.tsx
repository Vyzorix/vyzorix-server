import { css } from '@emotion/css';
import { Link } from '@tanstack/react-router';
import { Button, useStyles2, type VyzorixTheme } from '@vyzorix/ui';
import { ArtSurface } from '@/ui/components/shared/surface-state';
import { DocHint } from '@/ui/components/shared/doc-hint';
import { StepsList, type StepItem } from '@/ui/components/shared/steps-list';
import { DOCS_CONTAINER, DOCS_PROVISIONING } from '@/lib/docs';

export interface AppsEmptyProps {
  canRead: boolean;
  canWrite: boolean;
  canProvision: boolean;
  canReadProvisioning: boolean;
}

const STEPS: StepItem[] = [
  {
    title: 'Connect the git repository',
    detail: 'A provider holds the repository and its credential. Private repositories need a token here.',
    to: '/app/admin/provisioning',
    search: { tab: 'providers' },
    icon: 'code',
  },
  {
    title: 'Point a source at the manifests',
    detail: 'A source maps a path in that repository to this estate. Each device reads devices/<id>/vyzorix.toml.',
    to: '/app/admin/provisioning',
    search: { tab: 'sources' },
    icon: 'file-code',
  },
  {
    title: 'Sync the source',
    detail: 'The server reads the manifests and creates the app install for this device.',
    to: '/app/admin/provisioning',
    search: { tab: 'sources' },
    icon: 'refresh-cw',
  },
  {
    title: 'Watch the app land here',
    detail: 'The container installs it, then this page shows its state, exposure and controls.',
    to: '/app/admin/provisioning',
    search: { tab: 'resources' },
    icon: 'box',
  },
];

export function AppsEmpty({ canRead, canWrite, canProvision, canReadProvisioning }: AppsEmptyProps) {
  if (!canRead) {
    return (
      <ArtSurface
        topic="error-access"
        title="No access to hosted apps"
        detail="Your role does not include hosted apps for this organisation. An administrator can grant hosted apps read access."
      />
    );
  }

  if (canProvision) {
    return <ProvisioningSteps />;
  }

  if (canReadProvisioning) {
    return (
      <div className={stylesWrap}>
        <ArtSurface
          topic="provisioning"
          title="Nothing is deployed into this container yet"
          detail="Applications arrive through provisioning, from a git repository. Your role can read provisioning but not change it, so an administrator installs the first app."
          actions={
            <Link to="/app/admin/provisioning" search={{ tab: 'getting-started' } as never} className={stylesLink}>
              <Button variant="secondary" icon="arrow-right" iconPlacement="right">
                See how provisioning works
              </Button>
            </Link>
          }
        />
        <DocHint
          href={DOCS_PROVISIONING}
          label="Read the provisioning guide"
          newUser="New here? A provisioned source installs the applications described in your repository into this device's container. The guide walks through providers, sources and syncs."
          returning={[
            'Welcome back. The provisioning overview shows every source and what it installed.',
            'Pick up where you left off: providers, sources, then the install on this device.',
          ]}
          familiar="The provisioning guide covers the manifest layout, credentials and sync behaviour."
        />
      </div>
    );
  }

  if (canWrite) {
    return (
      <div className={stylesWrap}>
        <ArtSurface
          topic="resources"
          title="Nothing is deployed into this container yet"
          detail="You can start, stop and expose an app here, but installing one is provisioning work: an administrator connects the source that installs it."
        />
        <DocHint
          href={DOCS_PROVISIONING}
          label="How apps get installed"
          newUser="New here? Apps are declared in a git repository and installed by provisioning. Once an administrator syncs a source, the app appears here with its controls."
          returning={[
            'Welcome back. Apps appear here after a provisioning sync installs them.',
            'Nothing to control yet. The provisioning guide explains where the app comes from.',
          ]}
          familiar="Provisioning installs the app; this page only controls it."
        />
      </div>
    );
  }

  return (
    <div className={stylesWrap}>
      <ArtSurface
        topic="resources"
        title="This device has no applications deployed into the container yet"
        detail="An administrator provisions apps from a git repository, and they appear here once the container has installed them."
      />
      <DocHint
        href={DOCS_CONTAINER}
        label="What runs in the container"
        newUser="New here? Every Vyzorix device runs a Debian container. Apps are installed into it by provisioning, then controlled from this page."
        returning={[
          'The container is running; no app has been installed into it yet.',
          'Nothing is installed yet. The container guide explains what lives inside it.',
        ]}
        familiar="No installed apps. The container guide covers the runtime layout."
      />
    </div>
  );
}

function ProvisioningSteps() {
  const styles = useStyles2(getStyles);

  return (
    <div className={styles.wrap}>
      <ArtSurface
        topic="provisioning"
        title="This device has no applications yet"
        detail="Applications are described in a git repository and installed into the device container by provisioning. Four steps, and this page fills up."
        size={180}
      />

      <StepsList steps={STEPS} label="How to install the first application" />

      <div className={styles.actions}>
        <Link to="/app/admin/provisioning" search={{ tab: 'providers' } as never} className={styles.link}>
          <Button variant="primary" icon="plus">
            Open provisioning
          </Button>
        </Link>
        <Link to="/app/admin/provisioning" search={{ tab: 'getting-started' } as never} className={styles.link}>
          <Button variant="secondary" fill="text" iconPlacement="right" icon="arrow-right">
            Start with the guide
          </Button>
        </Link>
      </div>

      <DocHint
        href={DOCS_PROVISIONING}
        label="Read the provisioning guide"
        newUser="New here? A provisioned source reads your repository and installs the applications it describes into the container on this device. Start with the provider, then the source, then sync."
        returning={[
          'Welcome back. Connect a source and sync it; the install appears here.',
          'Pick up where you left off: provider, source, sync, app.',
        ]}
        familiar="The provisioning guide covers manifest layout, credentials and sync behaviour."
      />
    </div>
  );
}

const stylesWrap = css({ display: 'flex', flexDirection: 'column', gap: 12 });

const stylesLink = css({ display: 'inline-flex', textDecoration: 'none' });

const getStyles = (theme: VyzorixTheme) => ({
  wrap: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(2) }),
  actions: css({ display: 'flex', alignItems: 'center', justifyContent: 'center', gap: theme.spacing(1), flexWrap: 'wrap' }),
  link: css({ display: 'inline-flex', textDecoration: 'none' }),
});
