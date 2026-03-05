#!/bin/bash

echo "==================================="
echo "Checking NATS JetStream Subjects"
echo "==================================="
echo ""

NATS_SERVER="${NATS_SERVERS:-nats://localhost:4222}"
NATS_AUTH_TOKEN="${NATS_AUTH_TOKEN:-}"
echo "1. Listing JetStream streams..."
docker exec vihi-nats nats --server "$NATS_SERVER" --token "$NATS_AUTH_TOKEN" stream ls
echo ""

echo "2. Checking VIDEO_EVENTS stream..."
STREAM_EXISTS=$(docker exec vihi-nats nats --server "$NATS_SERVER" --token "$NATS_AUTH_TOKEN" stream info VIDEO_EVENTS >/dev/null 2>&1 && echo "yes" || true)

if [ -z "$STREAM_EXISTS" ]; then
    echo "❌ Stream VIDEO_EVENTS does not exist"
    echo ""
    echo "Creating stream VIDEO_EVENTS..."
    docker exec vihi-nats nats --server "$NATS_SERVER" --token "$NATS_AUTH_TOKEN" stream add VIDEO_EVENTS --subjects "vihi.video.lifecycle.events.v1" "vihi.video.processing.events.v1" --storage file --retention limits --defaults >/dev/null
else
    echo "✅ Stream VIDEO_EVENTS exists"
fi
echo ""

echo "3. Checking message count for vihi.video.lifecycle.events.v1..."
MSG_COUNT=$(docker exec vihi-nats nats --server "$NATS_SERVER" --token "$NATS_AUTH_TOKEN" stream view VIDEO_EVENTS --subject "vihi.video.lifecycle.events.v1" --count 1 2>/dev/null | wc -l | tr -d ' ')

if [ -z "$MSG_COUNT" ] || [ "$MSG_COUNT" = "0" ]; then
    echo "❌ No messages in lifecycle subject"
else
    echo "✅ Found messages in lifecycle subject"
fi
echo ""

echo "4. Reading latest messages (last 5) from lifecycle subject..."
docker exec vihi-nats nats --server "$NATS_SERVER" --token "$NATS_AUTH_TOKEN" stream view VIDEO_EVENTS --subject "vihi.video.lifecycle.events.v1" --count 5 2>/dev/null || echo "No messages to read"
echo ""

echo "5. Checking processing subject sample..."
docker exec vihi-nats nats --server "$NATS_SERVER" --token "$NATS_AUTH_TOKEN" stream view VIDEO_EVENTS --subject "vihi.video.processing.events.v1" --count 1 >/dev/null 2>&1 && \
  echo "✅ Processing subject has data" || echo "⚠️  No processing subject data yet"

echo ""

echo "==================================="
echo "NATS Check Complete"
echo "==================================="
