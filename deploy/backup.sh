#!/bin/sh
# 每天备份数据库，保留 14 天。加到 crontab：
#   0 4 * * * cd /path/to/gamedl-platform/deploy && ./backup.sh >> backups/backup.log 2>&1
# 备份文件最好再同步到 OSS 等异地存储。
set -eu
cd "$(dirname "$0")"
mkdir -p backups
f="backups/gameplatform-$(date +%Y%m%d-%H%M%S).sql.gz"
docker compose exec -T mysql sh -c 'mysqldump -uroot -p"$MYSQL_ROOT_PASSWORD" --single-transaction --routines --triggers gameplatform' | gzip > "$f"
find backups -name 'gameplatform-*.sql.gz' -mtime +14 -delete
echo "$(date) backup ok: $f"
