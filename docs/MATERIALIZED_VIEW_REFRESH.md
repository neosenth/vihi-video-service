# Materialized View Refresh Guide

This guide explains how to set up automatic refresh for the `video_search_index` materialized view.

## Overview

The `video_search_index` materialized view combines video descriptions with hashtags for fast full-text search. It needs periodic refresh to stay up-to-date with new videos and changes.

**Refresh Frequency Recommendation:**
- **Production**: Every 5-15 minutes
- **Development**: Every 10-30 minutes
- **Low Traffic**: Every hour

## Why Refresh?

Materialized views are **snapshots** of data at a point in time. They don't automatically update when underlying data changes. Regular refresh ensures search results include:
- New videos
- Updated video descriptions
- New hashtag associations
- Deleted videos (removed from index)

## Refresh Methods

### Option 1: Kubernetes CronJob (Recommended for Production)

**Best for:** Kubernetes deployments

#### Setup

1. **Apply the CronJob:**
   ```bash
   kubectl apply -f k8s/cronjob-refresh-search-index.yaml
   ```

2. **Verify it's running:**
   ```bash
   kubectl get cronjobs -n vihi
   kubectl get jobs -n vihi
   ```

3. **Check logs:**
   ```bash
   # Get the latest job
   JOB=$(kubectl get jobs -n vihi -l component=maintenance --sort-by=.metadata.creationTimestamp -o name | tail -1)
   kubectl logs -n vihi $JOB
   ```

#### Customize Schedule

Edit `k8s/cronjob-refresh-search-index.yaml`:

```yaml
spec:
  schedule: "*/10 * * * *"  # Every 10 minutes
  # schedule: "0 */1 * * *"  # Every hour
  # schedule: "0 0 * * *"    # Daily at midnight
```

**Cron Schedule Format:**
```
┌───────────── minute (0 - 59)
│ ┌───────────── hour (0 - 23)
│ │ ┌───────────── day of month (1 - 31)
│ │ │ ┌───────────── month (1 - 12)
│ │ │ │ ┌───────────── day of week (0 - 6) (Sunday to Saturday)
│ │ │ │ │
* * * * *
```

#### Monitor

```bash
# Watch CronJob status
kubectl get cronjobs -n vihi -w

# Check job history
kubectl get jobs -n vihi -l component=maintenance

# View recent logs
kubectl logs -n vihi -l component=maintenance --tail=50
```

---

### Option 2: Docker Compose Cron

**Best for:** Docker Compose deployments

#### Setup

1. **Make script executable:**
   ```bash
   chmod +x scripts/refresh-search-index.sh
   ```

2. **Start the cron service:**
   ```bash
   docker-compose -f docker-compose.cron.yml up -d
   ```

3. **Check logs:**
   ```bash
   docker-compose -f docker-compose.cron.yml logs -f video-search-refresh
   ```

#### Customize Schedule

Edit `docker-compose.cron.yml` and change the cron expression:
```yaml
command: >
  sh -c "
    echo '*/10 * * * * /usr/local/bin/refresh-search-index.sh' | crontab - &&
    crond -f -l 2
  "
```

**Alternative: Simple Loop (More Reliable)**

If cron doesn't work well in your Docker setup, use a simple loop:
```yaml
command: >
  sh -c "
    chmod +x /usr/local/bin/refresh-search-index.sh &&
    while true; do
      /usr/local/bin/refresh-search-index.sh
      sleep 600  # 10 minutes
    done
  "
```

---

### Option 3: System Cron (Linux/macOS)

**Best for:** Bare metal servers, VMs, or when you have direct server access

#### Setup

1. **Make script executable:**
   ```bash
   chmod +x scripts/refresh-search-index.sh
   ```

2. **Set environment variables:**
   ```bash
   # Add to ~/.bashrc or ~/.zshrc
   export DB_HOST=localhost
   export DB_PORT=5432
   export DB_NAME=vihi_video_db
   export DB_USER=vihi
   export DB_PASSWORD=vihi123
   ```

3. **Add to crontab:**
   ```bash
   crontab -e
   ```

   Add this line (refresh every 10 minutes):
   ```cron
   */10 * * * * /path/to/vihi-video-service/scripts/refresh-search-index.sh >> /var/log/video-search-refresh.log 2>&1
   ```

   Or with environment variables:
   ```cron
   */10 * * * * DB_HOST=localhost DB_PORT=5432 DB_NAME=vihi_video_db DB_USER=vihi DB_PASSWORD=vihi123 /path/to/vihi-video-service/scripts/refresh-search-index.sh >> /var/log/video-search-refresh.log 2>&1
   ```

4. **Verify:**
   ```bash
   crontab -l
   tail -f /var/log/video-search-refresh.log
   ```

---

### Option 4: Application-Level Refresh (Go Service)

**Best for:** When you want refresh triggered by application events

#### Implementation

Add to `vihi-video-service/internal/service/video.go`:

```go
// RefreshSearchIndex refreshes the video search materialized view
func (s *VideoService) RefreshSearchIndex(ctx context.Context) error {
    _, err := s.videoRepo.db.ExecContext(ctx, 
        "REFRESH MATERIALIZED VIEW CONCURRENTLY video_search_index")
    if err != nil {
        return fmt.Errorf("failed to refresh search index: %w", err)
    }
    return nil
}
```

#### Usage

