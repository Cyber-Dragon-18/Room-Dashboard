# Dockerfile — builds the whole app into one small image.
# Three stages: build the web app → build the Go server → copy both into a tiny final image.
#
# Multi-platform: stages 1 and 2 run on the BUILD machine's own platform
# (--platform=$BUILDPLATFORM, fast, no emulation). Go then cross-compiles for the
# TARGET platform (e.g. linux/arm64 for Oracle). Only the small final stage
# runs as the target platform.

# ---------- Stage 1: build the Svelte app ----------
FROM --platform=$BUILDPLATFORM node:22-alpine AS web
WORKDIR /web

# Copy only the dependency files first: Docker caches this step,
# so "npm ci" only re-runs when package.json changes, not on every code edit.
COPY web/package.json web/package-lock.json ./
RUN npm ci

COPY web/ ./
RUN npm run build
# → the result is in /web/build (plain HTML/JS/CSS: the same on every platform)


# ---------- Stage 1b: Jarvis's speech model (English, ~40 MB) ----------
# Downloaded once and cached by Docker/GitHub until you change these lines.
# vosk-browser wants a .tar.gz of the model folder; Vosk publishes a .zip, so we repack it.
FROM --platform=$BUILDPLATFORM alpine:3.20 AS models
ARG VOSK_MODEL=vosk-model-small-en-us-0.15
RUN apk add --no-cache curl unzip tar \
	&& mkdir -p /models /tmp/m \
	&& curl -fsSL -o /tmp/m.zip https://alphacephei.com/vosk/models/${VOSK_MODEL}.zip \
	&& unzip -q /tmp/m.zip -d /tmp/m \
	&& tar -czf /models/${VOSK_MODEL}.tar.gz -C /tmp/m ${VOSK_MODEL} \
	&& rm -rf /tmp/m /tmp/m.zip


# ---------- Stage 2: build the Go server ----------
FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS server
WORKDIR /src

# Same caching trick: download modules only when go.mod/go.sum change
COPY server/go.mod server/go.sum ./
RUN go mod download

COPY server/ ./

# Filled in by Docker: the platform we're building FOR (e.g. linux + arm64)
ARG TARGETOS
ARG TARGETARCH
# CGO_ENABLED=0: a fully static binary. GOOS/GOARCH: cross-compile for the target.
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -o /room-server .


# ---------- Stage 3: the final image (target platform) ----------
FROM alpine:3.20

# ca-certificates: needed for HTTPS calls (Tuya, Open-Meteo)
# tzdata: so times use Europe/Lisbon correctly
RUN apk add --no-cache ca-certificates tzdata \
	&& adduser -D -H app

WORKDIR /app
COPY --from=server /room-server ./room-server
COPY --from=web /web/build ./web
# Jarvis: the model + the speech library, served from /models/ (not part of the app bundle)
COPY --from=models /models ./web/models
COPY --from=web /web/node_modules/vosk-browser/dist/vosk.js ./web/models/vosk.js

ENV WEB_DIR=/app/web \
	PORT=8080 \
	TZ=Europe/Lisbon

# Don't run as root inside the container
USER app
EXPOSE 8080
CMD ["./room-server"]