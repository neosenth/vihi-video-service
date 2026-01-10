#!/bin/bash

echo "==================================="
echo "Checking Kafka Topics and Messages"
echo "==================================="
echo ""

echo "1. Listing all Kafka topics..."
docker exec vihi-kafka kafka-topics --list --bootstrap-server localhost:9092
echo ""

echo "2. Checking 'video-processing' topic..."
TOPIC_EXISTS=$(docker exec vihi-kafka kafka-topics --list --bootstrap-server localhost:9092 | grep "^video-processing$")

if [ -z "$TOPIC_EXISTS" ]; then
    echo "❌ Topic 'video-processing' does not exist"
    echo ""
    echo "Creating topic 'video-processing'..."
    docker exec vihi-kafka kafka-topics --create --topic video-processing --bootstrap-server localhost:9092 --partitions 3 --replication-factor 1
else
    echo "✅ Topic 'video-processing' exists"
fi
echo ""

echo "3. Checking message count in 'video-processing' topic..."
MSG_COUNT=$(docker exec vihi-kafka kafka-run-class kafka.tools.GetOffsetShell --broker-list localhost:9092 --topic video-processing --time -1 2>/dev/null | awk -F ":" '{sum += $3} END {print sum}')

if [ -z "$MSG_COUNT" ] || [ "$MSG_COUNT" = "0" ]; then
    echo "❌ No messages in 'video-processing' topic"
else
    echo "✅ Found $MSG_COUNT messages in 'video-processing' topic"
fi
echo ""

echo "4. Reading latest messages from 'video-processing' topic (last 5)..."
docker exec vihi-kafka kafka-console-consumer --bootstrap-server localhost:9092 --topic video-processing --from-beginning --max-messages 5 --timeout-ms 3000 2>/dev/null || echo "No messages to read"
echo ""

echo "5. Checking 'video-status' topic..."
TOPIC_EXISTS_STATUS=$(docker exec vihi-kafka kafka-topics --list --bootstrap-server localhost:9092 | grep "^video-status$")

if [ -z "$TOPIC_EXISTS_STATUS" ]; then
    echo "❌ Topic 'video-status' does not exist"
    echo ""
    echo "Creating topic 'video-status'..."
    docker exec vihi-kafka kafka-topics --create --topic video-status --bootstrap-server localhost:9092 --partitions 3 --replication-factor 1
else
    echo "✅ Topic 'video-status' exists"
fi
echo ""

echo "==================================="
echo "Kafka Check Complete"
echo "==================================="
