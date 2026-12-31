UP=eth0; ip -4 addr show eth0 2>/dev/null | grep -q inet || UP=wlan0
ip rule del pref 21000 iif wlan1 lookup $UP 2>/dev/null
ip link del wlan1 2>/dev/null
