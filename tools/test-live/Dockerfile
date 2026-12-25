# SSH-Testserver für den Live-Zustand (tools/test-live.sh). Nur für Tests: feste Passwörter.
FROM debian:13
RUN apt-get update && apt-get install -y --no-install-recommends openssh-server iproute2 fish && mkdir -p /run/sshd \
 && useradd -m -s /bin/bash tux && echo tux:geheim | chpasswd \
 && useradd -m -s /usr/bin/fish fisch && echo fisch:geheim | chpasswd \
 && useradd -m -s /usr/sbin/nologin gesperrt && echo gesperrt:geheim | chpasswd
CMD ["/usr/sbin/sshd", "-D", "-e"]
