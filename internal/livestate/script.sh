{
LC_ALL=C; export LC_ALL
PATH=/usr/sbin:/usr/bin:/sbin:/bin; export PATH
s() { echo "@@raxoon $1"; }
limit() { if command -v timeout >/dev/null 2>&1; then timeout 5 "$@"; else "$@"; fi; }
rates() { cat /proc/uptime; head -n 1 /proc/stat; cat /proc/net/dev; }
s system; uname -s; uname -r; uname -m
s host; cat /proc/sys/kernel/hostname
s release; cat /etc/os-release
s first; rates
s load; cat /proc/loadavg
s cores; grep -c '^processor' /proc/cpuinfo
s memory; cat /proc/meminfo
s mounts; cat /proc/mounts
s disks; d=$(limit df -P -k -l); [ -n "$d" ] || d=$(limit df -P -k); echo "$d"
s addresses; ip -o addr
s temperatures
for z in /sys/class/thermal/thermal_zone*; do
  [ -r "$z/temp" ] && echo "$(cat "$z/temp")|$(cat "$z/type")|"
done
for t in /sys/class/hwmon/hwmon*/temp*_input; do
  [ -r "$t" ] && echo "$(cat "$t")|$(cat "${t%/*}/name")|$(cat "${t%_input}_label")"
done
sleep 1
s second; rates
s end
exit 0
} </dev/null 2>/dev/null
