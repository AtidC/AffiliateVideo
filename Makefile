.PHONY: test test-backend test-web test-web-v2 test-worker test-app lint lint-backend lint-web lint-web-v2 lint-app dev-backend backend-log-tail backend-log-grep evidence-log evidence-log-grep dev-web dev-web-v2 web-build web-v2-build web-serve csv-peek csv-count csv-cols csv-search

# Shopee product feed CSV to inspect
CSV_FILE ?= data/shopee/1006_200101_Product Feed All Global Category_20261218T060217_1.csv
CSV_START ?= 0
CSV_COUNT ?= 10
CSV_COLS ?=

# Peek rows from the product feed CSV.
#   make csv-peek                          # first 10 rows, all columns
#   make csv-peek CSV_START=100 CSV_COUNT=5
#   make csv-peek CSV_COLS=title,sale_price,stock CSV_COUNT=3
csv-peek:
	python3 scripts/peek_csv.py "$(CSV_FILE)" --start $(CSV_START) --count $(CSV_COUNT) $(if $(CSV_COLS),--cols "$(CSV_COLS)")

# Count total data rows in the CSV.
csv-count:
	python3 scripts/peek_csv.py "$(CSV_FILE)" --count 0

# List all column names in the CSV header.
csv-cols:
	python3 -c "import csv,sys; csv.field_size_limit(sys.maxsize); r=csv.reader(open('$(CSV_FILE)', newline='', encoding='utf-8-sig')); print('\n'.join(next(r)))"

# Search the CSV for an exact itemid.
#   make csv-search CSV_ITEMID=25157987114
#   make csv-search CSV_ITEMID=25157987114 CSV_COLS=title,sale_price,stock
CSV_ITEMID ?=
csv-search:
	@test -n "$(CSV_ITEMID)" || { echo "usage: make csv-search CSV_ITEMID=<itemid>"; exit 1; }
	python3 scripts/search_item.py "$(CSV_FILE)" "$(CSV_ITEMID)" $(if $(CSV_COLS),--cols "$(CSV_COLS)")

test: test-backend test-web test-worker

BACKEND_LOG_FILE ?= /tmp/affiliate-video-backend.log
BACKEND_LOG_REQUEST_ID ?=

test-backend:
	cd backend && CGO_ENABLED=0 go test ./...

test-web:
	cd web && npm test

test-web-v2:
	cd web-v2 && npm test 

