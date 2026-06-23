# Task Service — сервис управления задачами с командной работой

REST API на Go для управления задачами в командах: ролевая модель, история изменений (аудит),
сложные SQL-запросы, кеширование, метрики и отказоустойчивость.

## Стек

- **Go 1.25**, `chi` (роутер)
- **MySQL 8** (`database/sql` + `go-sql-driver/mysql`, raw SQL)
- **Redis 7** (`go-redis/v9`) — кеш списков задач
- **Docker + Docker Compose**
- JWT (`golang-jwt/v5`), Prometheus, `gobreaker` (circuit breaker), `x/time/rate` (rate limiting)
- Тесты: `testify` + `testcontainers-go`

## Запуск

```bash
docker compose up --build
```

Сервис поднимется на `http://localhost:8080`, MySQL — `3306`, Redis — `6379`.
Миграции применяются автоматически при старте.

Локально (нужны запущенные MySQL и Redis):

```bash
make run
```

## Конфигурация

`config.yaml` + переопределение через ENV (см. `.env.example`). Путь к конфигу — `CONFIG_PATH`.

## API

Все защищённые эндпоинты требуют заголовок `Authorization: Bearer <JWT>`.

### Аутентификация
| Метод | Путь | Описание |
|---|---|---|
| POST | `/api/v1/register` | Регистрация |
| POST | `/api/v1/login` | Аутентификация (возвращает JWT) |

### Команды
| Метод | Путь | Описание |
|---|---|---|
| POST | `/api/v1/teams` | Создать команду (создатель — owner) |
| GET | `/api/v1/teams` | Команды пользователя |
| POST | `/api/v1/teams/{id}/invite` | Пригласить (только owner/admin) |

### Задачи
| Метод | Путь | Описание |
|---|---|---|
| POST | `/api/v1/tasks` | Создать задачу (только член команды) |
| GET | `/api/v1/tasks?team_id=1&status=todo&assignee_id=5&limit=20&offset=0` | Фильтрация + пагинация |
| PUT | `/api/v1/tasks/{id}` | Обновить (проверка прав) |
| GET | `/api/v1/tasks/{id}/history` | История изменений |

### Аналитика
| Метод | Путь | Запрос |
|---|---|---|
| GET | `/api/v1/analytics/team-stats` | JOIN 3 таблиц + агрегация: участники + done за 7 дней |
| GET | `/api/v1/analytics/top-creators` | Оконная функция `ROW_NUMBER()`: топ-3 создателя задач в команде за месяц |
| GET | `/api/v1/analytics/integrity-violations` | Задачи, где assignee не член команды |

### Служебные
| Метод | Путь | Описание |
|---|---|---|
| GET | `/health` | Health-check |
| GET | `/metrics` | Prometheus-метрики |

## Архитектура

Слоистая структура: `handler` (HTTP) → `service` (бизнес-логика) → `repository` (raw SQL).
Кеш (Redis), метрики (Prometheus), circuit breaker и rate limiting вынесены в отдельные пакеты.

- `cmd/api` — точка входа, сборка зависимостей, graceful shutdown
- `internal/config` — конфигурация (YAML + ENV)
- `internal/domain` — модели и доменные ошибки
- `internal/db` — подключение к MySQL (пул) и Redis, миграции
- `internal/repository` — доступ к данным, включая аналитические запросы
- `internal/service` — бизнес-логика, JWT, email с circuit breaker
- `internal/handler` — HTTP-обработчики и роутер
- `internal/middleware` — JWT, rate limiting, метрики, логирование
- `internal/cache` — кеширование списков задач в Redis

## Тесты

```bash
make test-unit          # бизнес-логика (без внешних зависимостей)
make test-integration   # MySQL через testcontainers (нужен Docker)
make cover              # покрытие критических методов
```

## Пример сценария (curl)

```bash
# регистрация и логин
curl -s -XPOST localhost:8080/api/v1/register -d '{"email":"a@b.com","password":"secret123","name":"Alice"}'
TOKEN=$(curl -s -XPOST localhost:8080/api/v1/login -d '{"email":"a@b.com","password":"secret123"}' | jq -r .token)

# команда
curl -s -XPOST localhost:8080/api/v1/teams -H "Authorization: Bearer $TOKEN" -d '{"name":"Dev"}'

# задача
curl -s -XPOST localhost:8080/api/v1/tasks -H "Authorization: Bearer $TOKEN" -d '{"team_id":1,"title":"First task"}'
```
