.DEFAULT_GOAL := help

RUN_ADDR ?= localhost:8080
BASE_URL ?= http://localhost:8080
export DSN

.PHONY: help build run db-up db-stop mocks fmt test vet check

help:
	@printf '%s\n' \
		'make run    — запустить сервис (RUN_ADDR=localhost:8080, BASE_URL=http://localhost:8080)' \
		'make db-up  — запустить локальный PostgreSQL и дождаться готовности' \
		'make db-stop — остановить локальный PostgreSQL' \
		'make mocks  — перегенерировать моки HTTP-обработчиков' \
		'make build  — собрать cmd/shortener/shortener' \
		'make fmt    — отформатировать Go-файлы и упорядочить импорты через goimports' \
		'make test   — проверить пакеты и запустить существующие тесты' \
		'make vet    — выполнить статический анализ' \
		'make check  — выполнить build, test и vet' \
		'' \
		'Параметры запуска:' \
		'  make run RUN_ADDR=localhost:8888' \
		'  make run BASE_URL=http://localhost:8000' \
		'  make run RUN_ADDR=localhost:8888 BASE_URL=http://localhost:8000' \
		"  make run DSN='postgres://shortener:shortener@127.0.0.1:5432/shortener?sslmode=disable'" \
		'  DATABASE_DSN имеет приоритет над DSN' \
		'  При пустом DSN используется файл из FILE_STORAGE_PATH или память, если путь не задан'

build:
	go build -o cmd/shortener/shortener ./cmd/shortener

run:
	go run ./cmd/shortener -a "$(RUN_ADDR)" -b "$(BASE_URL)" -d "$$DSN"

db-up:
	docker compose up -d --wait postgres

db-stop:
	docker compose stop postgres

mocks:
	go generate ./internal/handler

fmt:
	goimports -w .

test:
	go test ./...

vet:
	go vet ./...

check: build test vet
