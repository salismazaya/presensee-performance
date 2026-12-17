.PHONY: build run test vet migrate-up migrate-down migrate-status migrate-create frontend-build release

build:
	go build -o bin/presensee ./cmd/server

run:
	go run ./cmd/server

test:
	go test ./... -count=1

vet:
	go vet ./...

migrate-up:
	go run ./cmd/migrate up

migrate-down:
	go run ./cmd/migrate down $(or $(STEPS),1)

migrate-status:
	go run ./cmd/migrate status

migrate-create:
	@test -n "$(NAME)" || (echo "usage: make migrate-create NAME=add_example" && exit 1)
	go run ./cmd/migrate create $(NAME)

frontend-build:
	cd frontend && bun install && bun run build

release:
	./release.sh
