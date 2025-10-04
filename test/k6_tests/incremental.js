
import http from 'k6/http';
import { check, sleep } from 'k6';

export const options = {
  tags: { testid: 'incremental' },
  stages: [
    { duration: '2m', target: 100 },    // ramp-up a 100 VUs in 2 minuti
    { duration: '3m', target: 500 },    // ramp-up a 500 VUs in 3 minuti
    { duration: '5m', target: 1000 },   // ramp-up a 1000 VUs in 5 minuti
    { duration: '5m', target: 1000 },   // mantieni 1000 VUs per 5 minuti
    { duration: '2m', target: 0 },      // ramp-down a 0 VUs in 2 minuti
  ],
  thresholds: {
    'http_req_duration': ['p(90)<400', 'p(95)<600', 'max<1500'],
    'http_req_failed': ['rate<0.02'],
  },
};

// Endpoint passato come variabile di ambiente
const BASE_URL = __ENV.TARGET_URL || 'http://192.168.17.61:9090/metrics';

export default function () {
  const res = http.get(BASE_URL, {
    tags: { testid: 'incremental' }
  });
  check(res, {
    'status is 200': (r) => r.status === 200,
  });
  sleep(1);
}
