# Build context is the project root.
FROM golang:1.26 AS build
WORKDIR /src
COPY server/go.mod server/go.sum ./server/
RUN cd server && go mod download
COPY server ./server
RUN cd server && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/ ./cmd/...

FROM gcr.io/distroless/static-debian12:nonroot AS api
COPY --from=build /out/api /api
EXPOSE 8080
ENTRYPOINT ["/api"]

# ingest needs pdftotext to read official PDF schedules, so it is not distroless.
FROM debian:12-slim AS ingest
RUN apt-get update && apt-get install -y --no-install-recommends poppler-utils ca-certificates \
    && rm -rf /var/lib/apt/lists/* && useradd --system --uid 65532 ingest
USER 65532
COPY --from=build /out/ingest /ingest
COPY data/seed /data/seed
ENTRYPOINT ["/ingest"]

FROM gcr.io/distroless/static-debian12:nonroot AS migrate
COPY --from=build /out/migrate /migrate
ENTRYPOINT ["/migrate"]
