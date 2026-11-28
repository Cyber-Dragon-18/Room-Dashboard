# -------------- Stage 1 : build the Svelte app ------------------------

FROM node:22-alpine AS web
WORKDIR /web

COPY web/package.json web/package-lock.json ./
RUN npm ci

COPY web/ ./
RUN npm run build


# -------------- Stage 2 : build the Go server ------------------------

FROM golang:1.27-alpine AS server
WORKDIR /src

COPY server/go.mod server/go.sum ./
RUN go mod download

COPY server/ ./
RUN CGO_ENABLED=0 go build -o /room-server .

# -------------- Stage 3 : the final image ------------------------
FROM alpine:3.20

RUN apk add --no-cache ca-certificates tzdata \
	&& adduser -D -H app

WORKDIR /app
COPY --from=server /room-server ./room-server
COPY --from=web /web/build ./web

ENV WEB_DIR=/app/web \
	PORT=8080 \
	TZ=Europe/Lisbon

USER app
EXPOSE 8080
CMD ["./room-server"]