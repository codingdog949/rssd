BINARY=rssd

.PHONY: build test run docker-build

build:
	go build -o bin/$(BINARY) ./cmd/rssd

test:
	go test ./...

run:
	go run ./cmd/rssd -config ./config.yaml -db ./data/rssd.db

docker-build:
	docker build -t rssd:latest .
