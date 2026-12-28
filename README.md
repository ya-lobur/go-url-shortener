# go-musthave-shortener-tpl

Шаблон репозитория для трека «Сервис сокращения URL».

## Начало работы

1. Склонируйте репозиторий в любую подходящую директорию на вашем компьютере.
2. В корне репозитория выполните команду `go mod init <name>` (где `<name>` — адрес вашего репозитория на GitHub без префикса `https://`) для создания модуля.

## Хранение ссылок

При запуске сервис выбирает хранилище по настройкам. Для каждого параметра переменная окружения
имеет приоритет над флагом, даже если задана пустой строкой.

1. Непустой `DATABASE_DSN` или `-d` подключает PostgreSQL. Сервис применяет встроенные миграции Goose до запуска HTTP-сервера.
2. При пустом DSN непустой `FILE_STORAGE_PATH` или `-f` включает JSON-файл. Например, `go run ./cmd/shortener -f shortener-storage.json`.
3. При пустых DSN и пути `go run ./cmd/shortener` хранит ссылки в памяти до перезапуска.

`make run` запускает сервис с пустым DSN по умолчанию. Чтобы хранить ссылки в файле, задайте
`make run FILE_STORAGE_PATH=shortener-storage.json`.

### Локальный запуск с PostgreSQL

Из корня проекта запустите PostgreSQL из локального образа:

```sh
docker compose up -d --wait postgres
```

Укажите DSN при запуске:

```sh
make run DSN='postgres://shortener:shortener@127.0.0.1:5432/shortener?sslmode=disable'
```

Тот же DSN можно передать через `DATABASE_DSN` или флаг `-d` при прямом запуске сервиса.
База данных должна существовать к моменту запуска.
Если подключиться к ней или применить миграции не удалось, сервис завершится с ошибкой.

В другом терминале проверьте подключение командой `curl -i http://localhost:8080/ping`.
При доступной базе `GET /ping` возвращает `200 OK`. При ошибке подключения сервер записывает причину
в журнал и возвращает `500 Internal Server Error`. В режимах памяти и JSON-файла `GET /ping`
возвращает `200 OK` без обращения к PostgreSQL.

## Миграции PostgreSQL с Goose

При запуске с PostgreSQL сервис применяет ожидающие миграции из `migrations/` автоматически.
Для создания файлов и ручной проверки установите CLI той же версии, что указана в [`go.mod`](go.mod).
Все команды ниже выполняются из корня репозитория.

```sh
go install github.com/pressly/goose/v3/cmd/goose@v3.30.2
```

### Создать миграцию

Флаг `-s` присваивает файлу следующий порядковый номер. Например, после `00001_create_short_urls.sql`
следующая команда создаст `migrations/00002_add_label_to_short_urls.sql`.

```sh
goose -dir migrations -s create add_label_to_short_urls sql
```

Заполните секцию `Up` SQL-командами для применения изменения, а `Down` — командами для его отката.

```sql
-- +goose Up
ALTER TABLE short_urls ADD COLUMN label TEXT;

-- +goose Down
ALTER TABLE short_urls DROP COLUMN label;
```

После применения миграции сохраняйте её файл и номер. Дальнейшие изменения оформляйте отдельной миграцией.
Команда `goose -dir migrations validate` проверяет, что Goose может разобрать файлы. Сам SQL проверяйте на тестовой базе.

### Применить миграции (`up`)

Для ручной проверки запустите локальный PostgreSQL и один раз создайте отдельную тестовую базу.

```sh
make db-up
docker compose exec -T postgres createdb -U shortener shortener
migration_dsn='postgres://shortener:shortener@127.0.0.1:5432/shortener?sslmode=disable'
```

`status` показывает, какие миграции уже применены, а `up` применяет все ожидающие миграции по порядку.

```sh
goose -dir migrations postgres "$migration_dsn" status
goose -dir migrations postgres "$migration_dsn" up
goose -dir migrations postgres "$migration_dsn" status
```

### Откатить миграции (`down`)

`down` выполняет секцию `Down` последней применённой миграции. Для отката нескольких миграций
используйте `down-to <версия>`. Указанная версия останется применённой.

```sh
goose -dir migrations postgres "$migration_dsn" down
goose -dir migrations postgres "$migration_dsn" status
```

**Откат `00001_create_short_urls.sql` удаляет таблицу `short_urls` вместе со всеми ссылками.**
Проверяйте откат на отдельной тестовой базе. Повторный `up` применит откатанные миграции заново.
Запуск сокращателя с DSN этой базы сделает то же самое для миграций, встроенных в бинарник.

## Обновление шаблона

Чтобы иметь возможность получать обновления автотестов и других частей шаблона, выполните команду:

```
git remote add -m v2 template https://github.com/Yandex-Practicum/go-musthave-shortener-tpl.git
```

Для обновления кода автотестов выполните команду:

```
git fetch template && git checkout template/v2 .github
```

Затем добавьте полученные изменения в свой репозиторий.

## Запуск автотестов

Для успешного запуска автотестов называйте ветки `iter<number>`, где `<number>` — порядковый номер инкремента. Например, в ветке с названием `iter4` запустятся автотесты для инкрементов с первого по четвёртый.

При мёрже ветки с инкрементом в основную ветку `main` будут запускаться все автотесты.

Подробнее про локальный и автоматический запуск читайте в [README автотестов](https://github.com/Yandex-Practicum/go-autotests).

## Структура проекта

Приведённая в этом репозитории структура проекта является рекомендуемой, но не обязательной.

Это лишь пример организации кода, который поможет вам в реализации сервиса.

При необходимости можно вносить изменения в структуру проекта, использовать любые библиотеки и предпочитаемые структурные паттерны организации кода приложения, например:
- **DDD** (Domain-Driven Design)
- **Clean Architecture**
- **Hexagonal Architecture**
- **Layered Architecture**
