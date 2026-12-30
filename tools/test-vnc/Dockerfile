# Echte VNC-Server und ein SSH-Sprung-Host zum Testen (nur Test, siehe tools/test-vnc.sh).
FROM debian:12-slim
RUN apt-get update && apt-get install -y --no-install-recommends tigervnc-standalone-server tigervnc-tools x11vnc xvfb xterm xclip xdotool x11-utils openssh-server && rm -rf /var/lib/apt/lists/*
RUN mkdir -p /run/sshd && useradd -m -s /bin/sh sprung && echo 'sprung:sprung-geheim' | chpasswd && printf 'geheim12' | vncpasswd -f > /etc/vncpw && chmod 600 /etc/vncpw
COPY start.sh /start.sh
CMD ["sh", "/start.sh"]
