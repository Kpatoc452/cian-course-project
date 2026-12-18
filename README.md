# Аренда квартир

Арендодатель публикует объявления, арендатор подаёт заявку на выбранные даты. При принятии заявки система создаёт договор и график начислений, учитывает платежи и задолженность. После завершения аренды арендатор может оставить отзыв. [ER-диаграмма](docs/er.md) · [Файл draw.io](docs/er.drawio)

Монолит на Go 1.27.5. Внешний интерфейс — REST API с JSON. PostgreSQL 17 запускается через Compose. Сервер регистрирует уже полученные платежи. Денежные переводы и электронное подписание договоров в приложение не входят.

## Запуск через Docker Compose

Из корня проекта запустите PostgreSQL 17 и API. В примерах используются Docker с Compose и GNU Make. В Windows команда GNU Make может называться `mingw32-make`. В Linux используйте `make`.

```powershell
# Windows PowerShell. Если docker.exe отсутствует в PATH
$env:Path = "$HOME\AppData\Local\Programs\DockerDesktop\resources\bin;$env:Path"
mingw32-make init
mingw32-make up
mingw32-make ps
Invoke-RestMethod http://127.0.0.1:8080/healthz
```

```bash
# Linux
make init
make up
make ps
curl -fsS http://127.0.0.1:8080/healthz
```

`init` создаёт локальный `.env` с отдельными паролями владельца PostgreSQL, роли приложения и первого администратора, если файла ещё нет. Можно вручную скопировать [.env.example](.env.example) в `.env` и заполнить три пароля. При подключении существующего тома укажите действующий пароль роли `cian`. Если `POSTGRES_PASSWORD` уже задан в окружении, `init` использует его при создании файла. В старый `.env` цель `init` дописывает только отсутствующий параметр `APP_DB_PASSWORD`. Не публикуйте его содержимое.

Цели `up` и `deploy` вызывают `init`, собирают образ API и ждут готовности сервисов. Без Make после заполнения `.env` выполните `docker compose up --build --detach --wait`. [Dockerfile](Dockerfile) собирает приложение в Go 1.27.5 и запускает его в Alpine от непривилегированного пользователя. По [конфигурации Compose](compose.yaml) одноразовый сервис `migrate` применяет миграции и настраивает [права роли](internal/provision/role.sql) после готовности PostgreSQL. API запускается после успешного завершения `migrate`. Порты опубликованы только на `127.0.0.1`.

| Цель [Makefile](Makefile) | Действие |
|---|---|
| `build` | Собрать образ API |
| `db` | Запустить только PostgreSQL и дождаться его готовности |
| `ps`, `logs` | Показать состояние сервисов или следить за журналами |
| `stop`, `down` | Остановить сервисы или удалить контейнеры и сеть с сохранением тома `pgdata` |
| `test` | Запустить на хосте `go test -count=1 ./...` с текущими переменными окружения |
| `bench` | Запустить PostgreSQL и сравнить выполнение SQL до и после миграции 004 во временной БД |
| `bench-gist` | Сравнить два условия пересечения дат в Q8 на одной схеме с GiST. [Планы](bench/gist/plans.html) |

## Вход в API

При первом запуске используйте `ADMIN_EMAIL` и `ADMIN_PASSWORD` из настроек. При последующем запуске пароль существующего администратора сохраняется. В PowerShell укажите пароль по запросу.

```powershell
$api = 'http://127.0.0.1:8080/api/v1'
$cred = Get-Credential -UserName 'admin@example.com' -Message 'Вход в API'
$json = @{email=$cred.UserName; password=$cred.GetNetworkCredential().Password} | ConvertTo-Json
$session = Invoke-RestMethod "$api/login" -Method Post -ContentType 'application/json; charset=utf-8' -Body $json
$headers = @{ Authorization = "Bearer $($session.token)" }
Invoke-RestMethod "$api/users" -Headers $headers
```

[Справочник REST API](api/openapi.yaml) описывает операции аренды. В Swagger UI арендодатель может выполнить восемь отчётов через `GET /api/v1/analytics/{name}`. Для обновления данных о выручке администратор вызывает `POST /api/v1/analytics/refresh`.

## Swagger UI

