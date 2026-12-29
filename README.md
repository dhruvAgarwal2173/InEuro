# InEuro

**Mission: help Indian businesses dominate the global market, make full use of the government schemes built for them, and make the Prime Minister's airfare count.**

India has signed trade deals with the EU, the UK and the EFTA countries. The benefit reaches a business only if it knows what changed for its product and gets through the paperwork. InEuro tells a small business what Europe's deals change for what it makes, and what to do next, in plain words and in Indian languages.

## What it does

| You | InEuro |
|---|---|
| Say or type what you make or sell | Finds your product in the tariff schedule, by code, trade name, plain words or meaning |
| Answer two questions: your state, and whether you export yet | Skips anything you already said |
| Open your plan | Shows how much Europe buys of your product, India's share, and what the deal does to the duty, with the catch stated |
| Follow three next steps | Each step links to a guide that says what to keep ready and what to enter on the government website |
| Look for support | Lists the government schemes that fit your product and state, and who to call |

Also inside:

- **Product gains lookup**: any product against the India–EU deal schedule, with today's duty and when it reaches zero.
- **Scheme pages**: who qualifies, what you get, deadlines, and a step-by-step application guide.
- **IEC check**: looks up an export code through DGFT's public form without leaving the site.
- **Voice**: start by speaking and the rest becomes a short conversation.
- **Languages**: English, with Hindi and Bengali catalogue text; nine more in progress.

## Run it

```
./run.sh
```

Needs Docker, Go, Bun and make. Then open http://localhost:3000.

- **[Local setup](docs/SETUP.md)**: requirements, the Sarvam key, options, single steps, trouble.
- **[Technical overview](docs/ARCHITECTURE.md)**: the parts, how search and the plan work, data sources, API, privacy.
- **[Deploy](docs/DEPLOY.md)**: put it on the internet (Cloudflare Worker, laptop and tunnel, later Fly.io and Neon), the spending budget, visitor data.

## Layout

```
web/        static Next.js site
server/     Go: cmd/api (public API), cmd/ingest (data worker), cmd/migrate
data/seed/  curated schemes, guides, deals, plan steps and trade names
infra/      docker-compose, local env, saved data snapshot
deploy/     Cloudflare Worker, tunnel and Fly.io settings, build and run scripts for the public site
docs/       setup, technical overview, flow, schema, plan
evals/      template for search test cases
```

## Status

A working prototype. InEuro is an independent guide, not a government website: confirm details on the official site before you apply. The India–EU deal is signed but not yet in force.
