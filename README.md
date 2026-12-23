# Сервис заказов

Заказ можно создать, посмотреть и сменить ему статус. В версии для итогового проекта перенёс заказы из памяти в PostgreSQL, добавил транзакции, очередь чеков и остановку по сигналу. Из заданий со звёздочкой сделал JWT, Docker, Compose и gRPC.

## Запуск

Нужны Docker с Compose, make и openssl. Для входа из терминала нужны curl и jq. Для тестов и gRPC-клиента нужен Go 1.26+.

```sh
make up
make health
make login
```

[.env.example](.env.example) содержит настройки для защиты и демонстрации. Локальный `.env` лежит рядом с Makefile и в Git не попадает. Если его нет, `make up` создаёт файл со случайным учебным паролем. Готовый файл можно положить в корень до запуска. С ним работает и `docker compose up --build`.

`make login` выводит готовую строку `Bearer …`. На Mac её можно скопировать через `make login | pbcopy`. В [Swagger шлюза](http://127.0.0.1:8083/swagger/index.html) и [Swagger заказов](http://127.0.0.1:8082/swagger/index.html) нажать Authorize и вставить строку целиком. Токен действует 15 минут при настройках из примера. Для входа вручную в POST /api/v1/auth/login взять логин и пароль из `.env`.

```sh
make catalog
make orders
make demo
```

Первые две команды сами получают токен и запрашивают каталог и список заказов. Последняя создаёт заказ по gRPC, переводит в processing и выводит историю. Каждое выполнение `make demo` создаёт новый заказ.

## Что проверить

Для [коллекции Postman](postman/orders.postman_collection.json) задать локальные переменные `base_url`, `login` и `password`. Для [orders.http](postman/orders.http) передать в окружение REST Client переменные APP_HOST, HTTP_PORT, GATEWAY_PORT, AUTH_LOGIN и AUTH_PASSWORD из своего `.env`.

1. Создать заказ с двумя клавиатурами по 500 копеек. Проверить сумму 1000 и запомнить ID.
2. Перевести заказ в processing. Выполнить `docker compose restart api` и запросить заказ и историю по тому же ID. Должны остаться обе клавиатуры и два статуса, new и processing.
3. Завершить заказ и попробовать отменить. Вернётся 409, в истории последним останется completed.
4. В [Swagger шлюза](http://127.0.0.1:8083/swagger/index.html) с тем же JWT открыть каталог, положить товар в корзину и оформить заказ. Проверить, что корзина пуста, заказ доступен через API, а в логах есть чек с тем же order_id. Это последние четыре запроса в orders.http.

Для проверки остановки увеличиваю задержку чека до 6 секунд, а время ожидания ответа от сервиса чеков до 7 секунд. Создаю заказ через API и сразу останавливаю его. В логах должно появиться `remote receipt ready` до `database closed`.

```sh
RECEIPT_DELAY=6s RECEIPT_RPC_TIMEOUT=7s docker compose up -d --wait receipts api
# Создать заказ в Swagger
docker compose stop api
docker compose logs --tail=20 api receipts
docker compose up -d --wait receipts api
```

## Где какой сервис

В каждой папке есть main.go, Dockerfile и код в app. В корне один go.mod и [docker-compose.yml](docker-compose.yml).

| Сервис в Compose | Код | Что делает |
| --- | --- | --- |
| api | [orders](services/orders) | Принимает заказы по REST на 8082 и gRPC на 9092, работает с PostgreSQL и очередью чеков |
| gateway | [gateway](services/gateway) | Принимает HTTP на 8083, проверяет JWT и вызывает сервисы по gRPC |
| catalog | [catalog](services/catalog) | Возвращает список товаров и цены |
| cart | [cart](services/cart) | Хранит корзину, берёт цены из каталога, создаёт заказ и после успеха очищает корзину |
| receipts | [receipts](services/receipts) | Получает order_id и worker_id по gRPC и пишет результат обработки в лог |

Каталог, корзина и чеки доступны внутри сети Compose. На шлюзе дополнительно защищены `/api/v1/catalog`, `/api/v1/cart` и `/api/v1/cart/checkout`. Контейнеры init и migrate завершаются после подготовки ключей и схемы БД.

Пересобрать и заменить только каталог, не перезапуская корзину и остальные сервисы

```sh
docker compose build catalog
docker compose up -d --no-deps --force-recreate --wait catalog
docker compose images
docker compose logs api receipts
```

## Как сохраняется заказ

1. [HTTP](internal/routers) и [gRPC](services/orders/app/grpcapi) используют один [сервис заказов](services/orders/app/service). Проверка позиций, расчёт суммы и переходы статусов в [models](internal/models/rules.go).
2. В [PostgreSQL](services/orders/app/database/postgres) одной транзакцией записываю заказ в orders, позиции в order_items и первый статус в order_history. Обе дочерние таблицы связаны с orders по order_id. [Миграция](init/00001_orders.sql) задаёт ограничения на цену, количество и статусы.
3. После commit передаю ID заказа в [очередь](services/orders/app/worker). По умолчанию 3 воркера и 32 места. Если места нет, в лог пишется `receipt skipped`. При недоступности сервиса чеков заказ тоже сохраняется. Повторной отправки чека нет.
4. При смене статуса блокирую заказ через SELECT FOR UPDATE. Если запись истории не прошла, изменение статуса тоже откатывается.

По SIGINT или SIGTERM прекращаю приём запросов HTTP и gRPC, жду текущие запросы, затем воркеров и закрываю БД. Если 8 секунд не хватило, соединения закрываются принудительно, задачи отменяются. Корзина и очередь чеков хранятся в памяти и теряются при перезапуске соответствующего сервиса.

## Настройки

В `.env` используется формат `ИМЯ=значение` без кавычек, пробелов, знаков `$` и `#`. Этот файл читают Make и Compose. После изменения пароля выполнить `make down` и `make up`. Данные заказов сохраняются.

- AUTH_LOGIN и AUTH_PASSWORD задают учебную учётную запись. Пароль для клиента находится только в локальном файле. Compose передаёт его в init через secret. API и шлюз получают bcrypt-хеш через AUTH_PASSWORD_HASH_FILE. JWT_SECRET_FILE и DB_PASSWORD_FILE указывают на файлы в отдельных томах. Ключ подписи и пароль PostgreSQL создаются при первом запуске.
- APP_HOST, HTTP_PORT, GATEWAY_PORT, GRPC_PORT, DB_PORT и TEST_DB_PORT задают адрес и внешние порты. DB_USER, DB_NAME и DB_ADDR задают параметры подключения к PostgreSQL внутри сети Compose.
- WORKERS и QUEUE_SIZE задают число воркеров и размер очереди. RECEIPT_DELAY задаёт время имитации чека. JWT_TTL задаёт срок действия токена. Переменные с окончанием TIMEOUT ограничивают время HTTP-запросов, вызовов gRPC, операций с БД и остановки сервисов.

## Тесты и миграции

Нужны Go 1.26+ и make. Для временной БД понадобятся Docker и openssl. Без TEST_DATABASE_URL тест PostgreSQL пропускается.

```sh
go test ./...
go test -race ./...
go test ./internal/auth ./internal/routers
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
DATABASE_URL="$TEST_DATABASE_URL" go run ./cmd/migrate up
DATABASE_URL="$TEST_DATABASE_URL" ALLOW_DOWN=yes go run ./cmd/migrate down
DATABASE_URL="$TEST_DATABASE_URL" go run ./cmd/migrate up
```

Можно запустить только API локально с этой же базой. Без RECEIPT_ADDR воркеры формируют чеки в самом приложении. Использую учебный пароль и отдельные порты.

```sh
DATABASE_URL="$TEST_DATABASE_URL" JWT_SECRET="$(openssl rand -hex 32)" make run HTTP_PORT=18080 GRPC_PORT=19090
```

После Ctrl+C удалить временную БД.

```sh
docker compose --profile test rm -sfv test-db
unset TEST_DB_PASSWORD TEST_DATABASE_URL
```

## Проверка gRPC

Шлюз и корзина обращаются к заказам по [gRPC](proto/orders/v1/orders.proto). Клиент вызывает CreateOrder, ListOrders, UpdateStatus, GetOrder и GetOrderHistory. Для получения JWT без префикса Bearer есть `make token`.

```sh
make demo
TOKEN="$(make token)" go run ./cmd/grpc-client -addr 127.0.0.1:9092 -id 0
```

Последняя команда проверяет ошибку InvalidArgument при нулевом ID.

Для неверных данных возвращаю InvalidArgument, для отсутствующего заказа NotFound, для запрещённого перехода FailedPrecondition. Ошибка JWT даёт Unauthenticated, отмена и таймаут — Canceled и DeadlineExceeded, внутренняя ошибка — Internal. В локальной сети Docker gRPC работает без TLS.

[Каталог и корзина](proto/shop/v1/shop.proto) обрабатывают Products, Put, Get и Checkout. [Сервис чеков](proto/receipt/v1/receipt.proto) принимает ProcessOrder.

Повторная генерация Go-кода и Swagger на macOS нужна только при изменении контрактов.

```sh
brew install protobuf
go install google.golang.org/protobuf/cmd/protoc-gen-go@v1.36.11
go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@v1.6.1
export PATH="$(go env GOPATH)/bin:$PATH"
make proto
make docs
```

## Материалы для защиты

[Презентация с заметками](docs/presentation/защита.pptx) · [PDF](docs/presentation/защита.pdf)

[Оформленная версия](docs/presentation/сгенерированое%20оформление.pptx) · [PDF](docs/presentation/сгенерированое%20оформление.pdf)

[Три UML-диаграммы в draw.io](docs/presentation/orders.drawio)

В draw.io на отдельных вкладках находятся связи сервисов, создание заказа и переходы статусов. Для показа использовать команды и запросы из раздела «Что проверить».

## Остановка

Остановить все сервисы с сохранением заказов

```sh
make down
```
