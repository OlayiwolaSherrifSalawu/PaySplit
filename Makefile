# Common commands. Run `make <target>` from the repo root.
LOCAL_DB := postgres://paysplit:paysplit@localhost:5432/paysplit?sslmode=disable

.PHONY: dev-db test web run docker

dev-db:            ## start local Postgres
	docker compose up -d --wait db

test:              ## all tests (Go incl. DB integration, then web)
	cd backend && TEST_DATABASE_URL='$(LOCAL_DB)' go test -count=1 ./...
	cd web && npm test

web:               ## build the frontend into the Go embed directory
	cd web && npm run build

run: web           ## build frontend, then run the server against local Postgres
	cd backend && DATABASE_URL='$(LOCAL_DB)' go run ./cmd/server

docker:            ## build the production image
	docker build -t paysplit .
