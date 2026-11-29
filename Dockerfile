# ---------- Stage 1: build the Svelte app ----------
FROM --platform=$BUILDPLATFORM node:22-alpine AS web
WORKDIR /web


COPY web/package.json web/package-lock.json ./
RUN npm ci

COPY web/ ./
RUN npm run build


# ---------- Stage 2: build the Go server ----------
FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS server
WORKDIR /src

COPY server/go.mod server/go.sum ./
RUN go mod download

COPY server/ ./

ARG TARGETOS
ARG TARGETARCH
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -o /room-server .


# ---------- Stage 3: the final image (target platform) ----------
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