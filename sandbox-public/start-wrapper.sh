#!/bin/sh
cd /home/container || exit 1
(
  trap '' HUP
  while true; do
    ./rootfs/opt/zimiproxy/zimiproxy-public -config ./rootfs/opt/zimiproxy/config.json >> ./rootfs/root/zimiproxy-public.log 2>&1
    sleep 3
  done
) </dev/null &
exec ./.sandbox/start.sh
