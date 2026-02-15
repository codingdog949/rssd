FROM golang:1.22-alpine AS builder
WORKDIR /src

COPY go.mod go.sum* ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags='-s -w' -o /out/rssd ./cmd/rssd

FROM gcr.io/distroless/static-debian12
WORKDIR /
COPY --from=builder /out/rssd /rssd
EXPOSE 8080
ENTRYPOINT ["/rssd"]
