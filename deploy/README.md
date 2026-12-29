# deploy/

Everything for the public site at https://www.dhruvagarwal.in/sarvam/ineuro/. Steps: [docs/DEPLOY.md](../docs/DEPLOY.md).

| Path | What it is |
|---|---|
| `worker/` | The Cloudflare Worker: `wrangler.jsonc` (routes, static assets, `API_ORIGIN`), `src/routing.js` (all the logic), `test/` (`node --test test/*.test.js`, no wrangler needed) |
| `demo.sh` | The demo in one command: database, public API and tunnel, with `--status`, `--check`, `--local` and `--install-cloudflared`. Deploys nothing |
| `build-site.sh` | Builds the website under `/sarvam/ineuro` in a copy of `web/` (`.run/site-build`) and prepares `worker/site/`. Needs `CONTACT_EMAIL`. Deploys nothing |
| `serve-api.sh` | Runs the public API on this computer, port 8090, behind the Worker's secret. Makes `deploy/.env` on first run. `demo.sh` runs it |
| `tunnel/config.yml.example` | Cloudflare Tunnel settings for the demo |
| `fly/` | Later: `fly.toml` for Fly.io, `neon-logins.sql` and `load-snapshot.sh` for a managed database |

Not committed: `deploy/.env` (secrets), `tunnel/config.yml`, `worker/site/`.
