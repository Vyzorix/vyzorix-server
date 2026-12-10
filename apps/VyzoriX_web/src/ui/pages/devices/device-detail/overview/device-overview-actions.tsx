import { css } from '@emotion/css';
import { useNavigate } from '@tanstack/react-router';
import { useStyles2, type VyzorixTheme } from '@vyzorix/ui';
import { DeviceSurfaceAction } from '@/ui/components/shared/permission-action';
import type { DeviceDetailTab } from '../types';

export interface DeviceOverviewActionsProps {
  imei: string;
  onTabChange: (tab: DeviceDetailTab) => void;
  isOwner?: boolean;
}

interface ActionRowProps {
  title: string;
  description: string;
  onClick: () => void;
}

function ActionRow({ title, description, onClick }: ActionRowProps) {
  const styles = useStyles2(getStyles);
  return (
    <button type="button" className={styles.row} onClick={onClick}>
      <span className={styles.copy}>
        <span className={styles.title}>{title}</span>
        <span className={styles.description}>{description}</span>
      </span>
      <svg
        className={styles.chevron}
        width="16"
        height="16"
        viewBox="0 0 24 24"
        fill="none"
        stroke="currentColor"
        strokeWidth="2"
        strokeLinecap="round"
        strokeLinejoin="round"
        aria-hidden
      >
        <path d="m9 18 6-6-6-6" />
      </svg>
    </button>
  );
}

export function DeviceOverviewActions({
  imei,
  onTabChange,
  isOwner = false,
}: DeviceOverviewActionsProps) {
  const styles = useStyles2(getStyles);
  const navigate = useNavigate();

  return (
    <div className={styles.list}>
      <DeviceSurfaceAction surface="commands" level="write">
        <ActionRow
          title="Send a command"
          description="Wake the updater, check for updates, or run a status check."
          onClick={() => onTabChange('commands')}
        />
      </DeviceSurfaceAction>
      <DeviceSurfaceAction surface="logs" level="read">
        <ActionRow
          title="View logs"
          description="Read the device's event log and filter by type."
          onClick={() => onTabChange('logs')}
        />
      </DeviceSurfaceAction>
      {isOwner ? (
        <DeviceSurfaceAction surface="diagnostics" level="read">
          <ActionRow
            title="Diagnostics"
            description="Inspect health, performance, and recommended actions."
            onClick={() => onTabChange('diagnostics')}
          />
        </DeviceSurfaceAction>
      ) : null}
      <DeviceSurfaceAction surface="terminal" level="write">
        <ActionRow
          title="Open terminal"
          description="Start a recorded shell session inside the device."
          onClick={() => void navigate({ to: '/app/terminal', search: { imei } as never })}
        />
      </DeviceSurfaceAction>
    </div>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  list: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(1) }),
  row: css({
    display: 'flex',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: theme.spacing(2),
    width: '100%',
    padding: `${theme.spacing(1.75)} ${theme.spacing(2)}`,
    border: 'none',
    borderRadius: theme.shape.radius.default,
    background: theme.colors.primary.main,
    color: theme.colors.primary.contrastText,
    fontFamily: 'inherit',
    textAlign: 'left',
    cursor: 'pointer',
    transition: 'background-color .15s, transform .15s',
    '&:hover': { background: theme.colors.primary.mainEmphasis, color: theme.colors.primary.contrastText },
    '&:active': { transform: 'scale(.995)' },
    '&:focus-visible': { outline: '2px solid #f2d9e0', outlineOffset: 2 },
  }),
  copy: css({ display: 'flex', flexDirection: 'column', gap: 2, minWidth: 0 }),
  title: css({
    fontSize: theme.typography.sm.fontSize,
    fontWeight: 600,
    color: theme.colors.primary.contrastText,
  }),
  description: css({
    fontSize: theme.typography.sm.fontSize,
    color: theme.colors.primary.contrastText,
    opacity: 0.8,
    overflowWrap: 'anywhere',
  }),
  chevron: css({ flex: '0 0 auto', color: theme.colors.primary.contrastText, opacity: 0.8 }),
});
