#!/bin/sh
# Usage: sh verify.sh [order-service URL] [rounds]
# 用法：sh verify.sh [订单服务地址] [轮数]
set -eu

base=${1:-http://127.0.0.1:${ORDER_PORT:-9811}}
rounds=${2:-1}
case "$rounds" in
    ''|*[!0-9]*|0*) echo "rounds must be a positive integer" >&2; exit 2 ;;
esac

check() {
    if command -v curl >/dev/null; then
        got=$(curl -fsS --max-time 8 -H "X-Request-Id: $id" "$base/$1")
    else
        got=$(wget -q -T 8 -O - --header "X-Request-Id: $id" "$base/$1")
    fi
    if [ "$got" != "$2" ]; then
        echo "GET /$1 expected $2, got $got" >&2
        exit 1
    fi
}

i=1
while [ "$i" -le "$rounds" ]; do
    id="sync-$$-$i"
    check livez ok
    check readyz ready
    check orders/42/user "{\"id\":42,\"requestId\":\"$id\"}"
    id="async-$$-$i"
    check async/42 "{\"id\":42,\"requestId\":\"$id\"}"
    echo "Round $i passed"
    i=$((i + 1))
    if [ "$i" -le "$rounds" ]; then sleep 1; fi
done