**After video updates:**
```go
func (s *VideoService) CreateVideo(ctx context.Context, ...) {
    // ... create video ...
    
    // Async refresh (non-blocking)
    go func() {
        if err := s.RefreshSearchIndex(context.Background()); err != nil {
            slog.Warn("Failed to refresh search index", "error", err)
        }
    }()
}
```

**Periodic background job:**
```go
// In cmd/server/main.go
go func() {
    ticker := time.NewTicker(10 * time.Minute)
    defer ticker.Stop()
    
    for {
        select {
        case <-ticker.C:
            if err := videoService.RefreshSearchIndex(context.Background()); err != nil {
                slog.Warn("Failed to refresh search index", "error", err)
            }
        case <-ctx.Done():
            return
        }
    }
}()
```

---

## Manual Refresh

You can also refresh manually when needed:

### Using psql

```bash
psql -h localhost -U vihi -d vihi_video_db \
  -c "REFRESH MATERIALIZED VIEW CONCURRENTLY video_search_index;"
```

### Using the Script

```bash
DB_HOST=localhost DB_PORT=5432 DB_NAME=vihi_video_db \
DB_USER=vihi DB_PASSWORD=vihi123 \
./scripts/refresh-search-index.sh
```

---

## Performance Considerations

### CONCURRENTLY vs Non-CONCURRENTLY

**`REFRESH MATERIALIZED VIEW CONCURRENTLY`:**
- ✅ Non-blocking (doesn't lock the view)
- ✅ Allows reads during refresh
- ⚠️ Requires a unique index on the materialized view
- ⚠️ Slightly slower

**`REFRESH MATERIALIZED VIEW` (without CONCURRENTLY):**
- ✅ Faster
- ❌ Blocks all reads during refresh
- ❌ Can cause timeouts in production

**Recommendation:** Always use `CONCURRENTLY` in production.

### Refresh Duration

Monitor how long refreshes take:

```sql
-- Check view size
SELECT COUNT(*) FROM video_search_index;

-- Check last refresh time (if you add a refresh_log table)
SELECT * FROM refresh_log ORDER BY refreshed_at DESC LIMIT 10;
```

**Typical refresh times:**
- < 10,000 videos: < 1 second
- 10,000 - 100,000 videos: 1-5 seconds
- 100,000+ videos: 5-30 seconds

If refreshes take too long:
1. Increase refresh interval
2. Optimize the materialized view query
3. Consider partitioning

---

## Monitoring & Alerts

### Check Refresh Status

```sql
-- Check if view exists and is populated
SELECT 
    schemaname,
    matviewname,
    pg_size_pretty(pg_total_relation_size(schemaname||'.'||matviewname)) as size
FROM pg_matviews
WHERE matviewname = 'video_search_index';
```

### Add Refresh Logging

Create a refresh log table:

```sql
CREATE TABLE IF NOT EXISTS refresh_log (
    id SERIAL PRIMARY KEY,
    refreshed_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    duration_seconds REAL,
    row_count BIGINT,
    success BOOLEAN,
    error_message TEXT
);
```

Update the script to log:

```bash
# In refresh-search-index.sh, after successful refresh:
psql -h "${DB_HOST}" -p "${DB_PORT}" -U "${DB_USER}" -d "${DB_NAME}" <<EOF
INSERT INTO refresh_log (duration_seconds, row_count, success)
VALUES (${DURATION}, ${ROW_COUNT}, true);
EOF
```

### Alerting

Set up alerts for:
- Failed refreshes (check exit code)
- Refresh duration > threshold
- View row count drops significantly

---

## Troubleshooting

### Error: "materialized view does not exist"

**Solution:** Run the migration:
```bash
# Using migrate tool
migrate -path migrations -database "postgres://..." up

# Or manually
psql -d vihi_video_db -f migrations/003_video_search_improvements.up.sql
```

### Error: "cannot refresh materialized view concurrently"

**Cause:** Missing unique index on the materialized view.

**Solution:** The migration should create it, but verify:
```sql
SELECT indexname FROM pg_indexes 
WHERE tablename = 'video_search_index' 
AND indexdef LIKE '%UNIQUE%';
```

If missing:
```sql
CREATE UNIQUE INDEX idx_video_search_index_id ON video_search_index(id);
```

### Error: "database connection failed"

**Solution:** Check:
1. Database is running
2. Connection credentials are correct
3. Network/firewall allows connection
4. Database user has permissions

### Refresh takes too long

**Solutions:**
1. Increase refresh interval
2. Optimize the materialized view query
3. Add more indexes
4. Consider incremental refresh (advanced)

---

## Best Practices

1. ✅ **Always use CONCURRENTLY** in production
2. ✅ **Monitor refresh duration** and adjust schedule
3. ✅ **Set up alerts** for failed refreshes
4. ✅ **Log refresh operations** for debugging
5. ✅ **Test refresh** in staging before production
6. ✅ **Schedule during low traffic** if possible
7. ✅ **Keep refresh interval** based on data change rate

---

## Summary

| Method | Best For | Pros | Cons |
|--------|----------|------|------|
| Kubernetes CronJob | K8s production | Native K8s, easy monitoring | Requires K8s |
| Docker Compose | Docker deployments | Simple, isolated | Requires Docker |
| System Cron | Bare metal/VMs | Direct control | Requires server access |
| Application-level | Event-driven | Integrated with app | Adds complexity |

**Recommendation:** Use Kubernetes CronJob for production K8s deployments, or Docker Compose for Docker deployments.
