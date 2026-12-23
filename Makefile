# Единый .env из корня подхватывается автоматически: бинарники читают настройки
# из окружения, и держать их для make отдельно — верный способ рассинхронизации.
# Оговорка: make трактует `#` как начало комментария, поэтому значение с решёткой
# (например пароль) нужно закавычить в .env.
ifneq (,$(wildcard .env))
include .env
export
endif

# Каталоги с кодом перечислены явно, а не через «.»: обход всего репозитория
# спотыкается на _volume_db — файлы базы (bind-mount из docker-compose.yml)
# принадлежат root с правами 0700, и gofmt падает с «permission denied»,
# пока стенд поднят.
GO_DIRS := ./api ./cmd ./internal ./migrate ./tools

COMPOSE := docker compose -f docker-compose.yml
IMAGE   ?= investudy_bot:latest
WEB_IMAGE ?= investudy_web:latest
SCHEME  ?= monthly
ROLE    ?= cfo
PKG     ?= ./...

.DEFAULT_GOAL := help

.PHONY: help
help: ## показать список целей
	@grep -hE '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) \
		| awk 'BEGIN{FS=":.*?## "}{printf "  \033[36m%-18s\033[0m %s\n", $$1, $$2}'

# --- разработка ------------------------------------------------------------

.PHONY: dev-parser
dev-parser: ## один прогон парсера (загрузка среза из Google Sheets)
	go run ./cmd/parser

.PHONY: dev-bot
# TZ задаётся явно: бот считает границы месяца и квартала по зоне процесса,
# а на хосте она произвольная. В docker-compose.yml сервису задана та же зона,
# и локальный прогон должен отвечать то же самое, что и развёрнутый.
dev-bot: ## запустить бота локально (демон, до Ctrl+C)
	TZ=Asia/Almaty go run ./cmd/bot

# API_COOKIE_SECURE=false — только здесь: локально API слушает http, а
# Secure-cookie браузер по http не вернёт, и вход «не держался» бы.
DEV_API_ENV := TZ=Asia/Almaty API_COOKIE_SECURE=false

# Код из контракта обновляется сам: цели, которые собирают API или сайт, зависят от
# этих файлов, и правка api/openapi.yaml перегенерирует их перед сборкой.
OAS_GO := internal/api/oas/oas.gen.go
OAS_TS := web/src/api/schema.d.ts

$(OAS_GO): api/openapi.yaml internal/api/oas/oapi-codegen.yaml
	go generate ./internal/api/oas/
	@touch $@

$(OAS_TS): api/openapi.yaml | web/node_modules
	cd web && npm run gen:api
	@touch $@

.PHONY: dev-api
dev-api: $(OAS_GO) ## запустить REST API локально (демон, до Ctrl+C)
	$(DEV_API_ENV) go run ./cmd/api

.PHONY: dev-web
# API собирается, а не запускается через go run: тот не передаёт сигнал дочернему
# процессу, и API пережил бы остановку, держа порт. Уже запущенный make dev-api не
# мешает: берётся он, и по Ctrl+C его не трогаем. Не поднялся API — сайт не стартует:
# ошибка (база, .env) видна сразу, а не как 502 на странице входа.
dev-web: web/node_modules $(OAS_GO) $(OAS_TS) ## запустить API и сайт на :5175 (до Ctrl+C)
	@health=http://127.0.0.1:$(API_PORT)/healthz; \
	if curl -fs -o /dev/null $$health; then \
		echo "API уже запущен на порту $(API_PORT) — используется он"; \
	else \
		go build -o _bin/api ./cmd/api || exit 1; \
		$(DEV_API_ENV) ./_bin/api & api=$$!; \
		trap 'kill $$api 2>/dev/null; wait $$api' EXIT; \
		trap 'exit 130' INT TERM; \
		until curl -fs -o /dev/null $$health; do \
			kill -0 $$api 2>/dev/null || { echo "API не запустился, причина выше"; exit 1; }; \
			sleep 0.2; \
		done; \
	fi; \
	cd web && npm run dev

