import { Button } from '@vyzorix/ui';
import { EmptySurface } from '@/ui/components/shared/surface-state';

export interface DeviceListEmptyProps {
  filtered: boolean;
  onClearFilters: () => void;
}

export function DeviceListEmpty({ filtered, onClearFilters }: DeviceListEmptyProps) {
  return (
    <EmptySurface
      illustration="overview"
      title={filtered ? 'No devices match these filters' : 'No devices yet'}
      detail={
        filtered
          ? 'Adjust the search or filters to see more of the estate.'
          : 'Devices appear here after they are enrolled in this organisation.'
      }
      actions={
        filtered ? (
          <Button variant="secondary" onClick={onClearFilters}>
            Clear filters
          </Button>
        ) : undefined
      }
    />
  );
}
