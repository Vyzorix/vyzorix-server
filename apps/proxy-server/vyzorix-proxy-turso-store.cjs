'use strict';

// Shared proxy-session store backed by Turso (libSQL over HTTPS).
//
// The proxy keeps an in-memory Map for the request path; this module is the
// durable copy. On startup the server loads it before listening, and every
// debounced persist writes the current snapshot back. A proxy restart (deploy,
// crash, new replica) therefore restores `_vyz_proxy_sid` sessions — including
// the signing key and the Go API cookie — instead of orphaning them.

var logger = require('./vyzorix-proxy-logger.cjs');
var debug = logger.debug;
var warn = logger.warn;

var TABLE = 'proxy_sessions';
var TIMEOUT_MS = 5000;

function createTursoStore(options) {
  var url = String(options.url || '')
    .replace(/^libsql:\/\//, 'https://')
    .replace(/\/+$/, '');
  var token = String(options.token || '');

  if (!url || !token || typeof fetch !== 'function') return null;

  var schemaReady = null;

  async function pipeline(requests) {
    var controller = new AbortController();
    var timer = setTimeout(function () {
      controller.abort();
    }, TIMEOUT_MS);

    try {
      var res = await fetch(url + '/v2/pipeline', {
        method: 'POST',
        headers: {
          'Content-Type': 'application/json',
          Authorization: 'Bearer ' + token,
        },
        body: JSON.stringify({ requests: requests }),
        signal: controller.signal,
      });
      var data = await res.json().catch(function () {
        return null;
      });
      if (!res.ok) throw new Error('turso http ' + res.status);

      var results = (data && data.results) || [];
      for (var i = 0; i < results.length; i += 1) {
        if (results[i].type === 'error') {
          throw new Error((results[i].error && results[i].error.message) || 'turso query failed');
        }
      }
      return data;
    } finally {
      clearTimeout(timer);
    }
  }

  function ensureSchema() {
    if (!schemaReady) {
      schemaReady = pipeline([
        {
          type: 'execute',
          stmt: {
            sql:
              'CREATE TABLE IF NOT EXISTS ' +
              TABLE +
              ' (id TEXT PRIMARY KEY, record TEXT NOT NULL, last_access INTEGER NOT NULL, defunct_at INTEGER NOT NULL DEFAULT 0)',
          },
        },
      ]).catch(function (err) {
        schemaReady = null;
        throw err;
      });
    }
    return schemaReady;
  }

  async function load() {
    await ensureSchema();
    var data = await pipeline([
      { type: 'execute', stmt: { sql: 'SELECT record FROM ' + TABLE } },
    ]);
    var result = data && data.results && data.results[0] && data.results[0].response && data.results[0].response.result;
    var rows = (result && result.rows) || [];

    var out = [];
    rows.forEach(function (row) {
      try {
        out.push(JSON.parse(row[0].value));
      } catch (err) {
        debug('Skipping an unreadable Turso session row', { error: err.message });
      }
    });
    return out;
  }

  async function write(records) {
    await ensureSchema();

    var requests = [];
    records.forEach(function (record) {
      requests.push({
        type: 'execute',
        stmt: {
          sql:
            'INSERT OR REPLACE INTO ' +
            TABLE +
            ' (id, record, last_access, defunct_at) VALUES (?, ?, ?, ?)',
          args: [
            { type: 'text', value: String(record.id) },
            { type: 'text', value: JSON.stringify(record) },
            { type: 'integer', value: String(record.lastAccess || 0) },
            { type: 'integer', value: String(record.defunctAt || 0) },
          ],
        },
      });
    });

    if (records.length > 0) {
      var placeholders = records
        .map(function () {
          return '?';
        })
        .join(',');
      requests.push({
        type: 'execute',
        stmt: {
          sql: 'DELETE FROM ' + TABLE + ' WHERE id NOT IN (' + placeholders + ')',
          args: records.map(function (record) {
            return { type: 'text', value: String(record.id) };
          }),
        },
      });
    } else {
      requests.push({ type: 'execute', stmt: { sql: 'DELETE FROM ' + TABLE } });
    }

    await pipeline(requests);
  }

  var writeQueue = Promise.resolve();

  function persist(records) {
    var copy = records.slice();
    writeQueue = writeQueue.then(
      function () {
        return write(copy);
      },
      function () {
        return write(copy);
      },
    );
    return writeQueue;
  }

  return { load: load, persist: persist };
}

module.exports = { createTursoStore, TABLE: TABLE };
