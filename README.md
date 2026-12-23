# Сервис заказов

Заказ можно создать, посмотреть и сменить ему статус. К REST добавил PostgreSQL, историю статусов, JWT, gRPC и обработку чеков в фоне.

## Запуск

Нужен Docker с Compose. Миграции применяются при запуске.

```sh
docker compose up --build -d --wait
curl -fsS http://127.0.0.1:8082/health
curl -fsS http://127.0.0.1:8082/api/v1/auth/login -H 'Content-Type: application/json' -d '{"login":"student","password":"workshop-2026"}'
```

В [Swagger](http://127.0.0.1:8082/swagger/index.html) нажать Authorize и вставить `Bearer <access_token>`. Токен действует 15 минут. Все запросы к /api/v1/orders требуют токен, иначе вернётся 401.

## Где что лежит

- [app/main.go](app/main.go) запускает HTTP, gRPC и воркеры.
- [app/routers](app/routers) содержит HTTP-обработчики по файлам. Заказы в [orders.go](app/routers/orders.go), вход в [auth.go](app/routers/auth.go).
- [app/service](app/service) связывает REST и [gRPC](app/grpcapi) с хранилищем. Расчёт суммы и допустимые статусы в [app/models](app/models/rules.go).
- [app/database](app/database) содержит PostgreSQL и реализацию в памяти для тестов. Таблицы создаются из [init](init/00001_orders.sql).
- [app/worker](app/worker) отвечает за очередь, [app/receipt](app/receipt) за чеки.
- [app/cmd](app/cmd) содержит дополнительные команды. В [docs](docs) лежат Swagger и [презентация](docs/presentation/orders.pdf), в [postman](postman) примеры запросов.

## Как работает

1. Считаю сумму в копейках. Заказ, позиции и первый статус записываю в orders, order_items и order_history одной транзакцией.
2. Только после commit отправляю номер заказа в очередь. Если места нет, пропускаю чек и пишу в лог. Заказ уже сохранён.
3. При смене статуса блокирую строку через SELECT FOR UPDATE. Если одновременно завершить и отменить заказ в обработке, один запрос получит 409. При ошибке записи истории откатывается и сам статус.
4. По SIGINT или SIGTERM жду завершения запросов, затем воркеров и закрываю БД. Корзина и очередь чеков хранятся в памяти и теряются при перезапуске соответствующего сервиса.

Настройки в [.env.example](.env.example). WORKERS задаёт число воркеров, QUEUE_SIZE — размер очереди. DB_TIMEOUT ограничивает время на запрос к БД, SHUTDOWN_TIMEOUT — на остановку. По умолчанию .env не нужен.

## Проверка

Для команд ниже нужны Go 1.26+, Python 3, make и Docker. Скрипт test-db.sh сам создаёт временную PostgreSQL и передаёт TEST_DATABASE_URL. Без этой переменной тест PostgreSQL пропускается.

```sh
go test ./...
./scripts/test-db.sh go test -race -count=1 ./...
go vet ./...
go build ./...
make lifecycle
python3 scripts/demo.py --restart --grpc
```

Каталог, корзина и отдельный сервис чеков. В [Swagger шлюза](http://127.0.0.1:8083/swagger/index.html) для /api/v1/catalog, /api/v1/cart и /api/v1/cart/checkout тоже нужен JWT.

```sh
make receipts
python3 scripts/demo.py --url http://127.0.0.1:8083 --shop
```

Применить и откатить миграцию на временной БД

```sh
./scripts/test-db.sh sh -ec '
  export DATABASE_URL="$TEST_DATABASE_URL"
  go run ./app/cmd/migrate up
  ALLOW_DOWN=yes go run ./app/cmd/migrate down
'
```

Остановка

```sh
make down
```
