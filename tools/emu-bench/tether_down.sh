ip rule del pref 21000 iif wlan1 lookup eth0 2>/dev/null
ip link del wlan1 2>/dev/null
