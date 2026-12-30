.PHONY: dev dev-static db test down

dev:
	@./scripts/dev-local.sh up

dev-static:
	@./scripts/dev-local.sh up --static

db:
	@./scripts/dev-local.sh db

test:
	@./scripts/dev-local.sh test

down:
	@./scripts/dev-local.sh down
