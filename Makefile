# Local development. Values in infra/dev.env are throwaway.
include infra/dev.env
-include .env   # your own secrets (SARVAM_API_KEY); never committed
export
# the local OCR program, when `make ocr` has installed it; without it scanned notices need tesseract, or stay unread
ifneq ($(wildcard .ocr/bin/indra-ocr),)
PDFREAD_INDRA ?= $(CURDIR)/.ocr/bin/indra-ocr
endif

COMPOSE = docker compose -f infra/docker-compose.yml

.PHONY: snapshot deal-tariff settings setting budget lan watch mocktest translate translate-catalog review-sheet review-apply tariff products up down migrate seed ingest lookups export worksheet api test web

up:        ## start the local database
	$(COMPOSE) up -d --wait db
down:
	$(COMPOSE) down
migrate:   ## apply database migrations
	cd server && go run ./cmd/migrate
seed:      ## load curated schemes and sources
	cd server && go run ./cmd/ingest seed ../data/seed
ingest:    ## one refresh run now, for the sources that are due
	cd server && go run ./cmd/ingest run
watch:     ## stay running and refresh every INGEST_EVERY (infra/dev.env, 24h); make watch INGEST_EVERY=6h overrides it
	cd server && go run ./cmd/ingest watch
read:      ## read the PDFs of official notices not read yet into catalog.notice_text; make read FILE=notice.pdf prints what the reader makes of one file
	cd server && go run ./cmd/ingest read $(FILE)
ocr:       ## one-time: install the local OCR program for scanned notices (Indra OCR, runs on this machine's CPU) into .ocr/ and fetch its models (about 500 MB in all)
	python3 -m venv .ocr && .ocr/bin/pip install --quiet indra-ocr==1.3.1
	HF_HUB_OFFLINE=0 .ocr/bin/python -c "import indra_ocr; indra_ocr.load(math=False)"
lookups:   ## download and load reference lists such as RoDTEP Appendix 4R (needs pdftotext)
	cd server && go run ./cmd/ingest lookups ../data/seed
tariff:    ## download India's full tariff schedule from DGFT now and rebuild products (normally weekly, see sources.yaml)
	cd server && go run ./cmd/ingest tariff
products:  ## build the product table, link products to schemes, embed them (run after seed and lookups). Embedding new or changed products costs credits; SARVAM_API_KEY= on the command line skips it
	cd server && go run ./cmd/ingest products
deal-tariff: ## download a trade deal's tariff schedule and the market's import figures (needs pdftotext): make deal-tariff DEAL=eu
	cd server && go run ./cmd/ingest deal-tariff $(or $(DEAL),eu)
snapshot:  ## save the catalogue data to infra/snapshot/catalog.sql.gz, which a fresh ./run.sh loads instead of downloading everything
	infra/snapshot.sh save
export:    ## write the published catalogue for the website build
	cd server && go run ./cmd/ingest export ../web/public/catalog
translate: ## write the site's fixed text in each Indian language (only new or changed sentences are sent). Costs credits: shows the character count and stops unless CONFIRM=yes
	cd web && bun scripts/translate-ui.ts
translate-catalog: ## translate new or changed scheme and guide text into every site language, then write each language's files (slow the first time). Costs credits: shows the character count and stops unless CONFIRM=yes
	cd server && go run ./cmd/ingest translate ../web/public/catalog $(LANGS)
review-sheet: ## write one language's translations for a reviewer: make review-sheet LANG_CODE=hi
	cd server && go run ./cmd/ingest review-sheet $(LANG_CODE) ../docs/review-$(LANG_CODE).csv
review-apply: ## read a reviewed sheet back: make review-apply LANG_CODE=hi REVIEWER="Name"
	cd server && go run ./cmd/ingest review-apply $(LANG_CODE) ../docs/review-$(LANG_CODE).csv "$(REVIEWER)"
worksheet: ## list every detail still missing from the catalogue, with who to ask
	cd server && go run ./cmd/ingest worksheet ../docs/scheme-worksheet.csv
api:
	cd server && go run ./cmd/api
test:
	cd server && go test ./...
mocktest:  ## the search, the plan, the lookup, the spending budget and visitor data against the real tables with a stand-in for Sarvam: no credits used
	cd server && go test ./internal/intake ./internal/plan ./internal/budget ./internal/visitor ./internal/events ./cmd/api -run 'Mock' -count=1 -v
settings:  ## show the settings an administrator can change (the API must be running)
	@curl -fsS -H "Authorization: Bearer $(ADMIN_TOKEN)" http://localhost:$(PORT)/admin/settings
budget:    ## today's spending on the language service against the caps; nobody is named (the API must be running)
	@curl -fsS -H "Authorization: Bearer $(ADMIN_TOKEN)" http://localhost:$(PORT)/admin/budget; echo
setting:   ## change one: make setting KEY=voice_silence_ms VALUE=2500   (0 turns voice auto-stop off); make setting KEY=budget_visitor_credits VALUE=10
	@curl -sS -X PUT -H "Authorization: Bearer $(ADMIN_TOKEN)" -H "Content-Type: application/json" -d '{"value": $(VALUE)}' http://localhost:$(PORT)/admin/settings/$(KEY); echo
lan:       ## the one address for phones on the same Wi-Fi: this computer's address, port 3000, https (started by ./run.sh --lan, which sets LAN_HOST)
	cd server && LAN_CERT_DIR=../.run go run ./cmd/lan
web:       ## website on http://localhost:3000 (PORT in infra/dev.env is the API's, so it is set here)
	cd web && PORT=3000 bun run dev $(if $(LAN_HOST),-- -H 127.0.0.1,)
