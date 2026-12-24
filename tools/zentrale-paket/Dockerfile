# Raxoon-Zentrale (Server-Paket): fertig gebautes Programm, kein Quellcode nötig.
FROM gcr.io/distroless/static:nonroot
COPY --chown=65532:65532 data /data
COPY raxoon-zentrale /server
ENTRYPOINT ["/server"]
