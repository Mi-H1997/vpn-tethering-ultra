UP=eth0; ip -4 addr show eth0 2>/dev/null | grep -q inet || UP=wlan0
P=$(cat /data/local/tmp/client.pid)
ip link add wlan1 type veth peer name c0; ip link set c0 netns $P
ip addr add 192.168.43.1/24 dev wlan1; ip link set wlan1 up
nsenter -t $P -n -- sh -c 'ip addr add 192.168.43.2/24 dev c0; ip link set c0 up; ip route add default via 192.168.43.1'
ip route add 192.168.43.0/24 dev wlan1 table local_network 2>/dev/null
ip rule add pref 21000 iif wlan1 lookup $UP
