import { setupData, runIteration, sharedThresholds } from './lib.js';

// Carga objetivo: 500 VUs concurrentes (~500 cuentas activas) con rampa y meseta.
// Para 2x usa K6_VUS=1000. Ajusta K6_SLEEP para calibrar ~300-500 req/s de pico.
const VUS = Number(__ENV.K6_VUS || 500);
const RAMP = __ENV.K6_RAMP || '2m';
const HOLD = __ENV.K6_HOLD || '10m';

export const options = {
  scenarios: {
    browse_mix: {
      executor: 'ramping-vus',
      startVUs: 0,
      stages: [
        { target: Math.max(1, Math.round(VUS * 0.25)), duration: RAMP },
        { target: VUS, duration: RAMP },
        { target: VUS, duration: HOLD },
        { target: 0, duration: '30s' },
      ],
      gracefulRampDown: '30s',
      gracefulStop: '60s',
      tags: { scenario: 'browse_mix' },
    },
  },
  thresholds: sharedThresholds,
};

export const setup = setupData;

export default function (data) {
  runIteration(data);
}
