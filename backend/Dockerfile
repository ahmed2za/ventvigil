# syntax=docker/dockerfile:1
# Go version must match go.mod and CI.
FROM golang:1.27.5-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/ventvigil ./cmd/ventvigil \
 && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/devsim ./cmd/devsim

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/ /usr/local/bin/
USER nonroot:nonroot
EXPOSE 8080
HEALTHCHECK --interval=10s --timeout=4s --start-period=10s --retries=3 CMD ["ventvigil", "healthcheck"]
ENTRYPOINT ["ventvigil"]