После запуска откройте [Swagger UI](http://127.0.0.1:8081/). Интерфейс загружает [OpenAPI 3.0](api/openapi.yaml) и отправляет запросы в API этого же проекта через Nginx. Запросы меняют данные в запущенной базе.

1. В разделе «Сессии» откройте `POST /api/v1/login` и нажмите **Try it out**. Для первого входа укажите `admin@example.com` (или свой `ADMIN_EMAIL`) и пароль `ADMIN_PASSWORD` из локального `.env`. Нажмите **Execute**.
2. Скопируйте значение `token` без кавычек, нажмите **Authorize**, вставьте токен без слова `Bearer` и подтвердите. Проверьте доступ через `GET /api/v1/users`.
3. Через `POST /api/v1/users` создайте пользователей с ролями `LANDLORD` и `TENANT`. Для смены роли выполните вход под нужным пользователем и замените токен в **Authorize**.
4. Арендодатель создаёт квартиру и публикует объявление. Арендатор подаёт заявку. После её принятия арендодатель регистрирует платёж с заголовком `Idempotency-Key`. Используйте новый ключ для каждого нового платежа и сохраняйте его при повторной отправке.

После изменения спецификации обновите страницу. При изменении порта `SWAGGER_PORT` в `.env` выполните `docker compose up -d swagger` и откройте новый порт.

## Настройки

| Переменная | Назначение |
|---|---|
| `SWAGGER_PORT` | Порт Swagger UI на хосте, по умолчанию 8081 |
| `API_PORT`, `DB_PORT` | Порты Compose на хосте, по умолчанию 8080 и 55432 |
| `POSTGRES_PASSWORD` | Пароль владельца `cian` для PostgreSQL и мигратора |
| `APP_DB_PASSWORD` | Пароль `cian_app` должен отличаться от `POSTGRES_PASSWORD`. Мигратор устанавливает его при развёртывании. В API передаётся как `PGPASSWORD` |
| `ADMIN_EMAIL` | По умолчанию `admin@example.com` |
| `ADMIN_PASSWORD` | Обязателен при создании первого администратора, 8–72 байта UTF-8 |
| `HTTP_ADDR` | По умолчанию `127.0.0.1:8080` на хосте и `0.0.0.0:8080` в контейнере |
| `DATABASE_URL` | При локальном запуске `postgres://cian_app@127.0.0.1:55432/cian?sslmode=disable` для API, для `api migrate` пользователь `cian`. Внутри Compose API подключается к `db:5432` |
| `PGPASSWORD` | Пароль для pgx, когда URL не содержит пароль |

Для запуска API на хосте с Go 1.27.5 остановите контейнер API командой `docker compose stop api`, если он уже занимает нужный порт. Запустите БД через `mingw32-make db` или `make db`. Следующий пример PowerShell рассчитан на автоматически созданный `.env` и стандартные порты. Процесс Go получает настройки из окружения.

```powershell
$settings = ConvertFrom-StringData (Get-Content -Raw .env)
Remove-Item Env:DATABASE_URL -ErrorAction SilentlyContinue
$env:PGPASSWORD = $settings.POSTGRES_PASSWORD
$env:APP_DB_PASSWORD = $settings.APP_DB_PASSWORD
go run ./cmd/api migrate
if ($LASTEXITCODE) { throw "Миграция завершилась ошибкой" }
$env:PGPASSWORD = $settings.APP_DB_PASSWORD
$env:ADMIN_PASSWORD = $settings.ADMIN_PASSWORD
if ($settings.ADMIN_EMAIL) { $env:ADMIN_EMAIL = $settings.ADMIN_EMAIL }
go run ./cmd/api
```

Для сборки и запуска в Windows доступны `go build -o cian.exe ./cmd/api` и `.\cian.exe`. Если вы изменили порты, скорректируйте адрес API в примерах и `DATABASE_URL` локального процесса. Изменение `POSTGRES_PASSWORD` в `.env` не меняет пароль владельца в существующей базе. Настройки рассчитаны на локальную разработку. Перед публикацией настройте TLS, хранение секретов, ограничение частоты запросов, резервные копии.

## Структура

- [cmd/api](cmd/api/main.go) собирает зависимости, настраивает сервер и корректное завершение. В режиме `migrate` применяет миграции и вызывает [internal/provision](internal/provision/role.go) для настройки роли.
- [cmd/bench](cmd/bench) запускает эксперимент с индексами PostgreSQL. Команда использует [основной модуль Go](go.mod), отдельный модуль не нужен.
- [internal/entity](internal/entity) содержит сущности, их поведение и предметные ограничения. Пакет независим от HTTP и PostgreSQL.
- [internal/core](internal/core) координирует операции аренды, рассчитывает графики и отчёты, определяет интерфейсы хранилища и транзакций.
- [internal/auth](internal/auth) отвечает за учётные записи, bcrypt и сессии. Сервер хранит SHA-256 токена.
- [internal/httpapi](internal/httpapi/router.go) обрабатывает запросы, [проверяет сессии](internal/httpapi/middleware.go) и [преобразует ошибки в статусы HTTP](internal/httpapi/response.go).
- [internal/postgres](internal/postgres) реализует интерфейсы хранения с помощью pgx. [Миграции](migrations) встроены в бинарный файл.
- [e2e](e2e) проверяет приложение по HTTP через отдельный процесс API.

### Индивидуальный вклад участников

| Участник | Основные задачи и модули |
|---|---|
| Ефименко Михаил | Архитектура API, [миграции](migrations) и Docker Compose. [Начисления и платежи](internal/core/payments.go). |
| Стрекаловский Глеб | [Авторизация](internal/auth), администрирование, аудит и роли БД. [Восемь отчётов](internal/core/analytics.go), финансовая аналитика, [оптимизация SQL](cmd/bench) и [импорт данных](cmd/data). |
| Игнатьев Артем | [Каталог](internal/core/catalog.go), поиск и заявки. [Договоры](internal/core/contracts.go), защита от двойного бронирования и отзывы. |

### Работа с сущностями

При подаче заявки сервис проверяет доступность квартиры и вызывает [`Listing.NewApplication`](internal/entity/rental.go). Метод переносит в заявку текущий тариф объявления. При принятии заявки `Application.CanAccept` проверяет статус и дату начала, а сервис создаёт договор и начисления в одной транзакции. Для отмены и завершения договора служат `Contract.CanCancel` и `Contract.CanComplete`. Они получают текущую дату и отчёт именно по этому договору.

Правила распределены по файлам пакета `entity`. [Роли и участники](internal/entity/account.go) определяют доступ к данным сторон. [Каталог](internal/entity/catalog.go) задаёт ограничения на параметры квартиры, тарифы и переходы между статусами объявлений. [Расчёты](internal/entity/finance.go) содержат типы начисления и платежа, а также проверки реквизитов и совпадения платежей. Итоги по договору хранит [Report](internal/entity/report.go).

Технические ограничения находятся в пакетах, которые их применяют. Например, размер страницы задан в [core](internal/core/service.go), лимит тела запроса — в [httpapi](internal/httpapi/middleware.go), тайм-ауты сервера — в [cmd/api](cmd/api/main.go).

## Демонстрация аренды

Для [загрузки демоданных](cmd/data/seed.sql) на отдельном стенде с Go задайте `DATABASE_URL` для базы после миграций, `PGPASSWORD` для подключения и `DEMO_PASSWORD` для тестовых пользователей (8–72 байта). Выполните `go run ./cmd/data seed` один раз. Для пакетного импорта квартир доступна команда `go run ./cmd/data import cmd/data/apartments.csv`. Для проверки аналитики используйте владельца `owner-1@example.test` и интервал с 1 января 2026 года до 1 января 2027 года.

1. Создайте квартиру и объявление, опубликуйте его. Арендатор может выбрать предложение через `GET /api/v1/listings?rental_type=SHORT_TERM&sort=rate_asc` и подать заявку на будущие даты.
2. Примите заявку от имени владельца. Сверьте договор с графиком начислений, зарегистрируйте платёж и проверьте остаток. При попытке занять те же даты второй договор не создаётся.
3. Откройте завершённую аренду от имени её арендатора, добавьте отзыв и проверьте изменения через журнал администратора.

Поля и коды ответов приведены в [контрактах API](api/openapi.yaml). Полностью автоматический сценарий с созданием тестовых пользователей и завершением аренды доступен в [E2E](e2e/lifecycle_test.go).

## Проверки

Для модульных тестов выполните `mingw32-make test` или `make test` без настроек тестовой БД и API. Для полного прогона нужны `PGPASSWORD`, `TEST_DATABASE_URL` и `E2E_DATABASE_URL`. Запустите `go test -count=1 ./...` для проверки [миграций](migrations/upgrade_test.go) и [сценариев API](e2e). Интеграционные и E2E-тесты создают и удаляют собственные временные базы.

Для [замеров производительности SQL](cmd/bench) выполните из корня проекта `mingw32-make bench` в Windows или `make bench` в Linux. Команда создаёт временную БД с синтетическими данными и сохраняет локальные замеры в `bench/local`. [Результаты контрольного запуска](bench/results/README.md) и [сравнение планов в браузере](bench/results/plans.html) доступны без запуска PostgreSQL.
