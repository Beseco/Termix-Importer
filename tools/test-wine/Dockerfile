FROM debian:13
RUN apt-get update && apt-get install -y --no-install-recommends wine wine64 xvfb xauth && rm -rf /var/lib/apt/lists/*
ENV WINEDEBUG=-all WINEPREFIX=/root/.wine WINEDLLOVERRIDES="mscoree,mshtml="
RUN xvfb-run -a wineboot -i && wineserver -w && wine --version
