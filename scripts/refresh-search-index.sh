#!/bin/bash
# Script to refresh the video_search_index materialized view
# This script can be used with system cron, Docker, or manually

set -e

# Default values (can be overridden by environment variables)
DB_HOST="${DB_HOST:-localhost}"
DB_PORT="${DB_PORT:-5432}"
DB_NAME="${DB_NAME:-vihi_video_db}"
DB_USER="${DB_USER:-vihi}"
DB_PASSWORD="${DB_PASSWORD:-vihi123}"

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
NC='\033[0m' # No Color

# Logging function
log() {
    echo -e "${GREEN}[$(date +'%Y-%m-%d %H:%M:%S')]${NC} $1"
}

error() {
    echo -e "${RED}[$(date +'%Y-%m-%d %H:%M:%S')] ERROR:${NC} $1" >&2
}

warn() {
    echo -e "${YELLOW}[$(date +'%Y-%m-%d %H:%M:%S')] WARNING:${NC} $1"
}

# Check if psql is available
if ! command -v psql &> /dev/null; then
    error "psql command not found. Please install PostgreSQL client tools."
    exit 1
fi

# Export password for psql
export PGPASSWORD="${DB_PASSWORD}"

log "Starting materialized view refresh..."
log "Database: ${DB_USER}@${DB_HOST}:${DB_PORT}/${DB_NAME}"

# Check database connection
if ! psql -h "${DB_HOST}" -p "${DB_PORT}" -U "${DB_USER}" -d "${DB_NAME}" -c "SELECT 1;" > /dev/null 2>&1; then
    error "Failed to connect to database"
    exit 1
fi

# Check if materialized view exists
VIEW_EXISTS=$(psql -h "${DB_HOST}" -p "${DB_PORT}" -U "${DB_USER}" -d "${DB_NAME}" -tAc \
    "SELECT EXISTS (SELECT 1 FROM pg_matviews WHERE matviewname = 'video_search_index');")

if [ "$VIEW_EXISTS" != "t" ]; then
    error "Materialized view 'video_search_index' does not exist"
    error "Please run the migration: 003_video_search_improvements.up.sql"
    exit 1
fi

# Refresh the materialized view
log "Refreshing materialized view CONCURRENTLY..."
START_TIME=$(date +%s)

if psql -h "${DB_HOST}" -p "${DB_PORT}" -U "${DB_USER}" -d "${DB_NAME}" \
    -c "REFRESH MATERIALIZED VIEW CONCURRENTLY video_search_index;" 2>&1; then
    
    END_TIME=$(date +%s)
    DURATION=$((END_TIME - START_TIME))
    
    log "Materialized view refreshed successfully in ${DURATION} seconds"
    
    # Get view statistics
    ROW_COUNT=$(psql -h "${DB_HOST}" -p "${DB_PORT}" -U "${DB_USER}" -d "${DB_NAME}" -tAc \
        "SELECT COUNT(*) FROM video_search_index;")
    
    log "Materialized view contains ${ROW_COUNT} rows"
    
    exit 0
else
    error "Failed to refresh materialized view"
    exit 1
fi
