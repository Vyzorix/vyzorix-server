import { useEffect } from 'react';
import { useRouterState } from '@tanstack/react-router';
import { useGetMePreferences, usePatchMePreferences } from '@/generated-rq/settings/user-settings';
import { useAuthStore } from '@/stores';
import { useThemeStore } from '@/stores/theme-store';
import { isThemeId, resolveThemeId } from '@/lib/theme';

const THEME_KEY = 'theme';

export function useThemeScope() {
  const isAuthenticated = useAuthStore((s) => s.isAuthenticated);
  const pathname = useRouterState({ select: (state) => state.location.pathname });

  const outsideOrganization = pathname === '/app';
  const { data } = useGetMePreferences({
    query: { enabled: isAuthenticated && !outsideOrganization },
  });

  const serverTheme = data?.theme;

  useEffect(() => {
    if (!isAuthenticated) return;

    if (outsideOrganization) {
      useThemeStore.getState().restoreAppTheme();
      return;
    }
    if (!isThemeId(serverTheme)) return;
    useThemeStore.getState().adoptServerTheme(resolveThemeId(serverTheme));
  }, [isAuthenticated, outsideOrganization, serverTheme]);
}

export function useUpdateThemePreference() {
  const mutation = usePatchMePreferences();
  const isAuthenticated = useAuthStore((s) => s.isAuthenticated);

  const setThemePreference = (id: string) => {
    useThemeStore.getState().setTheme(id);
    if (!isAuthenticated) return;
    mutation.mutate({ data: { preferences: { [THEME_KEY]: resolveThemeId(id) } } });
  };

  return { setThemePreference, isSaving: mutation.isPending, error: mutation.error };
}
