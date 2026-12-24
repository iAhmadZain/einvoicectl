# syntax=docker/dockerfile:1
FROM golang:1.27 AS build
WORKDIR /src
COPY go.mod go.sum ./
COPY cmd ./cmd
COPY internal ./internal
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=0.0.1" -o /out/einvoicectl ./cmd/einvoicectl

FROM gcr.io/distroless/static-debian12:nonroot
COPY LICENSE NOTICE /usr/share/doc/einvoicectl/
COPY --from=build /out/einvoicectl /usr/local/bin/einvoicectl
ENTRYPOINT ["/usr/local/bin/einvoicectl"]
