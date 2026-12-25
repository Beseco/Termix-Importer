FROM golang:1.26 AS build
WORKDIR /src
COPY go.mod go.sum ./
# go.mod verweist auf die angepasste Fassung im Projekt (replace)
COPY third_party ./third_party
RUN go mod download modernc.org/sqlite github.com/go-ldap/ldap/v3 golang.org/x/crypto
COPY internal ./internal
COPY cmd/raxoon-zentrale ./cmd/raxoon-zentrale
COPY cmd/raxoon-starter ./cmd/raxoon-starter
# Nur für die Versionsnummer (wird nicht mitübersetzt). Überschreibbar: --build-arg VERSION=…
COPY app.go /tmp/app.go
ARG VERSION
RUN mkdir /data && v="${VERSION:-$(sed -n 's/^const Version = "\(.*\)"/\1/p' /tmp/app.go)}" && [ -n "$v" ] && \
    export CGO_ENABLED=0 && go build -trimpath -ldflags "-X main.version=$v" -o /raxoon-zentrale ./cmd/raxoon-zentrale && \
    go build -trimpath -ldflags "-X main.version=$v" -o /server ./cmd/raxoon-starter

FROM gcr.io/distroless/static:nonroot
COPY --from=build --chown=65532:65532 /data /data
COPY --from=build /raxoon-zentrale /raxoon-zentrale
# Der Starter prüft Update-Pakete und startet die neueste bewährte Fassung der Zentrale.
COPY --from=build /server /server
ENTRYPOINT ["/server"]
