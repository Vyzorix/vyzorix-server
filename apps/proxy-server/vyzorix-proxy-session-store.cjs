'use strict';

const crypto = require('node:crypto');
const fs = require('node:fs');
const path = require('node:path');
var cfg = require('./vyzorix-proxy-config.cjs');
var logger = require('./vyzorix-proxy-logger.cjs');
var tursoStore = require('./vyzorix-proxy-turso-store.cjs');
var config = cfg.config;
var debug = logger.debug;
var info = logger.info;
var warn = logger.warn;

var turso = null;
if (config.sessionStore === 'turso') {
  turso = tursoStore.createTursoStore({ url: config.tursoUrl, token: config.tursoToken });
  if (!turso) {
    warn('Turso session store requested but TURSO_DB_URL/TURSO_AUTH_TOKEN are missing; using the file store');
  }
}

var PERSISTED_FIELDS = [
  'id',
  'createdAt',
  'lastAccess',
  'signingKey',
  'accessToken',
  'refreshToken',
  'tokenExpiresAt',
  'csrfToken',
  'csrfCookie',
  'organizationId',
  'userId',
  'apiSessionCookie',

  'defunctAt',
];

function newSessionId() {
  return crypto.randomBytes(32).toString('hex');
}

function createSession() {
  var now = Date.now();
  return {
    id: newSessionId(),
    createdAt: now,
    lastAccess: now,
    signingKey: null,
    accessToken: null,
    refreshToken: null,
    tokenExpiresAt: null,
    csrfToken: null,
    csrfCookie: null,
    organizationId: null,
    userId: null,
    apiSessionCookie: null,
    defunctAt: null,
  };
}

var DEFUNCT_RETENTION_MS = (function () {
  var raw = process.env.PROXY_DEFUNCT_RETENTION_MS;
  var n = raw ? parseInt(raw, 10) : NaN;
  return Number.isNaN(n) ? 24 * 60 * 60 * 1000 : n;
})();

function isDefunct(sess) {
  return Boolean(sess && sess.defunctAt);
}

var sessions = new Map();

var PERSIST_DEBOUNCE_MS = 1000;
var persistTimer = null;
var persistPending = false;

function snapshot() {
  var now = Date.now();
  var out = [];
  sessions.forEach(function (sess) {
    if (isDefunct(sess)) {

      if (now - sess.defunctAt > DEFUNCT_RETENTION_MS) return;
    } else if (now - sess.lastAccess > config.sessionTtlMs) {
      return;
    }

    var record = {};
    PERSISTED_FIELDS.forEach(function (field) {
      record[field] = sess[field];
    });
    out.push(record);
  });
  return out;
}

function persistNow() {
  persistPending = false;
  if (persistTimer) {
    clearTimeout(persistTimer);
    persistTimer = null;
  }

  var records = snapshot();

  var file = config.sessionFile;
  if (file) {
    try {
      fs.mkdirSync(path.dirname(file), { recursive: true, mode: 0o700 });
      var tmp = file + '.tmp';

      fs.writeFileSync(tmp, JSON.stringify(records), { encoding: 'utf8', mode: 0o600 });
      fs.renameSync(tmp, file);
    } catch (err) {
      warn('Could not persist sessions', { file: file, error: err.message });
    }
  }

  if (turso) {
    turso.persist(records).catch(function (err) {
      warn('Could not persist sessions to Turso', { error: err.message });
    });
  }
}

function schedulePersist() {
  persistPending = true;
  if (persistTimer) return;
  persistTimer = setTimeout(persistNow, PERSIST_DEBOUNCE_MS);
  if (persistTimer.unref) persistTimer.unref();
}

function applyRecords(records) {
  var now = Date.now();
  var loaded = 0;
  (records || []).forEach(function (record) {
    if (!record || typeof record.id !== 'string') return;
    if (record.defunctAt) {
      if (now - record.defunctAt > DEFUNCT_RETENTION_MS) return;
    } else if (now - (record.lastAccess || 0) > config.sessionTtlMs) {
      return;
    }
    var sess = createSession();
    PERSISTED_FIELDS.forEach(function (field) {
      if (field in record) sess[field] = record[field];
    });
    sess.id = record.id;
    sessions.set(sess.id, sess);
    loaded++;
  });
  return loaded;
}

function loadSessions() {
  var file = config.sessionFile;
  if (!file || !fs.existsSync(file)) return;

  try {
    var raw = fs.readFileSync(file, 'utf8');
    if (!raw.trim()) return;
    var parsed = JSON.parse(raw);
    if (!Array.isArray(parsed)) return;

    var loaded = applyRecords(parsed);
    if (loaded > 0) {
      info('Restored sessions from disk', { count: loaded, file: file });
    }
  } catch (err) {

    warn('Could not read the session file, starting empty', { file: file, error: err.message });
  }
}

