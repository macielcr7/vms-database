# syntax=docker/dockerfile:1.7

FROM golang:1.25-bookworm AS build

WORKDIR /src
ARG GOPROXY=https://proxy.golang.org,direct

COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod \
    go mod download

COPY . .
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 go build -mod=readonly -trimpath -o /out/vms-database ./cmd/vms-database

FROM gcr.io/distroless/static-debian12:nonroot AS runtime

COPY --from=build /out/vms-database /vms-database
EXPOSE 50051 9101
ENTRYPOINT ["/vms-database"]
