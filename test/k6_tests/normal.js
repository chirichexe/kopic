
import http from 'k6/http';
import { check, sleep } from 'k6';

export const options = {
  tags: { testid: 'normal' },
  scenarios: {
    constant_rate: {
      executor: 'constant-arrival-rate',
      rate: 100,             
      timeUnit: '1s',       
      duration: '5m',        
      preAllocatedVUs: 500,  
      maxVUs: 500,           
    },
  },
  thresholds: {
    'http_req_duration': ['p(90)<200', 'p(95)<300', 'max<1000'],
    'http_req_failed': ['rate<0.01'],
  },
};

const BASE_URL = __ENV.TARGET_URL || 'http://192.168.17.62:9090/metrics';

export default function () {
  const res = http.get(BASE_URL, {
    tags: { testid: 'normal' }
  });

  check(res, {
    'status is 200': (r) => r.status === 200,
  });

  sleep(0.1);
}
