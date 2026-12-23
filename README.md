# Investudy

Сервис для загрузки, хранения и отдачи финансовой информации: отчёт о прибылях и убытках по
денежным операциям на сайте, в REST API и в Telegram-боте.

```
Google Sheets → cmd/parser → PostgreSQL → Telegram-бот
                                        → REST API → веб-интерфейс (web/)
```

Шесть бинарников на Go в одном Docker-образе; сайт — отдельный образ с nginx.

| Бинарник          | Роль                                         | Как живёт                         |
| ----------------- | -------------------------------------------- | --------------------------------- |
| **cmd/parser/**   | загрузка среза из Google Sheets в PostgreSQL | одноразовый, запускается кроном   |
| **cmd/migrator/** | миграции БД (golang-migrate)                 | одноразовый, стартует до сервисов |
| **cmd/prunedb/**  | чистка истории снепшотов (`-scheme monthly`) | одноразовый, запускается кроном   |
| **cmd/admin/**    | первый администратор сайта (`-login almas`)  | одноразовый, запускается руками   |
| **cmd/bot/**      | Telegram-бот, читает из PostgreSQL           | демон                             |
| **cmd/api/**      | REST API на fiber, читает из PostgreSQL      | демон                             |

## Возможности

- **Сайт** (React): дашборд, ОПиУ по месяцам, кварталам и годам, по компании и по подразделению, с расшифровкой сумм до
  проводок, детальные данные с выгрузкой в XLSX и PDF; администратору — пользователи, токены,
  структура ОПиУ и настройки.
- **REST API**: то же самое, плюс доступ для сторонних сервисов по токену. Swagger —
  `/api/docs`, описание только доступного по токену — `/api/docs/external`.
- **Telegram-бот**: `/closed_reports` — сводка по закрытым периодам.

Впереди — недельный ОПиУ ([docs/web.md](docs/web.md)).

Отчёт виден по роли, до определённой строки включительно: руководитель отдела — своё
подразделение до валовой прибыли, операционный директор — до операционной, коммерческий — до
чистой, учредитель и финансовый директор — все данные. Дашборд по компании виден всем ролям.
Подробно — [docs/access.md](docs/access.md).

## Быстрый старт

Нужны Go 1.27, Node.js 26, Docker и service account Google с доступом к таблице
([docs/parser.md](docs/parser.md)).

```bash
cp .env.example .env   # заполнить; переменные описаны в самом файле
make up                # PostgreSQL
make migrate-up        # схема
make admin LOGIN=almas # администратор сайта, спросит пароль
make dev-parser        # загрузить срез из Google Sheets
make dev-web           # API и сайт на http://localhost:5175
```

Остальных пользователей администратор заводит на сайте. Бот запускается отдельно: `make dev-bot`.

## Разработка

```bash
make help              # все цели
make generate          # сервер и TS-типы из api/openapi.yaml
make check             # fmt + vet + lint + test
make check-web         # фронтенд: линтер, типы, тесты, сборка
make build             # бинарники в _bin/
```

Интеграционные тесты очищают базу, поэтому адрес тестовой задаётся явно:
`make test-integration TEST_DATABASE_URL=postgres://...`.

Тег `v*` запускает в CI проверки и публикует два образа — `investudy_bot` и `investudy_web`.

## Документация

- [CLAUDE.md](CLAUDE.md) — архитектура и принятые решения
- [CONTEXT.md](CONTEXT.md) — словарь терминов проекта
- [docs/plans/pnl-architecture.md](docs/plans/pnl-architecture.md) — схема данных, контракт API, порядок работ
- [docs/web.md](docs/web.md) — сайт
- [docs/api.md](docs/api.md) — REST API
- [docs/bot.md](docs/bot.md) — Telegram-бот
- [docs/access.md](docs/access.md) — полномочия: роли, администратор, токены
- [docs/pnl-structure.md](docs/pnl-structure.md) — строки отчёта и отбор по статьям
- [docs/source-data.md](docs/source-data.md) — колонки листа и справочники
- [docs/parser.md](docs/parser.md) — особенности разбора листа
- [docs/data-versioning.md](docs/data-versioning.md) — версионирование `data` снепшотами
- [docs/deploy.md](docs/deploy.md) — деплой
- [docs/queries.md](docs/queries.md) — ручные SQL-запросы
