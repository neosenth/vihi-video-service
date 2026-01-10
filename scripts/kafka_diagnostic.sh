#!/bin/bash

echo "======================================="
echo "KAFKA DIAGNOSTIC REPORT"
echo "======================================="
echo ""

echo "1. Kafka Container Status:"
docker ps | grep kafka
echo ""

echo "2. Kafka Topics:"
docker exec vihi-kafka kafka-topics --list --bootstrap-server localhost:9092
echo ""

echo "3. video-processing Topic Details:"
docker exec vihi-kafka kafka-topics --describe --topic video-processing --bootstrap-server localhost:9092
echo ""

echo "4. video-status Topic Details:"
docker exec vihi-kafka kafka-topics --describe --topic video-status --bootstrap-server localhost:9092
echo ""

echo "5. Messages in video-processing topic:"
docker exec vihi-kafka kafka-run-class kafka.tools.GetOffsetShell \
  --broker-list localhost:9092 \
  --topic video-processing
echo ""

echo "6. Recent messages from video-processing (last 5):"
docker exec vihi-kafka kafka-console-consumer \
  --bootstrap-server localhost:9092 \
  --topic video-processing \
  --from-beginning \
  --max-messages 5 \
  --timeout-ms 3000 2>&1 | grep -v "ERROR\|Processed a total" || echo "No messages or timeout"
echo ""

echo "7. Consumer Groups:"
docker exec vihi-kafka kafka-consumer-groups --list --bootstrap-server localhost:9092
echo ""

echo "======================================="
echo "DIAGNOSIS COMPLETE"
echo "======================================="
