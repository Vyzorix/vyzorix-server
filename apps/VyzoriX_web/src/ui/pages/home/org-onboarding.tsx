import { css } from '@emotion/css';
import { Link } from '@tanstack/react-router';
import { Button, useStyles2 } from '@vyzorix/ui';
import { ArtSurface } from '@/ui/components/shared/surface-state';
import { DocHint } from '@/ui/components/shared/doc-hint';
import { StepsList, type StepItem } from '@/ui/components/shared/steps-list';
import { DOCS_ACCOUNTS } from '@/lib/docs';

const STEPS: StepItem[] = [
  {
    title: 'Name the organisation',
    detail: 'It is the boundary for devices, alerts, logs and people. You become its first administrator.',
    icon: 'users',
    to: '/app/organizations/new',
  },
  {
    title: 'Invite the people who help',
    detail: 'Members get only the permissions you grant them, so an operator can run commands without seeing secrets.',
    icon: 'user-plus',
  },
  {
    title: 'Enrol a phone',
    detail: 'Install the agent on an Android phone and approve it. Devices, terminal and updates appear once one joins.',
    icon: 'smartphone',
  },
];

export function OrgOnboarding() {
  const styles = useStyles2(getStyles);

  return (
    <div className={styles.wrap}>
      <ArtSurface
        topic="members"
        title="Create your organisation to open the console"
        detail="Your account is ready. An organisation is what devices, alerts, logs and people belong to — create one and the rest of the console appears."
        actions={
          <Link to="/app/organizations/new" className={styles.link}>
            <Button variant="primary" icon="plus">
              Create your organisation
            </Button>
          </Link>
        }
      />

      <StepsList steps={STEPS} label="What happens after you create an organisation" />

      <DocHint
        href={DOCS_ACCOUNTS}
        label="Read about accounts and organisations"
        newUser="New here? An account can belong to several organisations, and each one keeps its own devices, members and audit trail. You can create your first one now and add others later."
        returning={[
          'Welcome back. Create an organisation to pick up where you left off.',
          'No organisation yet — create one and the console opens up.',
        ]}
        familiar="Accounts and organisations are covered in the accounts guide."
      />
    </div>
  );
}

const getStyles = () => ({
  wrap: css({ display: 'flex', flexDirection: 'column', gap: 12 }),
  link: css({ display: 'inline-flex', textDecoration: 'none' }),
});
