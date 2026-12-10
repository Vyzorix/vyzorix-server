import { HttpResponse, http, type HttpHandler } from 'msw';

const APP = {
  name: 'demo',
  desired: {
    name: 'demo',
    cmd: '/home/apps/demo/run.sh',
    dir: '/home/apps/demo',
    expose: 'loopback',
    autostart: true,
    purge: false,
    envKeys: ['TZ'],
    secrets: [],
    artifacts: [{ name: 'demo.tar', sha256: 'aaaa1111' }],
  },
  observed: {
    state: 'running',
    restarts: 1,
    autostart: true,
    port: 3000,
    exposure: {
      mode: 'loopback',
      bind: 'loopback',
      address: '127.0.0.1:3000',
      tokenRequired: false,
    },
  },
  drift: { state: 'in_sync' },
  actions: ['logs', 'events', 'stop', 'restart', 'unexpose'],
};

const SETTINGS = {
  app: 'demo',
  envApplyMode: 'restart',
  envStepUpMode: 'deploy_policy',
  defaults: { envApplyMode: 'restart', envStepUpMode: 'deploy_policy' },
  canEdit: true,
};

export function createHostedAppsHandlers(): HttpHandler[] {
  const list = '/v1/device/:imei/apps';
  const app = '/v1/device/:imei/apps/:name';

  return [
    http.get(list, ({ params }) =>
      HttpResponse.json({
        deviceId: String(params.imei),
        supervisor: { reachable: true, redactionSpecVersion: 1 },
        apps: [APP],
        configVersion: 1,
        observedAt: Date.now(),
        stale: false,
      }),
    ),
    http.post(`${list}/refresh`, ({ params }) =>
      HttpResponse.json({
        deviceId: String(params.imei),
        supervisor: { reachable: true, redactionSpecVersion: 1 },
        apps: [APP],
        configVersion: 1,
        observedAt: Date.now(),
        stale: false,
      }),
    ),
    http.get(app, ({ params }) =>
      HttpResponse.json({
        app: { ...APP, name: String(params.name) },
        deviceId: String(params.imei),
        configVersion: 1,
        observedAt: Date.now(),
        stale: false,
      }),
    ),
    http.get(`${app}/logs`, ({ params }) =>
      HttpResponse.json({
        app: String(params.name),
        output: 'hello-from-demo\nready',
        lines: 2,
        redacted: false,
        redactions: 0,
        truncated: false,
      }),
    ),
    http.get(`${app}/events`, ({ params }) =>
      HttpResponse.json({
        app: String(params.name),
        events: [
          {
            id: 'evt-1',
            app: String(params.name),
            type: 'started',
            at: Date.now(),
            actor: 'system',
          },
        ],
        truncated: false,
      }),
    ),
    http.get(`${app}/env`, ({ params }) =>
      HttpResponse.json({
        app: String(params.name),
        vars: [{ key: 'TZ', value: 'UTC', secret: false, source: 'manifest' }],
        redacted: false,
        redactions: 0,
      }),
    ),
    http.put(`${app}/env`, async ({ params, request }) => {
      const body = (await request.json()) as { restart?: boolean };
      return HttpResponse.json({
        app: String(params.name),
        status: 'completed',
        applied: true,
        restarted: body.restart !== false,
      });
    }),
    http.delete(`${app}/env/:key`, () => new HttpResponse(null, { status: 204 })),
    http.get(`${app}/settings`, ({ params }) =>
      HttpResponse.json({ ...SETTINGS, app: String(params.name) }),
    ),
    http.patch(`${app}/settings`, async ({ params, request }) => {
      const body = (await request.json()) as Record<string, unknown>;
      return HttpResponse.json({ ...SETTINGS, app: String(params.name), ...body });
    }),
    http.post(`${app}/start`, ({ params }) =>
      HttpResponse.json({
        app: String(params.name),
        command: 'APP_START',
        dispatchId: 'dispatch-start',
        status: 'pending',
      }),
    ),
    http.post(`${app}/stop`, ({ params }) =>
      HttpResponse.json({
        app: String(params.name),
        command: 'APP_STOP',
        dispatchId: 'dispatch-stop',
        status: 'pending',
      }),
    ),
    http.post(`${app}/restart`, ({ params }) =>
      HttpResponse.json({
        app: String(params.name),
        command: 'APP_RESTART',
        dispatchId: 'dispatch-restart',
        status: 'pending',
      }),
    ),
    http.post(`${app}/expose`, ({ params }) =>
      HttpResponse.json({
        app: String(params.name),
        dispatchId: 'dispatch-expose',
        status: 'pending',
        mode: 'loopback',
        bind: 'loopback',
        address: '127.0.0.1:3000',
        tokenRequired: false,
      }),
    ),
    http.post(`${app}/unexpose`, ({ params }) =>
      HttpResponse.json({
        app: String(params.name),
        command: 'APP_UNEXPOSE',
        dispatchId: 'dispatch-unexpose',
        status: 'pending',
      }),
    ),
  ];
}
