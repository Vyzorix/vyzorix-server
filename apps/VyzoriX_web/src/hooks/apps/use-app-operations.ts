import { useCallback, useEffect, useState } from 'react';
import { useQueryClient } from '@tanstack/react-query';
import {
  getGetDeviceImeiAppsNameEnvQueryKey,
  getGetDeviceImeiAppsNameQueryKey,
  getGetDeviceImeiAppsNameSettingsQueryKey,
  getGetDeviceImeiAppsQueryKey,
  useDeleteDeviceImeiAppsNameEnvKey,
  usePatchDeviceImeiAppsNameSettings,
  usePostDeviceImeiAppsNameExpose,
  usePostDeviceImeiAppsNameRestart,
  usePostDeviceImeiAppsNameStart,
  usePostDeviceImeiAppsNameStop,
  usePostDeviceImeiAppsNameUnexpose,
  usePostDeviceImeiAppsRefresh,
  usePutDeviceImeiAppsNameEnv,
} from '@/generated-rq/hosted-apps/hosted-apps';
import { useGetCommandDispatchIdStatus } from '@/generated-rq/commands/device-commands';
import { operationStatus } from '@/lib/apps/domain';
import type {
  AppBind,
  AppOperation,
  EnvApplyMode,
  EnvStepUpMode,
  OperationStatus,
} from '@/lib/apps/types';

const POLL_MS = 1500;

interface DispatchResult {
  dispatchId?: string;
  status?: string;
}

function operationFrom(
  action: AppOperation['action'],
  app: string | undefined,
  result: DispatchResult,
  fallback: OperationStatus,
): AppOperation {
  const status = result.status ? operationStatus(result.status) : fallback;
  return { action, app, dispatchId: result.dispatchId, status };
}

