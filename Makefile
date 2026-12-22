.PHONY: test test-backend test-app lint lint-backend lint-app dev-backend dev-web web-build web-serve d1-sql d1-import csv-peek csv-count csv-cols csv-search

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

test: test-backend test-app

D1_DATABASE ?= affiliate-video
D1_CSV_FILES ?= data/shopee/1006_200101.csv data/shopee/1006_200189.csv
D1_IMPORT_SQL ?= data/shopee/d1_import.sql

test: test-backend test-app

test-backend:
	cd backend && CGO_ENABLED=0 go test ./...

test-app:
	cd app && flutter test

lint: lint-backend lint-app

lint-backend:
	cd backend && go vet ./...

lint-app:
	cd app && flutter analyze

dev-backend:
	cd backend && go run ./cmd/api

# Run the Web Project (Vite + React) and open its URL in Brave.
# Loads the Shopee Extractor extension automatically via --load-extension.
# Note: --load-extension only applies when Brave launches a NEW browser
# process. If Brave is already running, it opens a tab in the existing
# session and the extension must be loaded once via chrome://extensions.
# Override with: make dev-web BRAVE_APP="Brave Browser" EXTENSION_DIR=/path
WEB_PORT ?= 8081
API_BASE_URL ?= http://localhost:8080
BRAVE_APP ?= Brave Browser
EXTENSION_DIR ?= $(CURDIR)/extension
dev-web:
	cd web; VITE_API_BASE_URL=$(API_BASE_URL) npm run dev -- --port $(WEB_PORT) & \
	pid=$$!; \
	trap 'kill "$$pid" 2>/dev/null || true' EXIT INT TERM; \
	curl --retry 30 --retry-delay 1 --retry-connrefused --silent --fail \
		http://localhost:$(WEB_PORT) >/dev/null || true; \
	open -a "$(BRAVE_APP)" "http://localhost:$(WEB_PORT)" \
		--args --load-extension="$(EXTENSION_DIR)"; \
	wait "$$pid"

# Build the Web Project for serving from web/dist.
web-build:
	cd web && VITE_API_BASE_URL=$(API_BASE_URL) npm run build

# Serve the release build. Open http://localhost:8081 in Brave.
web-serve: web-build
	cd web && python3 -m http.server $(WEB_PORT) --directory dist

d1-sql:
	python3 scripts/import_shopee_csv_to_d1.py $(D1_CSV_FILES) --replace --output $(D1_IMPORT_SQL)

d1-import: d1-sql
	npx -y wrangler@latest d1 execute "$(D1_DATABASE)" --remote --file="$(D1_IMPORT_SQL)"
