# syntax=docker/dockerfile:1
FROM golang:1.27.5 AS compiler
WORKDIR /app
COPY go.mod go.sum Makefile ./
COPY cmd ./cmd
COPY internal ./internal
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    make install

FROM gcr.io/distroless/base-debian13:latest
COPY --from=compiler /go/bin/ethgen /usr/local/bin/
ENTRYPOINT [ "/usr/local/bin/ethgen" ]
