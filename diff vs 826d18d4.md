# Обзор изменений (коммиты `554d7a5`..`ba242b6`)

## 1. Инфраструктура и Kafka (`docker-compose.yaml`, `shared`, `proto`)
- **Kafka (KRaft) и Kafka UI**:
    - в `docker-compose.yaml` добавлены `kafka` (`apache/kafka:4.4.0`, без ZooKeeper, два listener'а: `kafka:29092` для Docker-сети и `localhost:9092` для хоста, volume `kafka_data` на `/var/lib/kafka/data`, healthcheck через `kafka-broker-api-versions.sh`) и `kafka-ui` (`kafbat/kafka-ui:latest`, порт `8080`);
    - в `spot-service` и `order-service` добавлены `KAFKA_BROKERS` и зависимость от healthy Kafka.
- **`shared/events/market.go`**: общий контракт события `MarketDeactivatedEvent` (`market.deleted` / `market.disabled`) и имена топиков `spot.market.events` / `spot.market.events.dlq`.
- **`shared/kafka/kafka.go`**: фабрики `NewProducer` / `NewConsumer` на `twmb/franz-go` (ручной коммит оффсетов, `AtStart`, автосоздание топиков) и хелперы прокидывания OTel `traceparent` через заголовки сообщений (`InjectTraceHeaders`, `ExtractTraceContext`, `MapToHeaders`).
- **Redis-конфиг и отказоустойчивость (`shared/config`, `shared/redis`)**:
    - добавлены `PoolSize` (`25`) и `MinIdleConns` (`5`) во все сервисы;
    - из `shareredis.NewClient` убран `client.Close()` при неудачном стартовом `Ping`, чтобы `go-redis` мог переподключиться при восстановлении Redis.
- **Перенос `idempotency_key` из metadata в `.proto`**: добавлено поле `idempotency_key` (`uuid = true`) в `RegisterRequest`, `CreateOrderRequest`, `CancelOrderRequest`, `CreateMarketRequest`; хендлеры читают его напрямую из request.

---

## 2. Логирование и OpenTelemetry-трейсинг (`shared`)
- **`shared/logger/zap.go`**: `zap.AddCaller()` заменён на `zap.AddStacktrace(zapcore.ErrorLevel)` — стектрейс снимается только для `Error` и паник, без оверхеда на `Debug`/`Info`/`Warn`.
- **`shared/interceptors/logger.go`**:
    - добавлен маркер `error_kind` (`client` / `rate_limit` / `server`);
    - клиентские ошибки (включая `Canceled`) и `ResourceExhausted` пишутся в `Debug`;
    - серверные ошибки переведены с `Warn` на **`Error`** (под алертинг).
- **`shared/zaperror/reporter.go`**: в сообщения добавляются `trace_id` и `span_id` из `ctx` для связки логов с трейсами в Loki/Tempo.
- **`shared/db/uow.go`**: добавлен ручной спан `uow.Do`, запись ошибок/паник и `context.WithoutCancel(ctx)` при откате после паники (сохраняет `trace_id`).
- **`shared/interceptors/rate_limiter.go`, `rate_limiter_category.go`**: добавлены атрибуты спана (`ratelimit.degraded`, `ratelimit.exceeded`, `ratelimit.count`, `ratelimit.limit`, `ratelimit.admin_skip`, `ratelimit.category`, `ratelimit.scope`).

---

## 3. `spot-service` (Transactional Outbox → Kafka)
- **Миграция `00003_create_outbox.sql`**: таблица `outbox_events` (`pending` / `sent` / `failed`, `attempts`, `last_error`, `next_retry_at`, `headers` с `traceparent`) и частичный индекс по `pending`.
- **Адаптеры и воркер**:
    - `postgres/outbox_repo.go`: выборка пачки через `SELECT ... FOR UPDATE SKIP LOCKED`, `Save`, `MarkSent`, `MarkFailed`;
    - `kafka/publisher.go`: синхронная публикация через `ProduceSync`;
    - `application/outbox_relay.go` и `app/outbox_worker.go`: фоновая отправка с экспоненциальным backoff, переходом в `failed` после `OUTBOX_MAX_ATTEMPTS` и продолжением исходного трейса (`outbox.publish`).
- **Use-case'ы**:
    - `DeleteMarket` публикует `market.deleted` в `outbox_events`;
    - `UpdateMarketDetails` публикует `market.disabled` только при переходе `enabled: true -> false`.
- **Трейсинг**: атрибуты в `CreateMarket` (`idempotency.hit`, `market.id`), `cached.MarketRepo` (`market_cache.hit`, `market_cache.locked`, `market_cache.lock_error`) и `UnaryAuth` (`auth.rv_fail_open`, `auth.rv_outdated`).
- **Тесты**: обновлены `delete_market_test.go`, `update_market_details_test.go` (`TestUpdateMarketDetails_DisableEmitsOutbox`), `e2e`, добавлен `outbox_relay_test.go` (успешная отправка, ретрай и `failed`).

---

## 4. `order-service` (Kafka → Inbox + DLQ)
- **Миграция `00002_create_inbox.sql`**: таблица `inbox_events` (`event_id UUID PRIMARY KEY`, `event_type`, `processed_at`).
- **Слой ядра и БД**:
    - добавлен порт `inbound.MarketEventHandler` и use-case `HandleMarketDeactivatedUseCase` (в одной транзакции `uow.Do`: `TryInsert` в `inbox_events` + `CancelByMarketID`);
    - в `module.go` возвращены `db.ErrorReporter` и `db.NewUoW`.
- **Kafka Consumer (`adapters/inbound/kafka/market_consumer.go`)**:
    - читает `spot.market.events` с ручным коммитом оффсета и логированием через `zap` (`Warn` на ретраи, `Error` на `fetch`/DLQ/commit с `trace_id`/`span_id`);
    - восстанавливает `traceparent` (`kafka.consume.market_events`);
    - poison pill (битый JSON / невалидные UUID / неизвестный `event_type`) отправляет сразу в `spot.market.events.dlq`;
    - ошибки обработки ретраит `KAFKA_MAX_RETRIES` раз с экспоненциальным backoff, затем отправляет в DLQ с заголовками `x-error`, `x-original-topic`, `x-retry-count`, `x-failed-at`.
- **Трейсинг**: спан `CreateOrderUseCase.CreateOrder`, атрибуты в `CancelOrder` и `UnaryAuth`.
- **Тесты**: добавлен `handle_market_deactivated_test.go` (отмена только `CREATED`-ордеров и идемпотентность по дубликату в Inbox), обновлены `order_handler_test.go`, `create_order_test.go`, `order_repo_test.go`, `e2e`.

---

## 5. `user-service`
- **Фикс `GetUserRoles`**: убран лишний `CallerID` из `dto.GetUserRolesInput` и `auth.UserIDFromContext` из хендлера внутреннего метода.
- **Фикс жизненного цикла `RunSessionCleaner`**: заменён отменяемый `ctx` из `OnStart` на собственный `context.WithCancel(context.Background())` с `OnStop` и `wg.Wait()`.
- **Трейсинг**: добавлены ручные спаны и атрибуты в `Register`, `Login`, `ChangePassword`, `AdminResetPassword` (включая отдельные спаны `bcrypt.Hash` / `bcrypt.Compare`), `CleanupSessions.Run`, `AddRole`, `RemoveRole`, `cached.UserRepo` и `UnaryAuth`.
- **Конфиги и тесты**: обновлены `.env.example` (пул Redis) и `e2e_test.go` под `idempotency_key` в proto.

---

## 6. На что обратить внимание при ревью
1. **Сквозная трассировка через Kafka**: `InjectTraceHeaders` при записи в `outbox_events` → `ExtractTraceContext` в `OutboxRelay` → `ExtractTraceContext` в `MarketConsumer` (один непрерывный трейс в Tempo).
2. **Семантика доставки**: `Outbox (FOR UPDATE SKIP LOCKED)` + `at-least-once` (ручной коммит оффсетов) + `Inbox (event_id PK)` + `DLQ` (poison pill и исчерпание ретраев).
3. **Разделение уровней логов** (`Debug` / `Error`) и `AddStacktrace(ErrorLevel)` под алертинг в Loki/Grafana.
4. **Правки по тестам и конфигам**: все unit- и e2e-тесты обновлены под новые конструкторы, `shared/types` и `idempotency_key` в `.proto`.