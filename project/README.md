# Сервис заказов

REST API на Go для создания заказов, просмотра списка и изменения статусов. Заказы хранятся в памяти и сбрасываются при перезапуске сервера

## Запуск

Нужен Go 1.22 или новее. Все команды выполняются из папки `project`

```bash
go run ./cmd/api
```

По умолчанию сервер слушает порт `8080`. Адрес можно задать через `HTTP_ADDR`

Проверка запуска:

```bash
curl http://localhost:8080/health
```

Swagger UI: http://localhost:8080/swagger/index.html

## API

| Метод | Маршрут | Назначение |
|---|---|---|
| GET | `/health` | Проверить доступность сервиса |
| POST | `/api/v1/orders` | Создать заказ |
| GET | `/api/v1/orders` | Получить список заказов |
| GET | `/api/v1/orders/{id}` | Получить заказ по ID |
| PATCH | `/api/v1/orders/{id}/status` | Изменить статус |
| GET | `/api/v1/orders/{id}/history` | Получить историю статусов |

Пример создания заказа. Цена указана в минимальных денежных единицах.

```bash
curl -X POST http://localhost:8080/api/v1/orders \
  -H 'Content-Type: application/json' \
  -d '{"items":[{"name":"Mouse","quantity":2,"price":15000}]}'
```

Заказ создаётся со статусом `new`. Разрешены переходы
`new → processing`, `new → cancelled`, `processing → completed`
и `processing → cancelled`.

## Структура

- `internal/handler` — HTTP API и middleware.
- `internal/service` — валидация, расчёт суммы и правила переходов.
- `internal/repository/memory` — хранение заказов в памяти.
- `docs` — сгенерированная документация Swagger.

## Проверки

```bash
go test ./...
go test ./internal/service/... -cover
go vet ./...
go build ./...
```