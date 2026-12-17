SHELL := /bin/bash

GO_IMAGE ?= golang:1.25-alpine
GO_MOD_CACHE ?= nmsjaringanku-go-mod

.PHONY: up down logs ps build test check format clean

up:
	docker compose up --build -d

down:
	docker compose down

logs:
	docker compose logs -f --tail=100

ps:
	docker compose ps

build:
	docker compose build

test:
	docker run --rm \
		-v "$(CURDIR)/backend:/app" \
		-v "$(GO_MOD_CACHE):/go/pkg/mod" \
		-w /app \
		$(GO_IMAGE) sh -c "go test ./..."

check:
	cd frontend && npm run check

format:
	cd frontend && npm run format

clean:
	cd frontend && rm -rf .svelte-kit build