# Обе стороны контракта одной командой: сервер и типы фронта из одного файла
# не должны разъезжаться из-за забытого второго шага.
.PHONY: generate
generate: web/node_modules ## перегенерировать сервер и TS-типы из api/openapi.yaml
	go generate ./internal/api/oas/
	cd web && npm run gen:api

# Пакеты ставятся заново, только когда изменился package-lock.json.
web/node_modules: web/package-lock.json
	cd web && npm ci
	@touch $@

.PHONY: migrate-up
migrate-up: ## накатить миграции
	go run ./cmd/migrator -typeTask up

.PHONY: migrate-down
migrate-down: ## откатить последнюю миграцию
	go run ./cmd/migrator -typeTask down

.PHONY: prune
prune: ## почистить историю снепшотов (SCHEME=monthly)
	go run ./cmd/prunedb -scheme $(SCHEME)

.PHONY: admin
admin: ## завести администратора сайта (LOGIN=almas, ROLE=cfo); спросит пароль
	@test -n "$(LOGIN)" || { echo "Укажите логин: make admin LOGIN=almas"; exit 1; }
	@go run ./cmd/admin -login '$(LOGIN)' -role '$(ROLE)'

# --- сборка ----------------------------------------------------------------

.PHONY: build
build: $(OAS_GO) ## собрать все бинарники в _bin/
	go build -o _bin/ ./cmd/...

.PHONY: docker-build
docker-build: ## собрать образ (IMAGE=investudy_bot:latest)
	docker build -t $(IMAGE) .

.PHONY: docker-build-web
docker-build-web: ## собрать образ сайта (WEB_IMAGE=investudy_web:latest)
	docker build -t $(WEB_IMAGE) -f deploy/web/Dockerfile .

# --- проверки --------------------------------------------------------------

.PHONY: test
test: ## тесты без БД (интеграционные пропускаются)
	go test $(PKG)

.PHONY: test-integration
test-integration: ## тесты с БД; нужен TEST_DATABASE_URL
	@test -n "$(TEST_DATABASE_URL)" || { \
		echo "TEST_DATABASE_URL не задан."; \
		echo ""; \
		echo "Переменная намеренно НЕ выводится из .env: тесты начинают с TRUNCATE,"; \
		echo "и прогон против боевой базы стёр бы рабочие данные. Адрес указывается явно:"; \
		echo ""; \
		echo "  make test-integration TEST_DATABASE_URL=postgres://user:pass@localhost:5432/db"; \
		exit 1; }
	@# -p 1: оба пакета начинают с TRUNCATE одной базы и параллельно
	@# стирали бы данные друг друга посреди теста.
	TEST_DATABASE_URL='$(TEST_DATABASE_URL)' go test -p 1 -count=1 ./internal/repository/ ./internal/api/

.PHONY: lint
lint: ## golangci-lint
	golangci-lint run ./...

.PHONY: vet
vet: ## go vet
	go vet ./...

.PHONY: fmt
fmt: ## отформатировать код
	gofmt -w $(GO_DIRS)

.PHONY: check-web
check-web: web/node_modules ## фронтенд: линтер, типы, тесты, свежесть типов API, сборка
	cd web && npm run lint && npm run typecheck && npm test && npm run check:api && npm run build

.PHONY: check
check: fmt vet lint test ## формат, vet, линтер и тесты разом

# --- продуктив -------------------------------------------------------------

.PHONY: up
up: ## поднять стенд (Postgres)
	$(COMPOSE) up -d

.PHONY: down
down: ## погасить стенд (данные в _volume_db остаются)
	$(COMPOSE) down

.PHONY: ps
ps: ## состояние сервисов
	$(COMPOSE) ps

.PHONY: logs
logs: ## логи стенда
	$(COMPOSE) logs -f
