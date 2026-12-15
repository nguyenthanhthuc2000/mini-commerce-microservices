---
paths:
  - "services/auth-service/**"
---

# Auth Service

Owns: `users` in `auth_db`. Contract: `docs/api-contracts.md` §3, security model: `docs/architecture.md` §8.

## Responsibilities

- Register, log in, return the current user.
- Issue RS256 JWTs. It is the **only** service holding the private key.
- Nothing else: no product, order, or stock knowledge.

## Rules

- Passwords: `Hash::make` (bcrypt or argon2id); never store or log plaintext; minimum length 8.
- Email is normalized (trim + lowercase) before uniqueness checks and storage.
- Login failure returns the same `401 INVALID_CREDENTIALS` for unknown email and wrong password (no user enumeration). `INACTIVE` users cannot log in.
- Rate-limit `/api/auth/login` and `/api/auth/register` per IP and per email (`RateLimiter`).
- JWT claims exactly: `sub` (string user id), `iss = auth-service`, `aud = mini-commerce`, `iat`, `exp` (now + 3600), `jti` (UUID), `role`. No email, name, or other personal data in the token.
- Private key path from config (`secrets/jwt/private.pem` mounted read-only); fail at boot if it is missing. Never commit keys; never return or log them.
- No logout endpoint and no token table (stateless by design). Do not add Sanctum or Passport.
- `role` can only be set by seeders or an admin path; `register` always creates `USER`.

## Seeding

- 1 admin and 100 demo users with known passwords, only in `local`/`testing` environments.
- `php artisan load-test:tokens` writes a JSON array with one JWT per demo user, for k6. It refuses to run outside `local`/`testing`; the output file is gitignored.
