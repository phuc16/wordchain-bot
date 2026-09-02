.PHONY: build run test clean docker docker-push-amd64

IMAGE ?= phuc16/wordchain-bot
TAG ?= latest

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

# Cross-compiles natively (no QEMU) then packages the binary with
# Dockerfile.crossbuild and pushes. Use this from an arm64 host (e.g. Apple
# Silicon) when the deployment target is linux/amd64 — `docker buildx build
# --platform linux/amd64` against the regular Dockerfile runs `go mod
# download`/`go build` under QEMU emulation, which reliably crashes Go's
# runtime (see Dockerfile.crossbuild's header comment). This target avoids
# emulation entirely.
docker-push-amd64:
	GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -ldflags="-s -w" -o bin/wordchain-bot-linux-amd64 ./cmd/bot
	docker buildx build --platform linux/amd64 -f Dockerfile.crossbuild -t $(IMAGE):$(TAG) --push .
