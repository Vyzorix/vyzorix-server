import { useNavigate } from '@tanstack/react-router';
import { Button } from '@vyzorix/ui';
import { StatusSurface } from '@/ui/components/shared/surface-state';

export interface DeviceAppsTabProps {
  imei: string;
}

export function DeviceAppsTab({ imei }: DeviceAppsTabProps) {
  const navigate = useNavigate();
  return (
    <StatusSurface
      illustration="resources"
      tone="progress"
      title="Apps are next"
      detail="The device app surface is being built. The deploy contract already stores the signed config, secrets and credentials for this device."
      actions={
        <Button
          variant="secondary"
          size="sm"
          onClick={() => void navigate({ to: '/app/apps', search: { imei } as never })}
        >
          Open apps
        </Button>
      }
    />
  );
}
