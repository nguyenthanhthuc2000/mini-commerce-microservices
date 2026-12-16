// Sends ITERATIONS orders from VUS parallel users. tests/integration/load_test.go prepares the
// product and checks the result with SQL.
import exec from 'k6/execution';
import http from 'k6/http';
import { Counter, Trend } from 'k6/metrics';

const { PRODUCT_ID, RUN_ID, BASE_URL = 'http://localhost' } = __ENV;
if (!PRODUCT_ID || !RUN_ID) throw new Error('PRODUCT_ID and RUN_ID are required');
const maxQuantity = Number(__ENV.MAX_QUANTITY || 1);
const distinctKeys = Number(__ENV.DISTINCT_KEYS || 0); // 0 = every request has its own key
const tokens = JSON.parse(open('./tokens.json'));

export const options = {
  scenarios: {
    burst: {
      executor: 'shared-iterations',
      vus: Number(__ENV.VUS || 1000),
      iterations: Number(__ENV.ITERATIONS || 1000),
      maxDuration: '120s',
    },
  },
};

const accepted = new Counter('orders_accepted');
const overloaded = new Counter('orders_overloaded');
const unexpected = new Counter('orders_unexpected');
const latency = new Trend('orders_latency');

export default function () {
  const n = exec.scenario.iterationInTest;
  // One user for repeated keys, because a key belongs to a user
  const token = distinctKeys ? tokens[0] : tokens[__VU % tokens.length];
  const key = distinctKeys ? n % distinctKeys : n;
  const res = http.post(
    `${BASE_URL}/api/orders`,
    JSON.stringify({ items: [{ product_id: Number(PRODUCT_ID), quantity: 1 + (n % maxQuantity) }] }),
    {
      headers: {
        'Content-Type': 'application/json',
        Authorization: `Bearer ${token}`,
        'Idempotency-Key': `load-${RUN_ID}-${key}`,
      },
    },
  );
  latency.add(res.timings.duration);
  if (res.status === 202) accepted.add(1);
  else if (res.status === 503) overloaded.add(1);
  else {
    unexpected.add(1);
    console.error(`status ${res.status} ${res.error}`);
  }
}

export function handleSummary(data) {
  const count = (name) => (data.metrics[name] ? data.metrics[name].values.count : 0);
  const { avg, max, 'p(95)': p95 } = data.metrics.orders_latency.values;
  return {
    stdout: JSON.stringify({
      accepted: count('orders_accepted'),
      overloaded: count('orders_overloaded'),
      unexpected: count('orders_unexpected'),
      avg_ms: Math.round(avg),
      p95_ms: Math.round(p95),
      max_ms: Math.round(max),
      seconds: Math.round(data.state.testRunDurationMs / 100) / 10,
    }),
  };
}
