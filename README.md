# Сервис заказов

Заказ можно создать, посмотреть и сменить ему статус. В версии для итогового проекта перенёс заказы из памяти в PostgreSQL, добавил транзакции, очередь чеков и остановку по сигналу. Из заданий со звёздочкой сделал JWT, Docker, Compose и gRPC.

## Запуск

Нужен Docker с Compose. При первом запуске создаются пароль базы и ключ JWT. Миграции применяются перед стартом API. HTTP слушает порт 8082, gRPC — 9092.

```sh
docker compose up --build -d --wait
docker compose logs migrate
curl -fsS http://127.0.0.1:8082/health
curl -fsS http://127.0.0.1:8082/api/v1/auth/login -H 'Content-Type: application/json' -d '{"login":"student","password":"workshop-2026"}'
```

Это учебный пользователь. В [Swagger](http://127.0.0.1:8082/swagger/index.html) нажать Authorize и вставить `Bearer <access_token>` из ответа. Токен действует 15 минут. Для всех запросов к `/api/v1/orders` и вложенным путям нужен JWT. Без него вернётся 401. Вход, Swagger и `/health` открыты.

## Что проверить

Примеры есть в [orders.http](postman/orders.http) и [коллекции Postman](postman/orders.postman_collection.json).

1. Создать заказ с двумя клавиатурами по 500 копеек. Проверить сумму 1000 и запомнить ID.
2. Перевести заказ в processing. Выполнить `docker compose restart api` и запросить заказ и историю по тому же ID. Должны остаться обе клавиатуры и два статуса, new и processing.
3. Завершить заказ и попробовать отменить. Вернётся 409, в истории последним останется completed.
4. Для проверки остановки увеличить задержку чека, создать ещё один заказ и сразу остановить API. В логах должно быть видно, что воркер закончил чек до закрытия БД.

```sh
RECEIPT_DELAY=6s docker compose up -d --wait api
# Создать заказ в Swagger
docker compose stop api
docker compose logs --tail=20 api
docker compose up -d --wait api
```

## Как устроено

- [app/main.go](app/main.go) запускает HTTP, gRPC и воркеры. [HTTP-обработчики](app/routers) и [gRPC](app/grpcapi) используют один [сервис заказов](app/service). Проверка позиций, расчёт суммы и переходы статусов в [models](app/models/rules.go).
- [PostgreSQL](app/database/postgres) хранит заказы в orders, позиции в order_items и историю в order_history. Обе дочерние таблицы связаны с orders по order_id. [Миграция](init/00001_orders.sql) задаёт ограничения на цену, количество и статусы.
- Заказ, позиции и первый статус сохраняю одной транзакцией. При смене статуса блокирую заказ через SELECT FOR UPDATE. Если запись истории не прошла, изменение статуса тоже откатывается.
- После commit передаю ID заказа в [очередь](app/worker). По умолчанию 3 воркера и 32 места в очереди. Если места нет, заказ сохраняется, [чек](app/receipt) пропускается, в лог пишется `receipt skipped`. Повторной отправки нет.
- По SIGINT или SIGTERM прекращаю приём запросов HTTP и gRPC, жду текущие запросы, затем воркеров и закрываю БД. Если 8 секунд не хватило, соединения закрываются принудительно, задачи отменяются. Корзина и очередь чеков хранятся в памяти и теряются при перезапуске соответствующего сервиса.

Настройки Compose есть в [.env.example](.env.example). Файл .env для запуска не нужен. WORKERS и QUEUE_SIZE задают число воркеров и размер очереди. DB_TIMEOUT ограничивает время операции с БД, SHUTDOWN_TIMEOUT — время остановки. AUTH_LOGIN, AUTH_PASSWORD_HASH и JWT_TTL задают логин, bcrypt-хеш пароля и срок действия токена. В Compose ключ и пароль БД читаются из файлов JWT_SECRET_FILE и DB_PASSWORD_FILE в отдельных томах.

## Тесты и миграции

Нужны Go 1.26+, make и для временной БД Docker с openssl на хосте. Без TEST_DATABASE_URL тест PostgreSQL пропускается.

```sh
go test ./...
go test -race ./...
go test ./app/auth ./app/routers
go vet ./...
go build ./...
```

Для интеграционного теста поднимаю отдельную БД на порту 55418. В выводе `make integration` проверяю, что TestPostgreSQL прошёл. В тесте ломаю запись истории и проверяю откат транзакции. При неудачном создании заказа чек в очередь не попадает.

```sh
export TEST_DB_PASSWORD="$(openssl rand -hex 18)"
docker compose --profile test up -d --wait test-db
export TEST_DATABASE_URL="postgres://postgres:${TEST_DB_PASSWORD}@127.0.0.1:55418/orders_test?sslmode=disable"
make integration
```

Откат удаляет таблицы. Команды ниже только для этой тестовой базы.

```sh
DATABASE_URL="$TEST_DATABASE_URL" go run ./app/cmd/migrate up
DATABASE_URL="$TEST_DATABASE_URL" ALLOW_DOWN=yes go run ./app/cmd/migrate down
DATABASE_URL="$TEST_DATABASE_URL" go run ./app/cmd/migrate up
```

Можно запустить API локально с этой же базой. Для примера использую учебный пароль и отдельные порты.

```sh
export AUTH_PASSWORD_HASH="$(printf '%s' 'workshop-2026' | go run ./app/cmd/hash)"
DATABASE_URL="$TEST_DATABASE_URL" JWT_SECRET="$(openssl rand -hex 32)" HTTP_ADDR=127.0.0.1:18080 GRPC_ADDR=127.0.0.1:19090 make run
```

После Ctrl+C удалить временную БД.

```sh
docker compose --profile test rm -sfv test-db
unset TEST_DB_PASSWORD TEST_DATABASE_URL AUTH_PASSWORD_HASH
```

## gRPC и магазин

Шлюз и корзина обращаются к заказам по [gRPC](proto/orders/v1/orders.proto). Клиент вызывает CreateOrder, ListOrders, UpdateStatus, GetOrder и GetOrderHistory. В TOKEN подставить access_token без Bearer. Первая команда клиента создаст заказ и переведёт в processing, последняя вернёт InvalidArgument из-за нулевого ID.

```sh
export TOKEN='<access_token>'
curl -fsS -H "Authorization: Bearer $TOKEN" http://127.0.0.1:8082/api/v1/orders
go run ./app/cmd/grpc-client -addr 127.0.0.1:9092 -demo
go run ./app/cmd/grpc-client -id 0
unset TOKEN
```

Для неверных данных возвращаю InvalidArgument, для отсутствующего заказа NotFound, для запрещённого перехода FailedPrecondition. Ошибка JWT даёт Unauthenticated, отмена и таймаут — Canceled и DeadlineExceeded, внутренняя ошибка — Internal. В локальной сети Docker gRPC работает без TLS.

```sh
make receipts
docker compose -f docker-compose.yml -f compose.receipts.yml logs api receipts
```

В [Swagger шлюза](http://127.0.0.1:8083/swagger/index.html) с JWT открыть каталог, добавить товар в корзину, проверить её и оформить заказ. Это последние четыре запроса в orders.http. На шлюзе дополнительно защищены `/api/v1/catalog`, `/api/v1/cart` и `/api/v1/cart/checkout`. [Каталог и корзина](proto/shop/v1/shop.proto) вызывают Products, Put, Get и Checkout. [Сервис чеков](proto/receipt/v1/receipt.proto) принимает ProcessOrder.

Повторная генерация Go-кода и Swagger на macOS нужна только при изменении контрактов.

```sh
brew install protobuf
go install google.golang.org/protobuf/cmd/protoc-gen-go@v1.36.11
go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@v1.6.1
export PATH="$(go env GOPATH)/bin:$PATH"
make proto
make docs
```

[Презентация](docs/presentation/orders.pdf). Остановка всех сервисов с сохранением заказов

```sh
make down
```
