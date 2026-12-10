import { useDeviceSurface } from '@/ui/components/shared/permission-action';

export interface FileAccess {
  read: boolean;
  write: boolean;
  delete: boolean;
  isLoading: boolean;
}

export function useFileAccess(): FileAccess {
  const surface = useDeviceSurface('terminal');

  return {
    read: surface.allowed,
    write: surface.write,
    delete: surface.delete,
    isLoading: surface.isLoading,
  };
}
