
import http from 'k6/http';
import { check } from 'k6';

export const options = {
  tags: { testid: 'burst' },
  scenarios: {
    burst_traffic: {
      executor: 'ramping-arrival-rate',
      startRate: 10,             // inizio a 10 req/s
      timeUnit: '1s',
      preAllocatedVUs: 500,      // pool di 500 VUs
      maxVUs: 1000,              // può scalare fino a 1000 VUs
      stages: [
        { target: 10, duration: '1m' },      // inizio leggero: 10 req/s
        { target: 1000, duration: '30s' },   // rapido picco a 1000 req/s
        { target: 1000, duration: '1m' },    // mantieni il picco
        { target: 10, duration: '30s' },     // rapida discesa a 10 req/s
        { target: 10, duration: '1m' },      // recupero
      ],
    },
  },
  thresholds: {
    'http_req_duration': ['p(90)<500', 'p(95)<800', 'max<2000'],
    'http_req_failed': ['rate<0.05'],
  },
};

// Endpoint passato come variabile di ambiente
const BASE_URL = __ENV.TARGET_URL || 'http://192.168.17.61:9090/metrics';

export default function () {
  const res = http.get(BASE_URL, {
    tags: { testid: 'burst' }
  });
  check(res, {
    'status is 200': (r) => r.status === 200,
  });
  // Nessuna sleep per massimizzare il carico nei burst
}
