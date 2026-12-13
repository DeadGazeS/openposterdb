.PHONY: build up up-ocr up-fast down restart rebuild nuke logs clean shell env pull

COMPOSE := docker compose
FILES  := -f docker-compose.yml -f docker-compose.local.yml
VERSION := $(shell git rev-parse --short HEAD 2>/dev/null || echo "unknown")
APP_VERSION := 1.3.0-dev-$(VERSION)
export APP_VERSION

pull:
	$(COMPOSE) $(FILES) pull

build:
	$(COMPOSE) $(FILES) build --no-cache --build-arg APP_VERSION=$(APP_VERSION)

# Removes this project's containers, images, and volumes only. (It used to
# also run `docker system prune -af --volumes`, which deleted every unused
# image and volume on the machine, other projects' data included.)
nuke:
	$(COMPOSE) $(FILES) down --rmi all -v

rebuild: nuke build

up: env
	$(COMPOSE) $(FILES) build --build-arg APP_VERSION=$(APP_VERSION)
	$(COMPOSE) $(FILES) up -d

# Like `up`, plus the optional text check service (set OCR_ENABLED=true in the env file).
up-ocr: env
	$(COMPOSE) $(FILES) --profile ocr build --build-arg APP_VERSION=$(APP_VERSION)
	$(COMPOSE) $(FILES) --profile ocr up -d

up-fast:
	$(COMPOSE) $(FILES) up -d

down:
	$(COMPOSE) $(FILES) down

restart: down up

logs:
	$(COMPOSE) $(FILES) logs -f

clean:
	$(COMPOSE) $(FILES) down -v

shell:
	$(COMPOSE) $(FILES) exec openposterdb sh

env:
	@if [ ! -f .env ]; then cp .env.example .env; fi
	@if ! grep -qE '^JWT_SECRET=.+' .env 2>/dev/null; then \
		SEC=$$(openssl rand -hex 32); \
		sed -i "s/^JWT_SECRET=.*/JWT_SECRET=$${SEC}/" .env; \
		echo "JWT_SECRET auto-generated"; \
	fi
	@if ! grep -qE '^SECRETS_KEY=.+' .env 2>/dev/null; then \
		SEC=$$(openssl rand -hex 32); \
		sed -i "s/^SECRETS_KEY=.*/SECRETS_KEY=$${SEC}/" .env; \
		echo "SECRETS_KEY auto-generated"; \
	fi
	@echo ".env ready — set your TMDB_API_KEY and other secrets in .env or in the UI"
