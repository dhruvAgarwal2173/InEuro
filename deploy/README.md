# deploy/

Everything for the public site at https://www.dhruvagarwal.in/sarvam/ineuro/. Steps: [docs/DEPLOY.md](../docs/DEPLOY.md).

| Path | What it is |
|---|---|
| `worker/` | The Cloudflare Worker: `wrangler.jsonc` (routes, static assets, `API_ORIGIN`), `src/routing.js` (all the logic), `test/` (`node --test test/*.test.js`, no wrangler needed) |
| `build-site.sh` | Builds the website under `/sarvam/ineuro` and prepares `worker/site/`. Deploys nothing |
| `serve-api.sh` | Runs the public API on this computer, port 8090, behind the Worker's secret. Makes `deploy/.env` on first run |
| `tunnel/config.yml.example` | Cloudflare Tunnel settings for the demo |
| `fly/` | Later: `fly.toml` for Fly.io, `neon-logins.sql` and `load-snapshot.sh` for a managed database |

Not committed: `deploy/.env` (secrets), `tunnel/config.yml`, `worker/site/`.
