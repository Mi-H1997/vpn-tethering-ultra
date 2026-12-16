# Проверка с самого телефона от имени приложения (uid 2000 shell): DNS через netd и HTTPS
t0=$(cut -d" " -f1 /proc/uptime)
out=$(su 2000,2000,3003 sh -c "timeout 8 ping -c1 -W2 www.google.com" 2>&1 | head -1 | cut -c1-90)
t1=$(cut -d" " -f1 /proc/uptime)
echo "phone app DNS: ${out:-FAIL} ($(echo "$t0 $t1" | awk '{printf "%.1fs", $2-$1}'))"
echo "phone app HTTPS: $(su 2000,2000,3003 sh -c '/data/local/tmp/curl -sS -m8 -o /dev/null -w %{http_code} https://www.google.com/generate_204' 2>&1 | tail -1)"
