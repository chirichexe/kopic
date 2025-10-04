#!/bin/bash

if [ $# -ne 2 ]; then
  echo "usage: $0 <sec> <loss_percentage>"
  exit 1
fi

DURATION=$1
LOSS=$2

echo "packet loss: ${LOSS}% on eth0 for ${DURATION} seconds started..."
sudo tc qdisc add dev eth0 root netem loss ${LOSS}%

sleep ${DURATION}

echo "packet loss removing..."
sudo tc qdisc del dev eth0 root

echo "*** completed ***"
