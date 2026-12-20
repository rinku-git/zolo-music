import http from 'k6/http';
import { check, sleep } from 'k6';
import crypto from 'k6/crypto';
import { Trend } from 'k6/metrics';

export const BASE_URL = (__ENV.K6_BASE_URL || 'http://localhost:8080').replace(/\/+$/, '');
export const THINK_TIME = Number(__ENV.K6_SLEEP || 2);
export const SEARCH_TERMS = (__ENV.K6_SEARCH_TERMS || 'amor,luna,sol,corazon,noche,fuego,mar,cielo').split(',');

// Umbrales SLO aprobados (docs/ESCALABILIDAD.md): catálogo/búsqueda p95 < 200 ms,
// historial/favoritos p95 < 150 ms, p99 global < 500 ms, < 0.1 % de fallos.
export const sharedThresholds = {
  catalog_latency: ['p(95)<200'],
  history_latency: ['p(95)<150'],
  http_req_duration: ['p(99)<500'],
  http_req_failed: ['rate<0.001'],
  checks: ['rate>0.999'],
};

export const catalogLatency = new Trend('catalog_latency', true);
export const historyLatency = new Trend('history_latency', true);

export function login() {
  const username = __ENV.K6_USERNAME;
  const password = __ENV.K6_PASSWORD;
  if (!username || !password) {
    throw new Error('Define K6_USERNAME y K6_PASSWORD (cuenta listener de prueba, sin TOTP)');
  }
  const res = http.post(
    `${BASE_URL}/v1/auth/login`,
    JSON.stringify({
      username,
      password,
      device_name: `k6-${__ENV.K6_RUN_ID || 'load'}`,
      platform: 'k6',
    }),
    { headers: { 'Content-Type': 'application/json' }, tags: { endpoint: 'login' } },
  );
  if (res.status !== 200) {
    throw new Error(`login falló con ${res.status}: ${res.body}`);
  }
  return res.json();
}

function authParams(token, endpoint) {
  return {
    headers: {
      Authorization: `Bearer ${token}`,
      Accept: 'application/json',
    },
    tags: { endpoint },
  };
}

function remember(list, key, target, limit) {
  if (!Array.isArray(list)) {
    return;
  }
  for (const item of list) {
    if (item && item.id && target.length < limit) {
      target.push(item.id);
    }
  }
}

export function sampleCatalog(token) {
  const ids = { recordings: [], artists: [], releases: [] };
  const urls = [
    `/v1/artists?limit=50`,
    `/v1/releases?limit=50`,
    `/v1/search?q=${encodeURIComponent(SEARCH_TERMS[0])}&limit=50`,
  ];
  for (const path of urls) {
    const res = http.get(`${BASE_URL}${path}`, authParams(token, 'setup-sample'));
    if (res.status !== 200) {
      continue;
    }
    try {
      const body = res.json();
      remember(body.artists, 'artists', ids.artists, 100);
      remember(body.releases, 'releases', ids.releases, 100);
      remember(body.recordings, 'recordings', ids.recordings, 100);
    } catch (_) {
      // El muestreo es best-effort: los escenarios de lectura funcionan igual.
    }
  }
  return ids;
}

export function setupData() {
  const loginRes = login();
  const ids = sampleCatalog(loginRes.access_token);
  return {
    token: loginRes.access_token,
    recordingIds: ids.recordings,
    artistIds: ids.artists,
    releaseIds: ids.releases,
  };
}

function pick(list, fallback) {
  if (!list || list.length === 0) {
    return fallback;
  }
  return list[Math.floor(Math.random() * list.length)];
}

export function timed(trend, method, path, token, body, endpoint) {
  const params = authParams(token, endpoint);
  let payload = null;
  if (body !== undefined && body !== null) {
    payload = JSON.stringify(body);
    params.headers['Content-Type'] = 'application/json';
  }
  const res = http.request(method, `${BASE_URL}${path}`, payload, params);
  const duration = res.timings ? res.timings.duration : 0;
  trend.add(duration, { endpoint });
  const ok = check(res, {
    [`${endpoint} 2xx`]: (r) => r.status >= 200 && r.status < 300,
  });
  if (!ok) {
    console.warn(`respuesta inesperada ${method} ${path}: ${res.status}`);
  }
  return res;
}

