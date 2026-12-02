.PHONY: up down logs ps build test e2e backend-test web-build mobile-analyze mobile-test

up:            ## Build and start the whole stack
	docker compose up -d --build
down:          ## Stop the stack
	docker compose down
logs:          ## Follow service logs
	docker compose logs -f --tail=100
ps:
	docker compose ps
build:
	docker compose build
e2e:           ## End-to-end test against the running stack
	./scripts/e2e.sh
backend-test:
	cd backend && go vet ./... && go test ./...
web-build:
	cd web && npm ci && npm run build
mobile-analyze:
	cd mobile/packages/binstore_core && flutter pub get && flutter analyze --no-fatal-infos
	for a in customer merchant driver; do (cd mobile/apps/$$a && flutter pub get && flutter analyze --no-fatal-infos); done
mobile-test:
	cd mobile/packages/binstore_core && flutter test
	for a in customer merchant driver; do (cd mobile/apps/$$a && flutter test); done
test: backend-test mobile-test