test-worker:
	node --test worker/test/*.test.mjs

test-app:
	cd app && flutter test

lint: lint-backend lint-web

lint-backend:
	cd backend && go vet ./...

lint-web:
	cd web && npm run typecheck

lint-web-v2:
	cd web-v2 && npm run typecheck

lint-app:
	cd app && flutter analyze

API_PORT ?= 8080
WEB_PORT ?= 8081
WEB_V2_PORT ?= 8082
LAN_HOST ?= $(shell ipconfig getifaddr en0 2>/dev/null || ipconfig getifaddr en1 2>/dev/null || true)
API_BASE_URL ?= http://localhost:$(API_PORT)
DEV_API_BASE_URL ?= $(if $(filter-out file default,$(origin API_BASE_URL)),$(API_BASE_URL),$(if $(LAN_HOST),http://$(LAN_HOST):$(API_PORT),$(API_BASE_URL)))

dev-backend:
	cd backend && { set -a; [ -f ../.env ] && . ../.env; set +a; } && \
	if [ -n "$(LAN_HOST)" ]; then \
		lan_origins="http://$(LAN_HOST):$(WEB_PORT),http://$(LAN_HOST):$(WEB_V2_PORT)"; \
		CORS_ALLOWED_ORIGINS="$${CORS_ALLOWED_ORIGINS:+$${CORS_ALLOWED_ORIGINS},}$${lan_origins}"; \
		export CORS_ALLOWED_ORIGINS; \
		echo "[dev-backend] LAN CORS allowed: $${lan_origins}" >&2; \
	fi && \
	LOG_FILE="$(BACKEND_LOG_FILE)" CGO_ENABLED=0 go run ./cmd/api | jq '.'

backend-log-tail:
	@tail -f "$(BACKEND_LOG_FILE)"

backend-log-grep:
	@test -n "$(BACKEND_LOG_REQUEST_ID)" || { echo "usage: make backend-log-grep BACKEND_LOG_REQUEST_ID=<requestID>"; exit 1; }
	@grep "$(BACKEND_LOG_REQUEST_ID)" "$(BACKEND_LOG_FILE)"

# Copy the backend JSONL log into the workspace so VS Code agents
# (e.g. Antigravity) can read it. The evidence dir is gitignored.
EVIDENCE_DIR ?= .agent-evidence
evidence-log:
	@mkdir -p "$(EVIDENCE_DIR)"
	@if [ -f "$(BACKEND_LOG_FILE)" ]; then \
		cp "$(BACKEND_LOG_FILE)" "$(EVIDENCE_DIR)/backend-log.jsonl"; \
		echo "copied $(BACKEND_LOG_FILE) -> $(EVIDENCE_DIR)/backend-log.jsonl"; \
	else \
		echo "no backend log at $(BACKEND_LOG_FILE) (start it with: make dev-backend)"; \
	fi

# Save one requestID's log lines into the evidence dir.
evidence-log-grep:
	@test -n "$(BACKEND_LOG_REQUEST_ID)" || { echo "usage: make evidence-log-grep BACKEND_LOG_REQUEST_ID=<requestID>"; exit 1; }
	@test -f "$(BACKEND_LOG_FILE)" || { echo "no backend log at $(BACKEND_LOG_FILE) (start it with: make dev-backend)"; exit 1; }
	@mkdir -p "$(EVIDENCE_DIR)"
	@grep "$(BACKEND_LOG_REQUEST_ID)" "$(BACKEND_LOG_FILE)" | tee "$(EVIDENCE_DIR)/backend-log-$(BACKEND_LOG_REQUEST_ID).jsonl"

# Run the Web Project (Vite + React) and open its URL in Brave.
# Loads the Shopee Extractor extension automatically via --load-extension.
# Note: --load-extension only applies when Brave launches a NEW browser
# process. If Brave is already running, it opens a tab in the existing
# session and the extension must be loaded once via chrome://extensions.
# Override with: make dev-web BRAVE_APP="Brave Browser" EXTENSION_DIR=/path
BRAVE_APP ?= Brave Browser
EXTENSION_DIR ?= $(CURDIR)/extension
dev-web:
	cd web; VITE_API_BASE_URL=$(DEV_API_BASE_URL) npm run dev -- --port $(WEB_PORT) --host & \
	pid=$$!; \
	trap 'kill "$$pid" 2>/dev/null || true' EXIT INT TERM; \
	curl --retry 30 --retry-delay 1 --retry-connrefused --silent --fail \
		http://localhost:$(WEB_PORT) >/dev/null || true; \
	[ -n "$(LAN_HOST)" ] && echo "[dev-web] Mobile URL: http://$(LAN_HOST):$(WEB_PORT) (API: $(DEV_API_BASE_URL))"; \
	open -a "$(BRAVE_APP)" "http://localhost:$(WEB_PORT)" \
		--args --load-extension="$(EXTENSION_DIR)"; \
	wait "$$pid"

# Build the Web Project for serving from web/dist.
web-build:
	cd web && VITE_API_BASE_URL=$(API_BASE_URL) npm run build

# Serve the release build. Open http://localhost:8081 in Brave.
web-serve: web-build
	cd web && python3 -m http.server $(WEB_PORT) --directory dist

# Mobile-First Editor v2 (independent copy running on port 8082)
dev-web-v2:
	cd web-v2; VITE_API_BASE_URL=$(DEV_API_BASE_URL) npm run dev -- --port $(WEB_V2_PORT) --host & \
	pid=$$!; \
	trap 'kill "$$pid" 2>/dev/null || true' EXIT INT TERM; \
	curl --retry 30 --retry-delay 1 --retry-connrefused --silent --fail \
		http://localhost:$(WEB_V2_PORT) >/dev/null || true; \
	[ -n "$(LAN_HOST)" ] && echo "[dev-web-v2] Mobile URL: http://$(LAN_HOST):$(WEB_V2_PORT) (API: $(DEV_API_BASE_URL))"; \
	open -a "$(BRAVE_APP)" "http://localhost:$(WEB_V2_PORT)" \
		--args --load-extension="$(EXTENSION_DIR)"; \
	wait "$$pid"

web-v2-build:
	cd web-v2 && VITE_API_BASE_URL=$(API_BASE_URL) npm run build


