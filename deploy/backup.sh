#!/bin/sh
# 每天备份数据库，保留 14 天。加到 crontab：
#   0 4 * * * cd /path/to/gamedl-platform/deploy && ./backup.sh >> backups/backup.log 2>&1
# 备份文件最好再同步到 OSS 等异地存储。
#
# 备份失败（数据库没起来、磁盘满、导出中断）时不会留下半截文件，脚本以非 0 退出，
# 并且在 .env 配了 ALERT_WEBHOOK 时往告警群发一条“数据库备份失败”。
# 环境变量 KEEP_DAYS 可以改保留天数。
set -eu
cd "$(dirname "$0")"
mkdir -p backups
keep="${KEEP_DAYS:-14}"
name="gameplatform-$(date +%Y%m%d-%H%M%S).sql.gz"
tmp="backups/.$name.part"

# 往告警群发一条消息（和后端告警同一个群，同一个关键词“告警”）
alert() {
  hook=$(sed -n 's/^ALERT_WEBHOOK=//p' .env 2>/dev/null | tail -n 1 | tr -d '"'"'"'\r')
  [ -n "$hook" ] || return 0
  command -v curl >/dev/null 2>&1 || { echo "没有 curl，告警没发出去"; return 0; }
  # 去掉引号和反斜杠，免得拼出来的 JSON 不合法
  why=$(printf '%s' "$1" | tr -d '"\\')
  text="【平台告警】\n数据库备份失败：$why\n服务器：$(hostname)，见 deploy/backups/backup.log"
  case "$hook" in
    *feishu.cn/*|*larksuite.com/*) body="{\"msg_type\":\"text\",\"content\":{\"text\":\"$text\"}}" ;;
    *) body="{\"msgtype\":\"text\",\"text\":{\"content\":\"$text\"}}" ;;
  esac
  curl -fsS -m 10 -H 'Content-Type: application/json' -d "$body" "$hook" >/dev/null || echo "告警没发出去"
}

fail() {
  rm -f "$tmp" backups/.dump.err backups/.dump.rc
  echo "$(date) backup FAILED: $1"
  alert "$1"
  exit 1
}

# sh 没有 pipefail：mysqldump 失败时 gzip 照样成功，所以把 mysqldump 的退出码单独记到文件里
# （写成 && || 是因为 set -e 会让失败的命令直接退出，来不及记退出码）
{ docker compose exec -T mysql sh -c 'MYSQL_PWD="$MYSQL_ROOT_PASSWORD" mysqldump -uroot --single-transaction --routines --triggers gameplatform' 2>backups/.dump.err \
  && echo 0 > backups/.dump.rc || echo $? > backups/.dump.rc; } | gzip > "$tmp"
rc=$(cat backups/.dump.rc)
if [ "$rc" != 0 ]; then
  fail "mysqldump 退出码 $rc：$(head -n 3 backups/.dump.err | tr '\n' ' ')"
fi
rm -f backups/.dump.err backups/.dump.rc
gzip -t "$tmp" 2>/dev/null || fail "压缩文件损坏（磁盘满了？）"
# mysqldump 正常结束时最后一行是 “-- Dump completed on ...”，没有就是导出中途断了
gunzip -c "$tmp" | tail -n 1 | grep -q '^-- Dump completed' || fail "导出不完整"
mv "$tmp" "backups/$name"

find backups -name 'gameplatform-*.sql.gz' -mtime +"$keep" -delete
find backups -name '.*.part' -mtime +1 -delete
echo "$(date) backup ok: backups/$name ($(du -h "backups/$name" | cut -f1))"
