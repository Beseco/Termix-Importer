# Raxoon-Zentrale (Server-Paket): fertig gebaute Programme, kein Quellcode nötig.
FROM gcr.io/distroless/static:nonroot
COPY --chown=65532:65532 data /data
COPY raxoon-zentrale /raxoon-zentrale
# Der Starter prüft Update-Pakete und startet die neueste bewährte Fassung der Zentrale.
COPY raxoon-starter /server
ENTRYPOINT ["/server"]
