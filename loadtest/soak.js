import { setupData, runIteration, sharedThresholds } from './lib.js';

// Soak: 500 VUs estables durante 45 min para detectar fugas de conexiones,
// crecimiento de caché, agotamiento del pool o degradación progresiva.
// Nota: el access token dura 15 min por defecto (MUSICAPP_ACCESS_TTL_MINUTES).
// Para un soak más largo que ese TTL, súbelo temporalmente en el entorno de
// pruebas o repite el soak en tramos; el login se hace una sola vez en setup().
const VUS = Number(__ENV.K6_VUS || 500);
const RAMP = __ENV.K6_RAMP || '3m';
const HOLD = __ENV.K6_SOAK_DURATION || '45m';

export const options = {
  scenarios: {
    soak_mix: {
      executor: 'ramping-vus',
      startVUs: 0,
      stages: [
        { target: VUS, duration: RAMP },
        { target: VUS, duration: HOLD },
        { target: 0, duration: '1m' },
      ],
      gracefulRampDown: '1m',
      gracefulStop: '2m',
      tags: { scenario: 'soak_mix' },
    },
  },
  thresholds: sharedThresholds,
};

export const setup = setupData;

export default function (data) {
  runIteration(data);
}
