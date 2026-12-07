# Сервис заказов

REST API на Go для создания и просмотра заказов, смены статусов и чтения их истории. PostgreSQL хранит данные между перезапусками сервиса.

## Запуск

Все команды выполняются из папки `project`.

### Docker Compose (задание со звёздочкой)

```bash
cp .env.example .env
docker compose up --build --wait
curl -f http://localhost:8080/health
```

Compose собирает API из `Dockerfile`, дожидается готовности PostgreSQL и проверяет `/health`. Данные сохраняются в томе `orders-data`. Сервис доступен на локальном порту 8080. Остановка окружения с сохранением данных — `docker compose down`.

### Локально

Нужны Go 1.22+ и доступный PostgreSQL. Пример для локального PostgreSQL, в котором роль и базы ещё не созданы. Команды `createuser` и `createdb` выполняются от администратора PostgreSQL.

```bash
createuser --pwprompt orders
createdb -O orders orders
createdb -O orders orders_test
```

В командах ниже используется демонстрационный пароль `orders`. Для своей базы задайте адрес и данные доступа в `.env`.

```bash
cp .env.example .env
set -a
. ./.env
set +a
go run ./cmd/api
```

Сервис проверяет подключение и применяет миграции при старте. По умолчанию HTTP слушает `:8080`. Адрес можно задать через `HTTP_ADDR`.

## API

Swagger UI доступен по адресу [http://localhost:8080/swagger/index.html](http://localhost:8080/swagger/index.html).

| Метод | Маршрут | Назначение |
|---|---|---|
| GET | `/health` | Проверить доступность сервиса |
| POST | `/api/v1/orders` | Создать заказ |
| GET | `/api/v1/orders` | Получить список заказов |
| GET | `/api/v1/orders/{id}` | Получить заказ по ID |
| PATCH | `/api/v1/orders/{id}/status` | Изменить статус |
| GET | `/api/v1/orders/{id}/history` | Получить историю статусов |

Сумма заказа равна сумме произведений количества на цену каждой позиции. Цена указана в минимальных денежных единицах.

```bash
curl -X POST http://localhost:8080/api/v1/orders \
  -H 'Content-Type: application/json' \
  -d '{"items":[{"name":"Mouse","quantity":2,"price":15000}]}'
```

Заказ создаётся со статусом `new`. Разрешены переходы `new → processing`, `new → cancelled`, `processing → completed` и `processing → cancelled`.

Ответы с заказом содержат поле `history`. Историю также можно получить отдельным запросом.
Каждый ответ содержит `X-Request-Id`, который совпадает с `request_id` в логах.
Неизвестные поля в JSON дают `400 INVALID_JSON`. Максимальный размер тела JSON-запроса — 1 МиБ, при превышении возвращается `413 REQUEST_BODY_TOO_LARGE`.

Для проверки смены статуса и истории подставьте ID из ответа на создание.

```bash
id=1
curl -X PATCH "http://localhost:8080/api/v1/orders/$id/status" \
  -H 'Content-Type: application/json' -d '{"status":"processing"}'
curl "http://localhost:8080/api/v1/orders/$id/history"
```

## Структура и схема БД

- `internal/handler` — HTTP API, JSON и middleware. Контекст запроса передаётся до SQL-операций.
- `internal/service` — валидация, расчёт суммы и проверка переходов статуса.
- `internal/repository/postgres` — PostgreSQL-репозиторий и миграции.
- `docs` — сгенерированная спецификация Swagger.

В PostgreSQL позиции и записи истории ссылаются на заказ внешними ключами. Первичные ключи задают идентификаторы, `NOT NULL` и `CHECK` ограничивают значения, индексы по `(order_id, id)` ускоряют получение позиций и истории в порядке записи. Создание заказа с позициями и первой записью истории выполняется в одной транзакции. Смена статуса и запись истории также выполняются вместе. При конкурирующем изменении сервис перечитывает актуальный статус и снова проверяет переход.

Миграция `001_orders.up.sql` применяется автоматически и отмечается в `order_schema_migrations`. Повторный запуск сохраняет данные. Обратная миграция удаляет таблицы заказов и данные. На пустой учебной базе её можно проверить после остановки сервиса:

```bash
psql "$DATABASE_URL" -v ON_ERROR_STOP=1 --single-transaction \
  -f internal/repository/postgres/migrations/001_orders.down.sql
```

Следующий старт снова применит миграцию.

## Проверки

```bash
export TEST_DATABASE_URL='postgres://orders:orders@127.0.0.1:5432/orders_test?sslmode=disable'
go test ./...
go test -race ./...
go vet ./...
go build ./...
go test ./internal/service -cover
```

Модульные тесты проверяют бизнес-правила, API-тесты — маршруты, JSON и HTTP-коды. Интеграционные тесты используют настоящий PostgreSQL и проверяют миграции, откат транзакций, конкурирующие переходы и отмену SQL по дедлайну. Они создают временную схему и пропускаются при пустом `TEST_DATABASE_URL`. GitHub Actions поднимает тестовый PostgreSQL и запускает все три группы.

Проверка управляемой остановки для локального запуска:

```bash
go build -o ./bin/order-service ./cmd/api
./bin/order-service &
pid=$!
```

После успешного ответа `/health` отправьте сигнал в той же оболочке:

```bash
kill -TERM "$pid"
wait "$pid"
```

Сервис прекращает принимать новые запросы, даёт активным запросам до пяти секунд на завершение и закрывает пул соединений.
