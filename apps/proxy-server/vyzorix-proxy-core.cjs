'use strict';

const http = require('node:http');
const https = require('node:https');
const { URL } = require('node:url');
var cfg = require('./vyzorix-proxy-config.cjs');
var logger = require('./vyzorix-proxy-logger.cjs');
var sessionStore = require('./vyzorix-proxy-session-store.cjs');
var signing = require('./vyzorix-proxy-signing.cjs');
var authInterceptor = require('./vyzorix-proxy-auth-interceptor.cjs');

var config = cfg.config;
var isAuthEndpoint = cfg.isAuthEndpoint;
var isAuthInterceptEndpoint = cfg.isAuthInterceptEndpoint;
var isStateChanging = cfg.isStateChanging;
var logRequest = logger.logRequest;
var info = logger.info;
var warn = logger.warn;
var error = logger.error;
var debug = logger.debug;
var getOrCreateSession = sessionStore.getOrCreateSession;
var getSession = sessionStore.getSession;
var sessionCookieHeader = sessionStore.sessionCookieHeader;
var clearSessionCookieHeader = sessionStore.clearSessionCookieHeader;
var extractCookie = sessionStore.extractCookie;
var destroySession = sessionStore.destroySession;
var signRequest = signing.signRequest;
var deriveAPIKeySigningSecret = signing.deriveAPIKeySigningSecret;
var interceptAuthResponse = authInterceptor.interceptAuthResponse;
var ensureCsrfToken = authInterceptor.ensureCsrfToken;

var HOP_BY_HOP = new Set([
  'connection', 'keep-alive', 'transfer-encoding', 'te',
  'trailer', 'upgrade', 'proxy-authorization', 'proxy-authenticate',
]);

var FORWARD_HEADERS = [
  'content-type', 'accept', 'accept-encoding', 'accept-language',
  'user-agent', 'x-api-key', 'x-organization-id', 'x-idempotency-key',
  'x-requested-with', 'x-device-fingerprint', 'origin',
  // The sealed console<->server channel. The channel headers are what make the
  // API seal its response and open the request body; without them a sealed request
  // would be answered in the clear, which is a silent downgrade. The signature
  // headers travel with them because the proxy cannot sign a body it cannot read.
  'x-vyzorix-channel', 'x-vyzorix-sealed', 'x-vyzorix-content-type',
  'x-vyzorix-signature', 'x-vyzorix-timestamp', 'x-vyzorix-nonce',
];

function isLoopbackAddress(address) {
  if (typeof address !== 'string' || address.length === 0) return false;
  var host = address;
  if (host.indexOf('::ffff:') === 0) host = host.slice(7);
  return host === '::1' || host === 'localhost' || host.indexOf('127.') === 0;
}

function resolveForwardedFor(reqHeaders, remoteAddress) {
  var forwardedFor = reqHeaders && reqHeaders['x-forwarded-for'];
  if (isLoopbackAddress(remoteAddress) && typeof forwardedFor === 'string' && forwardedFor.length > 0) {
    return forwardedFor;
  }
  return remoteAddress || undefined;
}

