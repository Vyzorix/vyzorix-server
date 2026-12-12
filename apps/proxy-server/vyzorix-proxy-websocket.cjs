'use strict';

const net = require('node:net');
const tls = require('node:tls');
const { URL } = require('node:url');
var cfg = require('./vyzorix-proxy-config.cjs');
var logger = require('./vyzorix-proxy-logger.cjs');
var sessionStore = require('./vyzorix-proxy-session-store.cjs');

var config = cfg.config;
var debug = logger.debug;
var error = logger.error;
var info = logger.info;
var getSession = sessionStore.getSession;

var DEVICE_STREAM = /^\/v1\/device\/[^/]+\/stream$/;
var TERMINAL_STREAM = /^\/v1\/dashboard\/device\/[^/]+\/terminal$/;

function attachWebSocketProxy(server) {
  server.on('upgrade', function (req, socket, head) {
    handleUpgrade(req, socket, head).catch(function (err) {
      error('WS upgrade error', { error: err.message });
      try {
        socket.write('HTTP/1.1 500 Internal Server Error\r\n\r\n');
        socket.destroy();
      } catch {  }
    });
  });

  info('WebSocket proxy ready');
}

async function handleUpgrade(req, socket, head) {
  var rawPathname = new URL(req.url || '/', 'http://localhost').pathname;

  var pathname = rawPathname;
  if (pathname.startsWith('/api/') || pathname === '/api') {
    pathname = pathname.slice(4);
  }

  var isDeviceStream = DEVICE_STREAM.test(pathname);
  var isTerminalStream = TERMINAL_STREAM.test(pathname);

  if (!isDeviceStream && !isTerminalStream) {
    socket.write('HTTP/1.1 404 Not Found\r\n\r\n');
    socket.destroy();
    return;
  }

  // The terminal route is authenticated by the Go API's session middleware; the
  // browser only holds the proxy session, so the API session must be re-injected.
  var sess = isTerminalStream ? getSession(req.headers.cookie) : null;
  if (isTerminalStream && !sess) {
    socket.write('HTTP/1.1 401 Unauthorized\r\n\r\n');
    socket.destroy();
    return;
  }

  var apiTargetUrl = new URL(config.apiTarget);
  var apiPort = parseInt(apiTargetUrl.port, 10) || (apiTargetUrl.protocol === 'https:' ? 443 : 80);
  var apiHost = apiTargetUrl.hostname;

  var search = new URL(req.url || '/', 'http://localhost').search;
  var forwardUrl = search ? pathname + search : pathname;
  var reqLine = 'GET ' + forwardUrl + ' HTTP/1.1\r\n';
  var headerLines = [];

  var headersToCopy = [
    'host', 'upgrade', 'connection', 'sec-websocket-key',
    'sec-websocket-version', 'sec-websocket-protocol',
    'sec-websocket-extensions', 'origin',
  ];

  headersToCopy.forEach(function (h) {
    var val = req.headers[h];
    if (val !== undefined) {

      if (h === 'host') {
        headerLines.push('Host: ' + apiHost + ':' + apiPort);
      } else {
        headerLines.push(h + ': ' + val);
      }
    }
  });

  // The Host header above is rewritten to the API target; preserve the
  // browser-facing host so the API's same-origin check can validate the Origin.
  // Prefer an upstream X-Forwarded-Host (set by the platform ingress) over Host,
  // which may already name the internal proxy address.
  var forwardedHost = req.headers['x-forwarded-host'] || req.headers.host;
  if (forwardedHost) {
    headerLines.push('X-Forwarded-Host: ' + forwardedHost);
  }
  headerLines.push('X-Forwarded-Proto: ' + (req.headers['x-forwarded-proto'] || 'http'));

  // Do not synthesise an Origin for a client that sent none. A device is not a
  // browser: the API's origin check explicitly allows an empty Origin, while a
  // synthetic `http://<api target>` is rejected as a non-secure origin and 403s
  // every device WebSocket. Browser upgrades already carry their real Origin
  // (forwarded above), so they keep working.

  if (isTerminalStream) {
    var cookies = [];
    if (sess.apiSessionCookie) {
      cookies.push('vyz_session=' + sess.apiSessionCookie);
    }
    if (sess.csrfCookie) {
      cookies.push('_csrf=' + sess.csrfCookie);
    }
    if (cookies.length > 0) {
      headerLines.push('Cookie: ' + cookies.join('; '));
    }
    if (sess.accessToken) {
      headerLines.push('Authorization: Bearer ' + sess.accessToken);
    }
    if (sess.organizationId) {
      headerLines.push('X-Organization-ID: ' + sess.organizationId);
    }
  }

  var rawRequest = reqLine + headerLines.join('\r\n') + '\r\n\r\n';

  debug('WS upgrade forwarding', {
    path: pathname,
    terminal: isTerminalStream,
    target: apiHost + ':' + apiPort,
  });

  function onUpstreamConnect() {
    upstream.write(rawRequest);

    if (head && head.length > 0) {
      upstream.write(head);
    }

    debug('WS upstream connected', { path: pathname });

    socket.pipe(upstream);
    upstream.pipe(socket);
  }

  // Follow the target's scheme: a Codespace is wss, so the upstream socket
  // must be TLS. servername is the target host for SNI.
  var upstream = apiTargetUrl.protocol === 'https:'
    ? tls.connect({ host: apiHost, port: apiPort, servername: apiHost }, onUpstreamConnect)
    : net.connect(apiPort, apiHost, onUpstreamConnect);

  var cleaned = false;
  function cleanup(reason) {
    if (cleaned) return;
    cleaned = true;
    debug('WS connection closed', { path: pathname, reason: reason });
    try { socket.destroy(); } catch {  }
    try { upstream.destroy(); } catch {  }
  }

  socket.on('error', function (err) {
    error('WS browser socket error', { error: err.message, path: pathname });
    cleanup('browser_error');
  });

  upstream.on('error', function (err) {
    error('WS upstream socket error', { error: err.message, path: pathname });
    cleanup('upstream_error');
  });

  socket.on('close', function () { cleanup('browser_close'); });
  upstream.on('close', function () { cleanup('upstream_close'); });
}

module.exports = { attachWebSocketProxy };
