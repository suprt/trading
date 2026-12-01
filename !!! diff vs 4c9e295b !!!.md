# Обзор изменений (с базового коммита `4c9e295b` по `9a5dd0a`)

(Данный текст сгенерирован ИИ на основе diff и может содержать ошибки, предоставлен только для общей справочной информации)

## 1. Общая архитектура и инфраструктура
- **Удалён `shared/bootstrap`**: запуск `user-service`, `order-service` и `spot-service` переведён на явную сборку через `fx.New` и `shared/grpcServer`.
- **Общие proto-контракты (`proto/common/v1`, `buf.yaml`)**:
  - `Role` вынесен в `proto/common/v1/common.proto` и переиспользуется во всех сервисах (обновлены мапперы, клиенты и тесты).
  - Подключена зависимость `buf.build/googleapis/googleapis` для `google.type.Money` и `google.type.Decimal`.
- **Общий ключ версии ролей в Redis**: в `shared/redis` добавлен `RoleVersionKey(userID)` (`user:rv:<id>`).
- **Удалён `UnaryAdmin` во всех сервисах**: извлечение `CallerID` и `CallerRoles` из `context` перенесено в gRPC-хендлеры; use-case'ы принимают их явно через DTO (убрана секция `admin.methods` из конфигов).

---

## 2. `user-service`

### Авторизация, роли и `RolesVersion` (`rv`)
- **Контекст и `UnaryAuth`**:
  - `auth.WithRoles` / `auth.RolesFromContext` (безопасное приведение типа без паники, при отсутствии возвращает `nil`).
  - `UnaryAuth` проверяет `rv` в Redis (`RolesVersionStore`) с таймаутом `TIMEOUT_REDIS_RV_CHECK` (`500ms`):
    - `rv_jwt < rv_redis` → `Unauthenticated("roles outdated")` (клиент перевыпускает токен и повторяет запрос);
    - ключ актуален или отсутствует в Redis → роли из JWT кладутся в `context`;
    - Redis недоступен → ошибка репортится, запрос **не блокируется**, роли в `context` не кладутся (деградация в БД).
- **Проверка прав в use-case'ах (`application/auth_helper.go`)**:
  - `checkAdmin`: при `len(CallerRoles) > 0` проверяет `RoleAdmin` без обращения в БД; при пустом слайсе (сбой Redis) идёт в `UserRepository.GetByID`.
  - В `AddRole` и `RemoveRole` после успешного `uow.Do` обновляется `rv` в Redis (`RolesVersionStore.Set`).
- **Защита `Login` от timing-атак**: при ненайденном пользователе выполняется фиктивное сравнение `hasher.Compare(dummyHash, ...)`.

### Регистрация и идемпотентность
- `Register` (`user.proto`, handler, use-case):
  - в рамках одной транзакции (`uow.Do`) создаёт пользователя, credentials и refresh-сессию, возвращая `user_id`, `access_token`, `refresh_token` и `access_expires_in`;
  - обновлён `IdempotencyStore` (добавлен `scope` → ключи `idem:register:<key>`);
  - выделен `IDEMPOTENCY_REGISTER_TTL` (`10m`), ограниченный сверху `AccessTTL`;
  - в `IdempotencyRecord` сохраняется SHA-256 `RequestHash` входных данных — при конфликте payload с тем же ключом возвращается `ErrIdempotencyConflict` (`codes.InvalidArgument`).

### Кэш пользователей
- В `UserCache` и `cached.UserRepo` добавлено кэширование `GetByEmail`, индекс связанных ключей (`user:<id>:keys`) и их очистка при `UpdateProfile` (`DeleteAllUsersKeys`).
- Исправлена потенциальная nil-pointer паника в `cached.UserRepo.GetByEmail` при логировании ошибки кэша.

---

## 3. `order-service`
- **Проверка `rv` и роли из JWT**:
  - `TokenIssuer.ParseAccess` (`jwt/parser.go`) обновлён и возвращает `([]domain.Role, int64)` включая `rv`; `auth_info.go` переведён на `auth.RolesFromContext`.
  - `UnaryAuth` проверяет `rv` в Redis по модели **fail-open** с таймаутом `TIMEOUT_REDIS_RV_CHECK`: при `rv < redisRV` возвращает `Unauthenticated("roles outdated")`, при `redis.Nil` или сбое Redis доверяет токену.
  - Из `CreateOrderUseCase` убрана лишняя зависимость от `UserClient`.
- **Идемпотентность**: добавлены `rediscache.IdempotencyStore`, `IDEMPOTENCY_TTL` и поддержка `idempotency-key` для `CreateOrder` (`create_order`) и `CancelOrder` (`cancel_order`).
- **Денежные типы и валидация (`order.proto`, миграция `00001_create_orders.sql`, `order_repo.go`)**:
  - `price` переведён на `google.type.Money` (`price_units`, `price_nanos`, `price_currency`), `quantity` — на `google.type.Decimal` (`TEXT`);
  - валидация `quantity > 0` и `price > 0` для `LIMIT`-ордеров вынесена в CEL-правила `protovalidate` в `order.proto`.

---

## 4. `spot-service`
- **Проверка `rv` и роли из JWT**: `UnaryAuth` проверяет `rv` в Redis по модели **fail-open** с таймаутом `TIMEOUT_REDIS_RV_CHECK` и кладёт роли из токена в `context`.
- **Идемпотентность**: добавлены `rediscache.IdempotencyStore`, `IDEMPOTENCY_TTL` и поддержка `idempotency-key` для `CreateMarket` (`create_market`).
- **Пагинация и валидация (`spot.proto`, `cursor.go`, `market_repo.go`)**:
  - добавлена курсорная пагинация (`page_size`, `page_token`, `next_page_token`) в `ViewMarkets` и `ListAllMarkets`;
  - убрано кэширование `List` из `cached.MarketRepo` и `MarketCache` (по аналогии с `user-service` — из-за курсорной пагинации);
  - добавлена валидация формата имени маркета (`^[A-Z0-9]{2,10}/[A-Z0-9]{2,10}$`) в `CreateMarketRequest` и `UpdateMarketDetailsRequest`.

---

## 5. На что обратить внимание при ревью
1. **Деградация vs Fail-open**: `user-service` при сбое Redis деградирует в БД через `checkAdmin`, тогда как `order-service` и `spot-service` работают `fail-open` по токену; устаревший `rv` отбивается везде с `Unauthenticated("roles outdated")`.
2. **Порядок записи `rv`**: в `AddRole` / `RemoveRole` запись в Redis выполняется только после успешного коммита `uow.Do`.
3. **Идемпотентность `Register`**: проверка `RequestHash` на подмену payload и ограничение TTL кэша временем жизни access-токена.
4. **Контракты и тесты**: миграция БД `orders`, CEL/regex-валидации в proto, курсорная пагинация и обновлённые unit- и e2e-тесты во всех трёх сервисах.