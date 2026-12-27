FROM golang:1.26-alpine AS build

RUN apk upgrade --no-cache

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/furniture-digest-generator .

FROM alpine:3.22

RUN apk upgrade --no-cache \
    && apk add --no-cache ca-certificates

COPY --from=build /out/furniture-digest-generator /usr/local/bin/furniture-digest-generator
COPY global-bundle.pem /etc/ssl/certs/rds-global-bundle.pem

ENV PGSSLROOTCERT=/etc/ssl/certs/rds-global-bundle.pem

USER 65532:65532
ENTRYPOINT ["/usr/local/bin/furniture-digest-generator"]
