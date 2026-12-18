FROM golang:1.27-alpine

WORKDIR /app

RUN apk add --no-cache make gcc g++ curl nodejs npm

RUN go install github.com/a-h/templ/cmd/templ@v0.3.1118 && \
    go install github.com/air-verse/air@latest

COPY package.json package-lock.json ./
RUN npm ci

COPY dev/scripts/entrypoint.sh /usr/local/bin/
RUN chmod +x /usr/local/bin/entrypoint.sh

ENTRYPOINT ["entrypoint.sh"]
