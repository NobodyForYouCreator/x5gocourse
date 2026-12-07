# Swagger

Спецификация уже включена в репозиторий. Swagger UI доступен по адресу
[http://localhost:8080/swagger/index.html](http://localhost:8080/swagger/index.html)
после запуска API.

После изменения аннотаций запустите из папки `project`:

```bash
go run github.com/swaggo/swag/cmd/swag@v1.16.6 init -g cmd/api/main.go -o docs --parseInternal
```

Команда обновит `docs.go`, `swagger.json` и `swagger.yaml`.
