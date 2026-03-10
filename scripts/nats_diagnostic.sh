#!/bin/bash

echo "======================================="
echo "NATS DIAGNOSTIC REPORT"
echo "======================================="
echo ""

NATS_SERVER="${NATS_SERVERS:-nats://localhost:4222}"
NATS_AUTH_TOKEN="${NATS_AUTH_TOKEN:-}"
echo "1. NATS Container Status:"
docker ps | grep nats
echo ""

echo "2. JetStream Streams:"
docker exec vihi-nats nats --server "$NATS_SERVER" --user "$NATS_AUTH_TOKEN" stream ls
echo ""

echo "3. VIDEO_EVENTS Stream Details:"
docker exec vihi-nats nats --server "$NATS_SERVER" --user "$NATS_AUTH_TOKEN" stream info VIDEO_EVENTS
echo ""

echo "4. Sample lifecycle messages:"
docker exec vihi-nats nats --server "$NATS_SERVER" --user "$NATS_AUTH_TOKEN" stream view VIDEO_EVENTS --subject "vihi.video.lifecycle.events.v1" --count 5
echo ""

echo "5. Sample processing messages:"
docker exec vihi-nats nats --server "$NATS_SERVER" --user "$NATS_AUTH_TOKEN" stream view VIDEO_EVENTS --subject "vihi.video.processing.events.v1" --count 5
echo ""

echo "6. Consumer details (vihi-video-worker durable):"
docker exec vihi-nats nats --server "$NATS_SERVER" --user "$NATS_AUTH_TOKEN" consumer info VIDEO_EVENTS vihi-video-worker || echo "Consumer not found"
echo ""

echo "7. NATS server check:"
docker exec vihi-nats nats --server "$NATS_SERVER" --user "$NATS_AUTH_TOKEN" server check jetstream
echo ""

echo "======================================="
echo "DIAGNOSIS COMPLETE"
echo "======================================="
