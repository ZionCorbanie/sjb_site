APP_NAME ?= app

.PHONY: vet
vet:
	go vet ./...

.PHONY: staticcheck
staticcheck:
	staticcheck ./...

.PHONY: test
test:
	go test -race -v -timeout 30s ./...

.PHONY: vendor-assets
vendor-assets:
	npm run vendor

.PHONY: tailwind-watch
tailwind-watch: vendor-assets
	npx @tailwindcss/cli -i ./static/css/input.css -o ./static/css/style.css --watch

.PHONY: tailwind-build
tailwind-build: vendor-assets
	npx @tailwindcss/cli -i ./static/css/input.css -o ./static/css/style.min.css --minify

.PHONY: templ-watch
templ-watch:
	templ generate --watch

.PHONY: templ-generate
templ-generate:
	templ generate

.PHONY: dev
dev: vendor-assets
	go build -o ./tmp/main ./cmd && air

.PHONY: build
build: tailwind-build templ-generate
	go build -o ./bin/$(APP_NAME) ./cmd

.PHONY: docker-build
docker-build:
	docker compose -f ./dev/docker-compose.yml build --pull

.PHONY: docker-up
docker-up:
	docker compose -f ./dev/docker-compose.yml up -d --build --remove-orphans

.PHONY: docker-reload
docker-reload:
	docker compose -f ./dev/docker-compose.yml down && docker compose -f ./dev/docker-compose.yml up -d --build --remove-orphans

.PHONY: docker-dev
docker-dev:
	docker compose -f ./dev/docker-compose.dev.yml up --build --renew-anon-volumes

.PHONY: docker-down
docker-down:
	docker compose -f ./dev/docker-compose.yml down

.PHONY: docker-clean
docker-clean:
	docker compose -f ./dev/docker-compose.yml down -v --rmi all