export function uuidv4() {
  const bytes = new Uint8Array(crypto.randomBytes(16));
  bytes[6] = (bytes[6] & 0x0f) | 0x40;
  bytes[8] = (bytes[8] & 0x3f) | 0x80;
  let hex = '';
  for (let i = 0; i < bytes.length; i++) {
    hex += bytes[i].toString(16).padStart(2, '0');
    if (i === 3 || i === 5 || i === 7 || i === 9) {
      hex += '-';
    }
  }
  return hex;
}

export function browseIteration(data) {
  const roll = Math.random();
  const term = SEARCH_TERMS[Math.floor(Math.random() * SEARCH_TERMS.length)];
  if (roll < 0.28) {
    timed(catalogLatency, 'GET', `/v1/artists?limit=50`, data.token, null, 'artists');
  } else if (roll < 0.52) {
    timed(catalogLatency, 'GET', `/v1/releases?limit=50`, data.token, null, 'releases');
  } else if (roll < 0.72) {
    timed(catalogLatency, 'GET', `/v1/search?q=${encodeURIComponent(term)}&limit=20`, data.token, null, 'search');
  } else if (roll < 0.82) {
    timed(catalogLatency, 'GET', `/v1/genres?limit=40`, data.token, null, 'genres');
  } else if (roll < 0.90) {
    const artistId = pick(data.artistIds, null);
    if (artistId) {
      timed(catalogLatency, 'GET', `/v1/artists/${artistId}/popular?limit=5`, data.token, null, 'artist-popular');
    } else {
      timed(catalogLatency, 'GET', `/v1/moods?limit=40`, data.token, null, 'moods');
    }
  } else if (roll < 0.96) {
    const releaseId = pick(data.releaseIds, null);
    if (releaseId) {
      timed(catalogLatency, 'GET', `/v1/releases/${releaseId}`, data.token, null, 'release-detail');
    } else {
      timed(catalogLatency, 'GET', `/v1/artists?limit=50`, data.token, null, 'artists');
    }
  } else {
    timed(historyLatency, 'GET', `/v1/history/recent?limit=20`, data.token, null, 'history-recent');
  }
}

export function libraryIteration(data) {
  const roll = Math.random();
  if (roll < 0.34) {
    timed(historyLatency, 'GET', `/v1/history/recent?limit=12`, data.token, null, 'history-recent');
  } else if (roll < 0.58) {
    timed(historyLatency, 'GET', `/v1/favorites?limit=50`, data.token, null, 'favorites');
  } else if (roll < 0.76) {
    timed(historyLatency, 'GET', `/v1/playlists?limit=50`, data.token, null, 'playlists');
  } else if (roll < 0.86) {
    timed(historyLatency, 'GET', `/v1/me`, data.token, null, 'me');
  } else if (roll < 0.95 && data.recordingIds.length > 0) {
    const recordingId = pick(data.recordingIds, null);
    const events = [
      {
        client_event_id: uuidv4(),
        recording_id: recordingId,
        played_at: new Date().toISOString(),
        ms_played: 31000,
        completed: false,
      },
    ];
    timed(historyLatency, 'POST', `/v1/history/plays`, data.token, { events }, 'history-record');
  } else {
    const artistId = pick(data.artistIds, null);
    if (artistId) {
      timed(catalogLatency, 'GET', `/v1/artists/${artistId}`, data.token, null, 'artist-detail');
    } else {
      timed(historyLatency, 'GET', `/v1/favorites?limit=50`, data.token, null, 'favorites');
    }
  }
}

export function runIteration(data) {
  // Mezcla realista: ~65 % catálogo/búsqueda, ~35 % historial/favoritos/listas.
  if (Math.random() < 0.65) {
    browseIteration(data);
    if (Math.random() < 0.35) {
      browseIteration(data);
    }
  } else {
    libraryIteration(data);
  }
  sleep(THINK_TIME);
}