async function handleApiRequest(method, pathname, search, reqHeaders, reqBody, cookieHeader, remoteAddress) {
  var startTime = Date.now();
  var sess = getOrCreateSession(cookieHeader);

  // If the proxy session file was lost (fresh container, no volume yet), the
  // browser may still hold the Go session cookie. Adopt it so reads keep working
  // instead of dropping the user straight back to sign-in.
  if (!sess.apiSessionCookie) {
    var browserGoCookie = extractCookie(cookieHeader, 'vyz_session') || extractCookie(cookieHeader, 'session');
    if (browserGoCookie) {
      sess.apiSessionCookie = browserGoCookie;
      debug('Restored the API session from the browser cookie');
    }
  }

  var apiStrippedPath = pathname;
  if (pathname.startsWith('/api/') || pathname === '/api') {
    apiStrippedPath = pathname.slice(4);
  }
  var fullPath = search ? apiStrippedPath + search : apiStrippedPath;

  var hasApiKey = typeof reqHeaders['x-api-key'] === 'string' && reqHeaders['x-api-key'].startsWith('vxyz_');
  // A sealed body is ciphertext here and plaintext at the API, which decrypts it
  // before verifying the signature. Signing it here would therefore produce a
  // signature the API can never match, so the client's own signature is forwarded
  // untouched instead and the proxy signs only what it can actually read.
  var isSealedRequest =
    reqHeaders['x-vyzorix-sealed'] === '1' ||
    (typeof reqHeaders['content-type'] === 'string' &&
      reqHeaders['content-type'].indexOf('application/vnd.vyzorix.sealed') === 0);

  var needsSigning =
    config.signRequests &&
    !isSealedRequest &&
    !isAuthEndpoint(apiStrippedPath) &&
    (isStateChanging(method) || sess.signingKey !== null || hasApiKey);

  var needsCsrf = isStateChanging(method);

  var outHeaders = {};

  FORWARD_HEADERS.forEach(function (h) {
    var val = reqHeaders[h];
    if (typeof val === 'string') {
      outHeaders[h] = val;
    } else if (Array.isArray(val)) {
      outHeaders[h] = val.join(', ');
    }
  });

  var forwardedFor = resolveForwardedFor(reqHeaders, remoteAddress);
  if (forwardedFor) {
    outHeaders['x-forwarded-for'] = forwardedFor;
  }

  // Preserve the browser-facing host/scheme. The API's same-origin checks use
  // X-Forwarded-Host because the upstream request's Host is the API target.
  // Prefer an upstream X-Forwarded-Host (set by the platform ingress) over Host.
  var forwardedHost = reqHeaders['x-forwarded-host'] || reqHeaders['host'];
  if (Array.isArray(forwardedHost)) forwardedHost = forwardedHost[0];
  if (typeof forwardedHost === 'string' && forwardedHost.length > 0) {
    outHeaders['x-forwarded-host'] = forwardedHost;
  }
  outHeaders['x-forwarded-proto'] =
    typeof reqHeaders['x-forwarded-proto'] === 'string' ? reqHeaders['x-forwarded-proto'] : 'http';

  if (needsCsrf) {
    var csrf = await ensureCsrfToken(sess, config.apiTarget);
    if (csrf) {
      outHeaders['x-csrf-token'] = csrf;
    }
  }

  var cookies = [];
  if (sess.apiSessionCookie) {
    cookies.push('vyz_session=' + sess.apiSessionCookie);
  }

  var csrfCookieVal = sess.csrfCookie || extractCookie(cookieHeader, '_csrf') || extractCookie(cookieHeader, 'vyz_csrf');
  if (csrfCookieVal) {
    cookies.push('_csrf=' + csrfCookieVal);
  }
  if (cookies.length > 0) {
    outHeaders['cookie'] = cookies.join('; ');
  }

  if (sess.accessToken) {
    outHeaders['authorization'] = 'Bearer ' + sess.accessToken;
  }

  if (sess.organizationId && !outHeaders['x-organization-id']) {
    outHeaders['x-organization-id'] = sess.organizationId;
  }

  var signed = false;
  if (needsSigning) {
    var signingKey = sess.signingKey;
    if (hasApiKey) {

      signingKey = deriveAPIKeySigningSecret(reqHeaders['x-api-key']);
      debug('Using API-key-derived signing secret');
    }

    if (signingKey) {
      var signingHeaders = signRequest(method, fullPath, reqBody, signingKey);
      outHeaders['x-vyzorix-timestamp'] = signingHeaders['X-Vyzorix-Timestamp'];
      outHeaders['x-vyzorix-nonce'] = signingHeaders['X-Vyzorix-Nonce'];
      outHeaders['x-vyzorix-signature'] = signingHeaders['X-Vyzorix-Signature'];
      signed = true;
    }
  }

  var apiTargetUrl = new URL(config.apiTarget);
  var forwardOptions = {
    protocol: apiTargetUrl.protocol,
    hostname: apiTargetUrl.hostname,
    port: apiTargetUrl.port,
    path: fullPath,
    method: method,
    headers: outHeaders,
  };

  var upstreamResult;
  try {
    upstreamResult = await forwardRequest(forwardOptions, reqBody);
  } catch (err) {
    error('Upstream connection error', { error: err.message, path: fullPath });
    return {
      status: 502,
      headers: { 'content-type': 'application/json' },
      body: Buffer.from(JSON.stringify({
        error: 'proxy_upstream_error',
        message: 'Cannot reach API server: ' + err.message,
      })),
      setCookie: sessionCookieHeader(sess),
    };
  }

  var status = upstreamResult.status;
  var headers = upstreamResult.headers;
  var body = upstreamResult.body;

  var headerMap = new Map();
  for (var key in headers) {
    if (headers[key] !== undefined) {
      headerMap.set(key.toLowerCase(), headers[key]);
    }
  }

  var responseBody = body;
  var intercepted = false;

  // A session restored without its signing key cannot sign, so the upstream sees
  // an unsigned request and answers 401 "Missing required signature headers".
  // Forwarded verbatim that reads as "your login ended", which is the wrong
  // instruction: the session is valid, the key is missing. Name it instead.
  if (status === 401 && needsSigning && !signed) {
    responseBody = Buffer.from(
      JSON.stringify({
        error: {
          code: 'AUTH_SIGNING_KEY_MISSING',
          message: 'this console session cannot sign requests; sign in again',
        },
      }),
    );
    headerMap.set('content-type', 'application/json');
  }

  var droppedCookies = [];

  if (isAuthInterceptEndpoint(apiStrippedPath)) {
    var result = interceptAuthResponse(method, apiStrippedPath, status, headerMap, body, sess);
    responseBody = result.body;
    intercepted = true;
    droppedCookies = (result && result.dropCookies) || [];
  }

  var resHeaders = {};
  headerMap.forEach(function (value, key) {
    if (HOP_BY_HOP.has(key)) return;
    if (key === 'set-cookie') {
      // Keep the Go session cookie in the browser as a fallback for a proxy
      // restart. The proxy's own `_vyz_proxy_sid` cookie is appended by the
      // server; both are needed. Cookies the interceptor consumed (the signing
      // key) are dropped here so the browser never stores them.
      var cookies = (Array.isArray(value) ? value : [value]).filter(function (cookie) {
        return !droppedCookies.some(function (name) {
          return String(cookie).indexOf(name + '=') === 0;
        });
      });
      if (cookies.length) resHeaders['set-cookie'] = cookies;
      return;
    }
    if (key === 'content-length') return;
    resHeaders[key] = value;
  });

  resHeaders['content-length'] = String(responseBody.length);

  var durationMs = Date.now() - startTime;
  logRequest(method, fullPath, status, durationMs, { signed: signed, intercepted: intercepted });

  if (apiStrippedPath === '/v1/auth/logout' && method === 'POST' && status >= 200 && status < 300) {
    destroySession(cookieHeader);
    return {
      status: status,
      headers: resHeaders,
      body: responseBody,
      setCookie: clearSessionCookieHeader(),
    };
  }

  return {
    status: status,
    headers: resHeaders,
    body: responseBody,
    setCookie: sessionCookieHeader(sess),
  };
}

function forwardRequest(options, body) {
  return new Promise(function (resolve, reject) {
    // The target may be an HTTPS host (e.g. a Codespace), so the client follows
    // the target's scheme rather than always speaking plain HTTP.
    var client = options.protocol === 'https:' ? https : http;
    var req = client.request(options, function (res) {
      var chunks = [];
      res.on('data', function (chunk) { chunks.push(chunk); });
      res.on('end', function () {
        resolve({
          status: res.statusCode || 500,
          headers: res.headers,
          body: Buffer.concat(chunks),
        });
      });
      res.on('error', reject);
    });

    req.on('error', function (err) {
      reject(err);
    });

    if (body && body.length > 0) {
      req.write(body);
    }
    req.end();
  });
}

function bufferBody(req) {
  return new Promise(function (resolve, reject) {
    var chunks = [];
    req.on('data', function (chunk) { chunks.push(chunk); });
    req.on('end', function () { resolve(Buffer.concat(chunks)); });
    req.on('error', reject);
  });
}

module.exports = { handleApiRequest, bufferBody, forwardRequest, resolveForwardedFor };
