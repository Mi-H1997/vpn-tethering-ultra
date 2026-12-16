# Имитация точки доступа: wlan1 (телефон) <-> c0 (клиент в отдельном netns), правила как у netd
svc wifi disable
pkill -f "sleep 999999" 2>/dev/null
nohup unshare -n sleep 999999 >/dev/null 2>&1 &
sleep 1
P=$(pgrep -f "sleep 999999" | head -1); echo $P > /data/local/tmp/client.pid
ip link del wlan1 2>/dev/null
ip link add wlan1 type veth peer name c0
ip link set c0 netns $P
ip addr add 192.168.43.1/24 dev wlan1; ip link set wlan1 up
nsenter -t $P -n -- sh -c 'ip link set lo up; ip addr add 192.168.43.2/24 dev c0; ip link set c0 up; ip route add default via 192.168.43.1'
echo 1 > /proc/sys/net/ipv4/ip_forward
ip route add 192.168.43.0/24 dev wlan1 table local_network 2>/dev/null
ip rule add pref 21000 iif wlan1 lookup eth0
iptables -t nat -A tetherctrl_nat_POSTROUTING -o eth0 -j MASQUERADE
iptables -I tetherctrl_FORWARD 1 -i wlan1 -o eth0 -j ACCEPT
iptables -I tetherctrl_FORWARD 1 -i eth0 -o wlan1 -m state --state ESTABLISHED,RELATED -j ACCEPT
echo "client pid $P"
