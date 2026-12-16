FROM golang:alpine AS build

ARG VERSION=dev

WORKDIR /src

COPY go.mod go.sum* ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux \
    go build -ldflags="-s -w -X github.com/kkssss123/mygo/internal/config.Version=${VERSION}" -o /out/mygo ./cmd/mygo

FROM gcr.io/distroless/static-debian13

COPY --from=build /out/mygo /mygo

EXPOSE 8080

ENTRYPOINT ["/mygo"]