// Startup path: prefer the shared Turso store and fall back to the disk
// snapshot only when it is unavailable.
async function loadRemoteSessions() {
  if (!turso) {
    loadSessions();
    return;
  }

  try {
    var records = await turso.load();
    var loaded = applyRecords(records);
    info('Restored sessions from Turso', { count: loaded });
  } catch (err) {
    warn('Could not load sessions from Turso; falling back to disk', { error: err.message });
    loadSessions();
  }
}

function getOrCreateSession(cookieHeader) {
  var existingId = extractCookie(cookieHeader, config.sessionCookieName);
  if (existingId) {
    var sess = sessions.get(existingId);

    if (sess && !isDefunct(sess) && !isExpired(sess)) {
      sess.lastAccess = Date.now();
      return sess;
    }
    if (sess) {
      debug('Session expired, removing', { id: existingId.slice(0, 12) });
      sessions.delete(existingId);
      schedulePersist();
    }
  }
  var newSess = createSession();
  sessions.set(newSess.id, newSess);
  debug('Created new proxy session', { id: newSess.id.slice(0, 12) });
  schedulePersist();
  return newSess;
}

function getSession(cookieHeader) {
  var id = extractCookie(cookieHeader, config.sessionCookieName);
  if (!id) return null;
  var sess = sessions.get(id);
  if (!sess || isDefunct(sess) || isExpired(sess)) {
    if (sess && !isDefunct(sess)) {
      sessions.delete(id);
      schedulePersist();
    }
    return null;
  }
  sess.lastAccess = Date.now();

  schedulePersist();
  return sess;
}

function destroySession(cookieHeader) {
  var id = extractCookie(cookieHeader, config.sessionCookieName);
  if (!id) return null;

  var sess = sessions.get(id);
  if (!sess) return null;

  if (isDefunct(sess)) {

    return sess;
  }

  var userId = sess.userId;
  sess.defunctAt = Date.now();

  sess.signingKey = null;
  sess.accessToken = null;
  sess.refreshToken = null;
  sess.tokenExpiresAt = null;
  sess.csrfToken = null;
  sess.csrfCookie = null;
  sess.apiSessionCookie = null;

  info('Session marked defunct', { id: id.slice(0, 12), userId: userId });
  schedulePersist();
  return sess;
}

function sessionCookieHeader(sess, sameSite) {
  var policy = sameSite || 'Lax';
  var flags = [
    config.sessionCookieName + '=' + sess.id,
    'Path=/',
    'HttpOnly',
    'SameSite=' + policy,
    'Max-Age=' + Math.floor(config.sessionTtlMs / 1000),
  ];
  // SameSite=None only works with Secure, and production is HTTPS anyway.
  if (config.mode === 'production' || policy === 'None') flags.push('Secure');
  return flags.join('; ');
}

function clearSessionCookieHeader() {
  return config.sessionCookieName + '=; Path=/; HttpOnly; SameSite=Lax; Max-Age=0';
}

function isExpired(sess) {
  return Date.now() - sess.lastAccess > config.sessionTtlMs;
}

function cleanupExpiredSessions() {
  var now = Date.now();
  var removed = 0;
  sessions.forEach(function (sess, id) {
    if (now - sess.lastAccess > config.sessionTtlMs) {
      sessions.delete(id);
      removed++;
    }
  });
  if (removed > 0) {
    warn('Cleaned up expired sessions', { count: removed });
    schedulePersist();
  }
  return removed;
}

function extractCookie(cookieHeader, name) {
  if (!cookieHeader) return null;
  var match = cookieHeader.match(new RegExp('(?:^|;\\s*)' + name + '=([^;]+)'));
  return match ? match[1] : null;
}

function parseSetCookies(setCookieHeaders) {
  var cookies = new Map();
  if (!setCookieHeaders) return cookies;
  if (!Array.isArray(setCookieHeaders)) setCookieHeaders = [setCookieHeaders];
  setCookieHeaders.forEach(function (header) {
    var match = header.match(/^([^=]+)=([^;]+)/);
    if (match) {
      cookies.set(match[1].trim(), match[2].trim());
    }
  });
  return cookies;
}

function activeSessionCount() {
  return sessions.size;
}

async function flushSessionsAsync() {
  persistNow();
  if (turso) {
    try {
      await turso.persist(snapshot());
    } catch (err) {
      warn('Could not flush sessions to Turso', { error: err.message });
    }
  }
}

module.exports = {
  loadSessions,
  loadRemoteSessions,
  flushSessions: persistNow,
  flushSessionsAsync,
  getOrCreateSession,
  getSession,
  destroySession,
  isDefunct,
  DEFUNCT_RETENTION_MS,
  sessionCookieHeader,
  clearSessionCookieHeader,
  cleanupExpiredSessions,
  extractCookie,
  parseSetCookies,
  activeSessionCount,
};
