# Common commands. Run `make <target>` from the repo root.
LOCAL_DB := postgres://paysplit:paysplit@localhost:5432/paysplit?sslmode=disable
# Tests get their own database so their queued emails never reach the dev
# server's worker (which would try to send them).
TEST_DB  := postgres://paysplit:paysplit@localhost:5432/paysplit_test?sslmode=disable

.PHONY: dev-db test web run docker sqlc admin admin-local

dev-db:            ## start local Postgres (dev + test databases)
	docker compose up -d --wait db
	docker compose exec -T db sh -c 'psql -U paysplit -tAc "SELECT 1 FROM pg_database WHERE datname='"'"'paysplit_test'"'"'" | grep -q 1 || createdb -U paysplit paysplit_test'

test:              ## all tests (Go incl. DB integration, then web)
	cd backend && TEST_DATABASE_URL='$(TEST_DB)' go test -count=1 ./...
	cd web && npm test

web:               ## build the frontend into the Go embed directory
	cd web && npm run build

run: web           ## build frontend, then run the server against local Postgres
	cd backend && APP_ENV=development DATABASE_URL='$(LOCAL_DB)' go run ./cmd/server

docker:            ## build the production image
	docker build -t paysplit .

sqlc:              ## regenerate type-safe Go from db/queries (version pinned; not a go.mod dependency)
	cd backend && go run github.com/sqlc-dev/sqlc/cmd/sqlc@v1.31.1 generate

# Create an administrator (password is prompted, never a flag).
# Example: make admin ARGS="create -email ops@example.com -first Ada -last Obi"
admin:             ## uses DATABASE_URL from ./.env (e.g. Neon)
	cd backend && set -a; [ -f ../.env ] && . ../.env; set +a; go run ./cmd/admin $(ARGS)
admin-local:       ## uses the local docker Postgres
	cd backend && DATABASE_URL='$(LOCAL_DB)' go run ./cmd/admin $(ARGS)

# ---- Sandbox spikes (throwaway). They read secrets from ./.env ----
# Example: make spike-paystack ARGS="balance"
ENV_LOAD := set -a; [ -f ../.env ] && . ../.env; set +a;
.PHONY: spike-webhook spike-paystack spike-dojah spike-brevo
spike-webhook:
	cd backend && $(ENV_LOAD) go run ./cmd/spike/webhook
spike-paystack:
	cd backend && $(ENV_LOAD) go run ./cmd/spike/paystack $(ARGS)
spike-dojah:
	cd backend && $(ENV_LOAD) go run ./cmd/spike/dojah $(ARGS)
spike-brevo:
	cd backend && $(ENV_LOAD) go run ./cmd/spike/brevo $(ARGS)
.PHONY: spike-monnify
spike-monnify:
	cd backend && $(ENV_LOAD) go run ./cmd/spike/monnify $(ARGS)
