import { setupData, runIteration, sharedThresholds } from './lib.js';

// Smoke test funcional: 1 VU, sin exigir volumen. Valida login, catálogo,
// búsqueda, historial y favoritos antes de lanzar carga.
export const options = {
  vus: 1,
  duration: __ENV.K6_DURATION || '30s',
  thresholds: sharedThresholds,
};

export const setup = setupData;

export default function (data) {
  runIteration(data);
}
