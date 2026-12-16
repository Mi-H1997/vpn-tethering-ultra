# команда внутри клиента раздачи
nsenter -t $(cat /data/local/tmp/client.pid) -n -- sh -c "$*"
