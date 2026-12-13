.PHONY: vet cover test run build

vet:
	go vet ./...

cover:
	go test -cover ./...

test:
	go test ./...

run:
	go run .

build:
	go build ./...