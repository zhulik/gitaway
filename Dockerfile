# syntax=docker/dockerfile:1

FROM node:24.19.0-alpine AS frontend
WORKDIR /app
COPY package.json package-lock.json ./
RUN npm ci
COPY tsconfig.json vite.config.ts ./
COPY resources ./resources
COPY public ./public
RUN npm run build

FROM golang:1.27.5-alpine AS backend
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /app/app .

FROM alpine:3.23
RUN apk add --no-cache ca-certificates \
    && addgroup -S gitaway \
    && adduser -S -G gitaway -h /app -s /sbin/nologin gitaway
WORKDIR /app
COPY --from=backend /app/app ./app
COPY --from=frontend /app/public ./public
COPY storage ./storage
RUN mkdir -p \
        storage/app/private \
        storage/app/public \
        storage/framework/sessions \
        storage/logs \
    && chown -R gitaway:gitaway /app
USER gitaway
ENV SERVER_HOST=0.0.0.0
ENV SERVER_PORT=8000
EXPOSE 8000
ENTRYPOINT ["/app/app"]
