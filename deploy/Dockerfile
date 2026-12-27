# syntax=docker/dockerfile:1
#
# Build the remote streamable HTTP MCP server image.
#
#   docker build -f deploy/Dockerfile -t struktura-mcp-http .
# See deploy/README.md.

FROM golang:1.24.3-bookworm AS build

RUN apt-get update \
    && apt-get install -y --no-install-recommends gcc libc6-dev \
    && rm -rf /var/lib/apt/lists/*

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .

ARG VERSION=dev
ARG COMMIT=unknown
ARG BUILD_DATE=unknown

RUN CGO_ENABLED=1 go build -trimpath \
    -ldflags "-s -w \
      -X github.com/alecnm/struktura-mcp/internal/version.buildVersion=${VERSION} \
      -X github.com/alecnm/struktura-mcp/internal/version.buildCommit=${COMMIT} \
      -X github.com/alecnm/struktura-mcp/internal/version.buildDate=${BUILD_DATE}" \
    -o /out/struktura-mcp-http ./cmd/struktura-mcp-http

FROM gcr.io/distroless/base-debian12:nonroot

COPY --from=build /out/struktura-mcp-http /usr/local/bin/struktura-mcp-http

EXPOSE 8765

USER nonroot:nonroot

ENTRYPOINT ["/usr/local/bin/struktura-mcp-http"]
