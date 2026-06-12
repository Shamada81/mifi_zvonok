# MiFi — видеоконференции (WebRTC SFU)

Учебный проект: групповые видеозвонки (2–6 участников), комнаты по UUID, сигналинг по WebSocket, минимальный SFU на [pion/webrtc](https://github.com/pion/webrtc), Redis для учёта состава комнаты, TURN (coturn) для прохождения NAT.

## Возможности

- Вход по имени и ID комнаты (можно зайти по прямой ссылке `/room/{id}`)
- WebRTC: один `PeerConnection` на клиента, сервер сам раздает треки остальным (SFU)
- Внутрикомнатный чат через тот же WebSocket (тип `chat_message`)
- Redis: хранит список участников в каждой комнате (`mifi:room:{id}:members`)
- Docker Compose: всё в одном флаконе (бэкенд, фронт, Redis, coturn)

## Стек

| Слой        | Технологии |
|------------|------------|
| Backend    | Go, pion/webrtc, gorilla/websocket, Redis, zap, CORS |
| Frontend   | React, TypeScript, Vite, MobX |
| Инфра      | Docker Compose, coturn |

## Быстрый старт (Docker)

Из корня репозитория:

```bash
docker compose up -d --build
```

Сервисы:

| URL | Назначение |
|-----|------------|
| http://127.0.0.1:3000 | Веб-клиент |
| http://127.0.0.1:8080/health | Проверка API и Redis |
| `redis://127.0.0.1:6379` | Redis (с хоста) |
| UDP/TCP `3478`, UDP `49160–49200` | coturn |

Учётные данные TURN по умолчанию (см. `infra/coturn/turnserver.conf` и `docker-compose.yml`): пользователь `mifi`, пароль `turnpass`. Для продакшена замените на свои секреты.

Остановка:

```bash
docker compose down
```

## Локальная разработка (без Docker приложения)

1. **Redis** (можно только контейнер):

   ```bash
   docker compose up -d redis
   ```

2. **Backend:**

   ```bash
   cd backend
   REDIS_ADDR=127.0.0.1:6379 go run ./cmd/server
   ```

3. **Frontend:**

   ```bash
   cd frontend
   npm install
   npm run dev
   ```

   Vite проксирует `/ws` на `http://127.0.0.1:8080` (см. `frontend/vite.config.ts`, переменная `VITE_BACKEND_PROXY`).

Открой http://127.0.0.1:3000

## Переменные окружения

### Backend (`backend`)

| Переменная | Описание | По умолчанию |
|------------|----------|--------------|
| `HTTP_ADDR` | Адрес HTTP | `:8080` |
| `APP_ENV` | `development` / `production` | `development` |
| `REDIS_ADDR` | Адрес Redis; пусто — Redis отключён | — |
| `REDIS_PASSWORD` | Пароль Redis | — |
| `REDIS_DB` | Номер БД | `0` |
| `TURN_URL` | Список URL TURN через запятую | — |
| `TURN_USERNAME` | Логин TURN | — |
| `TURN_PASSWORD` | Пароль TURN | — |

Опционально файл `.env` в каталоге запуска (через `godotenv`).

### Frontend (`frontend`, префикс `VITE_`)

| Переменная | Описание |
|------------|----------|
| `VITE_BACKEND_PROXY` | URL бэкенда для dev-proxy (по умолчанию `http://127.0.0.1:8080`) |
| `VITE_STUN_URL` | STUN (по умолчанию Google STUN) |
| `VITE_TURN_URL` | TURN URL, несколько через запятую |
| `VITE_TURN_USERNAME` | Пользователь TURN |
| `VITE_TURN_PASSWORD` | Пароль TURN |

## Структура репозитория

```
Draft2/
├── backend/
│   ├── cmd/server/          # точка входа
│   └── internal/
│       ├── api/             # HTTP, CORS, dev-страницы
│       ├── signaling/     # WebSocket, комнаты в памяти
│       ├── sfu/             # SFU (pion)
│       ├── room/            # Redis: состав комнаты
│       ├── config/
│       └── logger/
├── frontend/
│   └── src/
│       ├── components/
│       ├── stores/
│       └── webrtc/
├── infra/coturn/            # конфиг coturn
└── docker-compose.yml
```

## Проверка работы

1. **Health:** `curl -s http://127.0.0.1:8080/health` → `status: ok`, при включённом Redis — `redis: ok`.
2. **Два клиента:** две вкладки, одна комната, **разные имена** (одинаковое имя перезаписывает сессию на сервере).
3. **Redis:** `docker exec -it <redis-container> redis-cli SMEMBERS mifi:room:<room_id>:members`
4. **TURN:** в Chrome `chrome://webrtc-internals` — при сложной сети появляются кандидаты типа `relay`; в локальной сети часто выбирается прямой `host`.

## Тесты

```bash
cd backend && go test ./...
```

```bash
cd frontend && npm run build
```

## Отладочные страницы (backend)

При запущенном сервере:

- `/dev/ws-test` — только сигналинг и чат
- `/dev/webrtc-test` — полный цикл WebRTC + SFU

## Замечания по Docker

Если `docker compose` выдаёт `permission denied` к сокету, используйте `sudo` или добавьте пользователя в группу `docker` и перелогиньтесь.

## Лицензия

Учебный проект — укажите лицензию при необходимости.
