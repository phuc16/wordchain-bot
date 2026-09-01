FROM golang:1.23-alpine AS build
WORKDIR /src
COPY go.mod go.sum* ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -ldflags="-s -w" -o /wordchain-bot ./cmd/bot

FROM gcr.io/distroless/static-debian12
WORKDIR /
COPY --from=build /wordchain-bot /wordchain-bot
COPY --from=build /src/data /data
ENTRYPOINT ["/wordchain-bot"]