export function useAppsOperations(imei: string) {
  const queryClient = useQueryClient();
  const [operation, setOperation] = useState<AppOperation | null>(null);

  const invalidateList = useCallback(() => {
    void queryClient.invalidateQueries({ queryKey: getGetDeviceImeiAppsQueryKey(imei) });
  }, [queryClient, imei]);

  const invalidateApp = useCallback(
    (name: string) => {
      invalidateList();
      void queryClient.invalidateQueries({ queryKey: getGetDeviceImeiAppsNameQueryKey(imei, name) });
    },
    [invalidateList, queryClient, imei],
  );

  const statusQuery = useGetCommandDispatchIdStatus(operation?.dispatchId ?? '', {
    query: {
      enabled: Boolean(operation?.dispatchId) && operation?.status === 'pending',
      refetchInterval: POLL_MS,
      retry: false,
    },
  });

  useEffect(() => {
    if (!operation || operation.status !== 'pending') return;
    const data = statusQuery.data;
    if (!data) return;
    const status = operationStatus(data.status);
    if (status === 'pending') return;

    const result = { ...operation, status, message: data.failureReason || data.result };
    setOperation((current) =>
      current && current.dispatchId === operation.dispatchId ? result : current,
    );
    invalidateList();
  }, [statusQuery.data, operation, invalidateList]);

  const start = usePostDeviceImeiAppsNameStart({
    mutation: {
      onSuccess: (result, vars) => {
        setOperation(operationFrom('start', vars.name, result, 'pending'));
        invalidateApp(vars.name);
      },
    },
  });

  const stop = usePostDeviceImeiAppsNameStop({
    mutation: {
      onSuccess: (result, vars) => {
        setOperation(operationFrom('stop', vars.name, result, 'pending'));
        invalidateApp(vars.name);
      },
    },
  });

  const restart = usePostDeviceImeiAppsNameRestart({
    mutation: {
      onSuccess: (result, vars) => {
        setOperation(operationFrom('restart', vars.name, result, 'pending'));
        invalidateApp(vars.name);
      },
    },
  });

  const exposeMut = usePostDeviceImeiAppsNameExpose({
    mutation: {
      onSuccess: (result, vars) => {
        setOperation(operationFrom('expose', vars.name, result, 'completed'));
        invalidateApp(vars.name);
      },
    },
  });

  const unexposeMut = usePostDeviceImeiAppsNameUnexpose({
    mutation: {
      onSuccess: (result, vars) => {
        setOperation(operationFrom('unexpose', vars.name, result, 'pending'));
        invalidateApp(vars.name);
      },
    },
  });

  const putEnv = usePutDeviceImeiAppsNameEnv({
    mutation: {
      onSuccess: (result, vars) => {
        const fallback: OperationStatus = result.applied ? 'completed' : 'pending';
        setOperation(operationFrom('env', vars.name, result, fallback));
        void queryClient.invalidateQueries({
          queryKey: getGetDeviceImeiAppsNameEnvQueryKey(imei, vars.name),
        });
        invalidateApp(vars.name);
      },
    },
  });

  const deleteEnv = useDeleteDeviceImeiAppsNameEnvKey({
    mutation: {
      onSuccess: (_result, vars) => {
        setOperation({ action: 'env', app: vars.name, status: 'completed' });
        void queryClient.invalidateQueries({
          queryKey: getGetDeviceImeiAppsNameEnvQueryKey(imei, vars.name),
        });
        invalidateApp(vars.name);
      },
    },
  });

  const patchSettings = usePatchDeviceImeiAppsNameSettings({
    mutation: {
      onSuccess: (_result, vars) => {
        setOperation({ action: 'settings', app: vars.name, status: 'completed' });
        void queryClient.invalidateQueries({
          queryKey: getGetDeviceImeiAppsNameSettingsQueryKey(imei, vars.name),
        });
      },
    },
  });

  const refreshMut = usePostDeviceImeiAppsRefresh({
    mutation: {
      onSuccess: () => {
        setOperation({ action: 'refresh', status: 'completed' });
        invalidateList();
      },
    },
  });

  const control = {
    isPending: start.isPending || stop.isPending || restart.isPending,
    mutate: (vars: { name: string; action: 'start' | 'stop' | 'restart' }) => {
      const payload = { imei, name: vars.name };
      if (vars.action === 'start') start.mutate(payload);
      else if (vars.action === 'stop') stop.mutate(payload);
      else restart.mutate(payload);
    },
  };

  const expose = {
    isPending: exposeMut.isPending,
    mutate: (vars: { name: string; bind: AppBind }) =>
      exposeMut.mutate({ imei, name: vars.name, data: { bind: vars.bind } }),
  };

  const unexpose = {
    isPending: unexposeMut.isPending,
    mutate: (vars: { name: string }) => unexposeMut.mutate({ imei, name: vars.name }),
  };

  const saveEnv = {
    isPending: putEnv.isPending,
    mutate: (vars: { name: string; rows: { key: string; value: string }[]; restart: boolean }) =>
      putEnv.mutate({ imei, name: vars.name, data: { vars: vars.rows, restart: vars.restart } }),
  };

  const removeEnv = {
    isPending: deleteEnv.isPending,
    mutate: (vars: { name: string; key: string }) =>
      deleteEnv.mutate({ imei, name: vars.name, key: vars.key }),
  };

  const saveSettings = {
    isPending: patchSettings.isPending,
    mutate: (vars: {
      name: string;
      envApplyMode?: EnvApplyMode | string;
      envStepUpMode?: EnvStepUpMode | string;
    }) =>
      patchSettings.mutate({
        imei,
        name: vars.name,
        data: { envApplyMode: vars.envApplyMode, envStepUpMode: vars.envStepUpMode },
      }),
  };

  const refresh = {
    isPending: refreshMut.isPending,
    mutate: () => refreshMut.mutate({ imei }),
  };

  const isBusy =
    operation?.status === 'pending' ||
    control.isPending ||
    expose.isPending ||
    unexpose.isPending ||
    saveEnv.isPending ||
    removeEnv.isPending ||
    saveSettings.isPending ||
    refresh.isPending;

  return {
    operation,
    clearOperation: () => setOperation(null),
    isBusy,
    control,
    expose,
    unexpose,
    saveEnv,
    removeEnv,
    saveSettings,
    refresh,
  };
}
