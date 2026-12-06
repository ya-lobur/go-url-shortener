# internal/config

Пакет загружает настройки приложения через `config.Parse()`.

| Поле       | Переменная окружения | Флаг | Значение по умолчанию    |
|------------|----------------------|------|--------------------------|
| `RunAddr`  | `SERVER_ADDRESS`     | `-a` | `localhost:8080`         |
| `BaseURL`  | `BASE_URL`           | `-b` | `http://localhost:8080`  |
| `FilePath` | `FILE_STORAGE_PATH`  | `-f` | `shortener-storage.json` |

Для каждого поля переменная окружения имеет приоритет над флагом, а флаг — над значением по умолчанию.
Для `RunAddr` и `BaseURL` приложение учитывает только непустые переменные окружения. Если
`FILE_STORAGE_PATH` задана пустой строкой, приложение завершится с ошибкой при запуске.

`RunAddr` определяет адрес прослушивания, `BaseURL` — базовый адрес возвращаемых коротких ссылок,
а `FilePath` — путь к JSON-файлу со ссылками. Относительный путь отсчитывается от рабочего каталога.

Запускайте из корня проекта (bash/zsh):

```sh
SERVER_ADDRESS=localhost:8081 BASE_URL=http://localhost:8081 go run ./cmd/shortener
```

При разных значениях окружение имеет приоритет над флагами:

```sh
SERVER_ADDRESS=localhost:8082 BASE_URL=https://short.example go run ./cmd/shortener -a localhost:8081 -b http://localhost:8081
```

Здесь сервер слушает `localhost:8082`, а короткие ссылки начинаются с `https://short.example/`.
