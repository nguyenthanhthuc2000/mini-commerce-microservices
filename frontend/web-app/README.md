# Web app

React + TypeScript shop: products, cart, cash-on-delivery checkout, order tracking.
Rules: `.claude/rules/frontend.md`. API: `docs/api-contracts.md`.

```bash
npm install
npm run dev          # http://localhost:5173, sends /api to the gateway (GATEWAY_URL, default http://localhost)
npm run lint && npm run typecheck && npm run format:check && npm test
npm run build
```

Tests run the real application and replace only the network, with MSW.
