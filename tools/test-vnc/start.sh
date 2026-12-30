# 5901 TigerVNC mit Passwort „geheim12“ · 5902 TigerVNC ohne Passwort · 5903 x11vnc mit Passwort
# 5904 TigerVNC nur mit TLS-Anmeldung · 5905 nur vom Sprung-Host aus erreichbar · 22 Sprung-Host (sprung / sprung-geheim)
/usr/sbin/sshd
Xtigervnc :1 -rfbport 5901 -geometry 1024x768 -depth 24 -SecurityTypes VncAuth -PasswordFile /etc/vncpw -BlacklistThreshold 1000 -localhost=0 &
Xtigervnc :2 -rfbport 5902 -geometry 1024x768 -depth 24 -SecurityTypes None -localhost=0 &
Xtigervnc :4 -rfbport 5904 -geometry 800x600 -depth 24 -SecurityTypes TLSVnc -PasswordFile /etc/vncpw -localhost=0 &
Xtigervnc :5 -rfbport 5905 -geometry 800x600 -depth 24 -SecurityTypes VncAuth -PasswordFile /etc/vncpw -localhost=1 &
Xvfb :3 -screen 0 800x600x24 &
sleep 2
for d in 1 2 3 5; do DISPLAY=:$d xterm -geometry 80x24+0+0 -e sh -c "cat > /tmp/getippt$d" & done
x11vnc -display :3 -rfbport 5903 -rfbauth /etc/vncpw -forever -shared -quiet &
echo bereit
wait
