# Production assets: download npm dependencies, vendor JS libraries and build CSS.
FROM node:22-alpine AS assets

WORKDIR /src

COPY package.json package-lock.json .npmrc ./
RUN npm ci

COPY . .
RUN npm run assets:build


# Generate templ code and compile the production binary.
FROM golang:1.27-alpine AS builder

ARG TEMPL_VERSION=v0.3.1118

WORKDIR /src

RUN apk add --no-cache ca-certificates \
    && go install github.com/a-h/templ/cmd/templ@${TEMPL_VERSION}

COPY go.mod go.sum ./
RUN go mod download

COPY . .
COPY --from=assets /src/static ./static

RUN templ generate \
    && CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/app ./cmd


# Development environment (used by dev/docker-compose.dev.yml).
FROM golang:1.27-alpine AS development

ARG TEMPL_VERSION=v0.3.1118

WORKDIR /app

ENV MEDIA_ROOT=/app/media

RUN apk add --no-cache make gcc g++ curl nodejs npm ca-certificates tzdata ffmpeg poppler-utils \
    && go install github.com/a-h/templ/cmd/templ@${TEMPL_VERSION} \
    && go install github.com/air-verse/air@latest

COPY package.json package-lock.json .npmrc ./
RUN npm ci

COPY go.mod go.sum ./
RUN go mod download

COPY . .

COPY dev/scripts/entrypoint.sh /usr/local/bin/
RUN chmod +x /usr/local/bin/entrypoint.sh

ENTRYPOINT ["entrypoint.sh"]


# Minimal runtime image (default target; used by dev/docker-compose.yml).
FROM alpine:3.22 AS production

RUN apk add --no-cache ca-certificates tzdata ffmpeg poppler-utils

ENV ENVIRONMENT=production \
    TZ=Europe/Amsterdam \
    MEDIA_ROOT=/app/media

WORKDIR /app

COPY --from=builder /out/app /app/app
COPY --from=assets /src/static /app/static
RUN mkdir -p /app/static/uploads /app/media

EXPOSE 4000

CMD ["/app/app"]
