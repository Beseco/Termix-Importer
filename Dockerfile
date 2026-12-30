# termix-sync: der Sync von Raxoon als Dienst auf dem Server.
# Bauen (ohne Registry, direkt aus dem Repo):
#   docker build -t termix-sync https://git.lrafs.net/beubl/Termix-Explorer.git#v2.12.0:v2   # ab v2.13 ohne ":v2"
# Anleitung: README.md, Abschnitt „Zentraler Sync (Docker)“.
FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
# go.mod verweist auf die angepasste Fassung im Projekt (replace)
COPY third_party ./third_party
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o /termix-sync ./cmd/termix-sync && mkdir /data

FROM gcr.io/distroless/static:nonroot
COPY --from=build /termix-sync /termix-sync
# Ein neues Volume übernimmt den Besitzer dieses Ordners – sonst darf nonroot nicht schreiben.
COPY --from=build --chown=65532:65532 /data /data
ENV SYNC_CONFIG=/config/profiles.json SYNC_DATA=/data SYNC_INTERVAL=15m
VOLUME ["/data"]
USER nonroot
ENTRYPOINT ["/termix-sync"]
