FROM golang:1.26-alpine AS gobuild
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY internal ./internal
RUN CGO_ENABLED=0 go test -c -o /out/search-probe ./internal/marketplace
FROM node:22-bookworm-slim
RUN apt-get update && apt-get install -y --no-install-recommends chromium ca-certificates && rm -rf /var/lib/apt/lists/*
WORKDIR /probe
COPY probe/package.json ./
RUN npm install --omit=dev
COPY probe/probe.mjs probe/core-variables.json ./
COPY --from=gobuild /out/search-probe /usr/local/bin/search-probe
ENV GO_PROBE=/usr/local/bin/search-probe
CMD ["node","probe.mjs"]
