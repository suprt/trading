# Trading

Микросервисная биржевая система на Go.

## Сервисы

- [`user-service`](./user-service/README.md) — аутентификация, пользователи, роли
- [`spot-service`](./spot-service/README.md) — рынки
- [`order-service`](./order-service/README.md) — заказы
- `client` — консольный клиент (в планах)

## Общая инфраструктура

- **Postgres** — 3 инстанса (по одному на сервис)
- **Redis** — rate limiting, кэш
- **Grafana, Tempo, Loki, OTel Collector, Alloy** — мониторинг, трейсинг и логирование
- Prometheus (в планах)

### Мониторинг и трейсинг

Grafana расположена по адресу `localhost:3000`. На данный момент дэшборды отсутствуют, просмотр трейсов и логов доступен через **Explore**.

- **Tracing**: настроен сквозной трейсинг между сервисами и БД (Postgres, Redis) через OpenTelemetry и Tempo.
- **Logging**: логи собираются через Grafana Alloy и отправляются в Loki. Настроена взаимная связка: из логов можно перейти в трейс по `trace_id`, и наоборот.

## Быстрый старт

```bash
cp .env.example .env
docker compose up -d --build
docker compose logs -f <service-name>