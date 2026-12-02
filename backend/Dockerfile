# syntax=docker/dockerfile:1.7
# One Dockerfile for every Go microservice: docker build --build-arg SERVICE=auth .
FROM golang:1.26-alpine AS build
WORKDIR /src
ENV CGO_ENABLED=0 GOFLAGS=-trimpath
COPY go.mod go.sum ./
# Optional: behind a TLS-intercepting proxy pass its CA as a build secret named "ca".
RUN --mount=type=secret,id=ca,required=false --mount=type=cache,target=/go/pkg/mod \
    if [ -f /run/secrets/ca ]; then export SSL_CERT_FILE=/run/secrets/ca; fi; go mod download
COPY . .
ARG SERVICE
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    test -n "$SERVICE" && go build -ldflags="-s -w" -o /out/app ./services/${SERVICE}

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/app /app
ENV PORT=8080
EXPOSE 8080
USER nonroot:nonroot
HEALTHCHECK --interval=10s --timeout=4s --start-period=20s --retries=6 CMD ["/app", "healthcheck"]
ENTRYPOINT ["/app"]
