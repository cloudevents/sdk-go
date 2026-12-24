#!/usr/bin/env bash

# Run the services needed by the integration tests in the local docker install,
# and wait until each one answers on its port. CI starts them the same way.
# Starting again replaces the containers a previous run left behind.

set -o errexit
set -o nounset
set -o pipefail

# The label marks containers this script owns, so cleanup never touches a
# contributor's own broker that happens to share a name.
PREFIX=cloudevents-sdk-go-
LABEL=io.cloudevents.sdk-go.integration=true

owned=$(docker ps -aq --filter "label=$LABEL")
if [[ -n "$owned" ]]; then
	# shellcheck disable=SC2086 # one container id per word
	docker rm -f $owned >/dev/null
fi
if [[ "${1:-}" == "stop" ]]; then
	exit 0
fi

# start NAME DOCKER_RUN_ARGS : Start a docker container
start() {
	local name=$1
	shift
	docker run --name "$PREFIX$name" --label "$LABEL" -dti "$@"
}

# Kafka
start kafka -e ADV_HOST=localhost -p 9091:9091 -p 9092:9092 \
	lensesio/fast-data-dev

# Kafka for protocol/kafka_confluent, which dials 9192
start kafka_confluent -p 9192:9192 \
	-e KAFKA_ADVERTISED_LISTENERS='PLAINTEXT://localhost:29192,PLAINTEXT_HOST://localhost:9192' \
	-e KAFKA_CONTROLLER_QUORUM_VOTERS='1@localhost:29193' \
	-e KAFKA_LISTENERS='PLAINTEXT://localhost:29192,CONTROLLER://localhost:29193,PLAINTEXT_HOST://0.0.0.0:9192' \
	confluentinc/confluent-local:7.6.0

# NATS
start nats -p 4222:4222 nats-streaming:0.22.1

# NATS JetStream: the tests dial 4223; NATS listens on 4222 inside the container.
start nats_jetstream -p 4223:4222 nats:2.12.0 -js

# AMQP
start amqp -e QDROUTERD_CONFIG_OPTIONS='
  router {
    mode: standalone
    id: ZTg2NDQ0N2Q1YjU1OGE1N2NkNzY4NDFk
    workerThreads: 4
  }
  log {
    module: DEFAULT
    enable: trace+
    timestamp: true
  }
  listener {
    role: normal
    host: 0.0.0.0
    port: amqp
    saslMechanisms: ANONYMOUS
  }' -p 5672:5672 scholzj/qpid-dispatch

# MQTT
start mqtt -p 1883:1883 eclipse-mosquitto:1.6

# answers PORT PAYLOAD: send PAYLOAD (printf escapes) and succeed if one byte comes back.
# A bare connect is no signal: docker's port proxy accepts before the broker listens.
answers() {
	(
		exec 3<>"/dev/tcp/127.0.0.1/$1" || exit 1
		printf "$2" >&3
		IFS= read -r -t 3 -n 1 _ <&3
	) 2>/dev/null
}

# Kafka ApiVersions v0, AMQP 1.0 protocol header, MQTT 3.1.1 CONNECT. NATS speaks first.
KAFKA_PROBE='\x00\x00\x00\x0a\x00\x12\x00\x00\x00\x00\x00\x01\xff\xff'
PROBES=(
	"kafka 9092 $KAFKA_PROBE"
	"kafka_confluent 9192 $KAFKA_PROBE"
	"nats 4222 "
	"nats_jetstream 4223 "
	"amqp 5672 AMQP\x00\x01\x00\x00"
	"mqtt 1883 \x10\x0c\x00\x04MQTT\x04\x02\x00\x3c\x00\x00"
)

deadline=$((SECONDS + 300))
for probe in "${PROBES[@]}"; do
	read -r name port payload <<<"$probe" || true
	until answers "$port" "${payload:-}"; do
		if ((SECONDS > deadline)); then
			echo "$name did not answer on port $port; last log lines:" >&2
			docker logs --tail 50 "$PREFIX$name" >&2 || true
			exit 1
		fi
		sleep 2
	done
	echo "$name is up on port $port"
done
