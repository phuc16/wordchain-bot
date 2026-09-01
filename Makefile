.PHONY: build run test clean docker

build:
	go build -o bin/wordchain-bot ./cmd/bot

run: build
	./bin/wordchain-bot

test:
	go test ./...

clean:
	rm -rf bin/

docker:
	docker build -t wordchain-bot .
