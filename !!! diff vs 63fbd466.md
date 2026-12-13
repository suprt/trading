# Обзор изменений

## 1. Логирование и связка логов с трейсами (Loki + Alloy + Tempo)
- **`docker-compose.yaml`**: добавлены сервисы `loki` (`grafana/loki:3.2.0`, порт `3100`, том `loki_data`) и `alloy` (`grafana/alloy:v1.5.0`, порт `12345`, сбор логов из Docker-сокета).
- **`infra/loki/loki-config.yaml`**: базовая конфигурация Loki (TSDB, schema v13, локальное файловое хранилище).
- **`infra/alloy/config.alloy`**: автодискавери контейнеров `/trading-(.*)`, простановка лейбла `service` и отправка логов в Loki.
- **Двусторонняя связка логов и трейсов в Grafana**:
  - `infra/grafana/provisioning/datasources/loki.yaml`: `derivedFields` по `"trace_id":"(\w+)"` для перехода из лога в трейс в Tempo.
  - `infra/grafana/provisioning/datasources/tempo.yaml`: `tracesToLogsV2` (`filterByTraceID: true`, маппинг `service.name` → `service`) для перехода из трейса в логи в Loki.
- **`.env.example` во всех сервисах (`user`, `order`, `spot`)**: `LOG_FORMAT` переключён на `json` (для корректного парсинга полей и `trace_id`).
- **`README.md`**: обновлено описание инфраструктуры, мониторинга и связки Tracing ↔ Logging.

---

## 2. `shared` и `proto`
- **Value-типы `shared/types` (`money.go`, `decimal.go`)**: добавлены доменные обёртки `Money` и `Decimal` с маппингом в `google.type.Money` / `google.type.Decimal` и JSON-сериализацией (`MarshalJSON` / `UnmarshalJSON`), чтобы изолировать `domain` и `dto` от proto-типов и корректно кэшировать `Order` в Redis.
- **`shared/redis/redis.go`**: добавлен единый генератор ключа `RoleVersionKey(userID)` (`user:rv:<id>`).
- **`shared/config/load.go`**: при ошибке `env.Parse` возвращается `nil, err` вместо частично заполненного `&cfg`.
- **`proto/user/v1/user.proto`**: `RegisterResponse` расширен полями `access_token`, `refresh_token`, `access_expires_in`.
- **Чистка**: убраны закрытые `TODO` в `order.proto`, `spot.proto`, `user.proto`, `shared/idgen/uuid_gen.go` и `shared/redis/redis.go`.

---

## 3. `user-service`
- **Архитектура и рефакторинг**:
  - Интерфейс `Cleaner` вынесен в `outbound.Cleaner` (`ports.go`, `session_cleaner.go`, `module.go`).
  - В `register.go` функция `hashRegisterInput` переведена с `fmt.Fprintf` на прямую запись в `sha256` (`h.Write` + `strconv.Itoa`).
- **Конфиги, миграции и документация**:
  - `.env.example`: исправлен `TRACING_SERVICE_NAME=user-service` (было `spot-service`), включён `LOG_FORMAT=json`.
  - `config.go`: исправлен env-тег `IDEMPOTENCY_TTL` (был в смешанном регистре `Idempotency_TTL`).
  - `migrations/00001_create_users.sql`: убраны инлайновые `UNIQUE` у `email` и `username` (используются именованные ограничения ниже по миграции).
  - `README.md`: обновлён под выдачу токенов при `Register` и единый метод `UpdateProfile`.

---

## 4. `order-service`
- **Проверка `rv` через порт `outbound.RVStore`**:
  - Добавлен `rediscache.RVStore` (`adapters/outbound/rediscache/rv_store.go`); `UnaryAuth` переведён с прямого `*redis.Client` на интерфейс `RVStore` (`fail-open` с таймаутом `TIMEOUT_REDIS_RV_CHECK`).
  - `TokenIssuer.ParseAccess` (`jwt/parser.go`) обновлён и возвращает `rv` (`int64`).
- **Удалён клиент к `user-service` (`adapters/outbound/userclient`, `module.go`)**: убраны gRPC-клиент `UserServiceClient`, `outbound.UserClient`, неиспользуемый `UserClient` из `CreateOrderUseCase` и неиспользуемый `db.NewUoW`.
- **Переход на `shared/types`**: `domain.Order`, `dto.CreateOrderInput`, `order_handler.go`, `mapper.go`, `create_order.go` и `order_repo.go` переведены на `sharedtypes.Money` и `sharedtypes.Decimal`.
- **Конфиги и документация**: обновлены `.env.example` (`TIMEOUT_REDIS_RV_CHECK`, `IDEMPOTENCY_TTL`, `LOG_FORMAT=json`) и `README.md`.

---

## 5. `spot-service`
- **Проверка `rv` через порт `outbound.RVStore`**:
  - Добавлен `rediscache.RVStore`; `UnaryAuth` переведён на интерфейс `RVStore` (`fail-open` с таймаутом `TIMEOUT_REDIS_RV_CHECK`).
- **Удалён клиент к `user-service` (`adapters/outbound/userclient`, `module.go`, `test/e2e/setup_test.go`)**: убраны gRPC-клиент к `user-service` и `fakeUserClient` в e2e; в конфиг тестового окружения добавлены `Timeouts`.
- **Фильтрация и пагинация в БД (`postgres/market_repo.go`, `cached/market_repo.go`, `view_markets.go`, `list_all_markets.go`)**:
  - `MarketRepository.List` фильтрует активные рынки по ролям прямо в SQL (`enabled = true AND deleted_at IS NULL` + пересечение `required_roles`), чтобы курсорная пагинация не возвращала неполные страницы;
  - добавлен `ListAll` для админского списка с динамическими фильтрами `includeDeleted` / `includeDisabled`;
  - убрано кэширование списка (`GetList` / `SetList` / `InvalidateList`) из `cached.MarketRepo` и `MarketCache`;
  - добавлены тесты пагинации на уровнях repo, use-case и e2e (`TestMarketRepo_List_Pagination`, `TestViewMarkets_Pagination`, `TestE2E_ViewMarkets_Pagination`).
- **Гранулярная блокировка кэша (`MarketCache`)**: лок в Redis переведён с глобального `"markets:lock"` на пер-маркетный `markets:<id>:lock`.
- **Миграция `00002_fix_market_name_unique.sql` и фикс `CreateMarket`**:
  - уникальность имени маркета заменена на partial unique index `markets_name_unique_active` (`WHERE deleted_at IS NULL`) для пересоздания рынка после soft-delete (тест `TestMarketRepo_CreateAfterSoftDelete`);
  - в `CreateMarketUseCase` исправлена передача `Enabled: in.Enabled`.
- **Конфиги и документация**: обновлены `.env.example` и `README.md`.

---

## 6. На что обратить внимание при ревью
1. **Observability**: сбор JSON-логов из Docker через Alloy в Loki и корреляция с Tempo по `trace_id`.
2. **Изоляция слоёв**: auth-интерсепторы в `order-service` и `spot-service` работают через порт `RVStore`; доменный слой `order-service` использует `shared/types` вместо proto-типов.
3. **Отказ от межсервисных вызовов за ролями**: оба сервиса отвязаны от gRPC-вызовов `user-service` (роли из JWT + проверка `rv` через Redis по схеме `fail-open`).
4. **Пагинация, фильтрация и partial unique index** в `spot-service` (покрыто repo-, unit- и e2e-тестами).