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

# ingest reads official PDFs, so it is not distroless: poppler for the text layer and the page
# images, and for scanned notices Indra OCR (ONNX on the CPU, nothing leaves the machine) with
# tesseract as the fallback. Indra's models are fetched here, at build time; at run time the
# reader keeps it offline (HF_HUB_OFFLINE=1).
FROM debian:12-slim AS ingest
RUN apt-get update && apt-get install -y --no-install-recommends poppler-utils ca-certificates \
      tesseract-ocr tesseract-ocr-eng python3 python3-venv libgomp1 \
    && rm -rf /var/lib/apt/lists/* && useradd --system --uid 65532 --create-home ingest
ENV HF_HOME=/opt/ocr/models
RUN python3 -m venv /opt/ocr && /opt/ocr/bin/pip install --no-cache-dir indra-ocr==1.3.1 \
    && /opt/ocr/bin/python -c "import indra_ocr; indra_ocr.load(math=False)" \
    && chmod -R a+rX /opt/ocr
ENV PDFREAD_INDRA=/opt/ocr/bin/indra-ocr HF_HUB_OFFLINE=1
USER 65532
COPY --from=build /out/ingest /ingest
COPY data/seed /data/seed
ENTRYPOINT ["/ingest"]

FROM gcr.io/distroless/static-debian12:nonroot AS migrate
COPY --from=build /out/migrate /migrate
ENTRYPOINT ["/migrate"]
