#!/bin/sh
# 从 backup.sh 的备份恢复数据库。
#
# 演练（默认，不影响线上）：恢复到另一个库 gameplatform_restore_check，核对几张关键表的行数，然后删掉这个库。
#   ./restore.sh backups/gameplatform-20270101-040000.sql.gz
#
# 真的恢复（会覆盖线上数据库）：先停后端，备份当前库，再导入，最后启动后端。
#   ./restore.sh --live backups/gameplatform-20270101-040000.sql.gz
set -eu
cd "$(dirname "$0")"

live=0
if [ "${1:-}" = "--live" ]; then live=1; shift; fi
file="${1:-}"
[ -n "$file" ] && [ -f "$file" ] || { echo "用法：./restore.sh [--live] backups/gameplatform-xxx.sql.gz"; exit 2; }
gzip -t "$file" || { echo "备份文件损坏：$file"; exit 1; }
gunzip -c "$file" | tail -n 1 | grep -q '^-- Dump completed' || { echo "备份文件不完整：$file"; exit 1; }

# 容器里用 root 执行 mysql；密码走 MYSQL_PWD，不在命令行上出现，也不打印警告
mysql_root() { docker compose exec -T mysql sh -c 'MYSQL_PWD="$MYSQL_ROOT_PASSWORD" exec mysql -uroot "$@"' -- "$@"; }
count() { mysql_root -N -e "SELECT COUNT(*) FROM $1.$2"; }

if [ "$live" = 0 ]; then
  db=gameplatform_restore_check
  mysql_root -e "DROP DATABASE IF EXISTS $db; CREATE DATABASE $db"
  gunzip -c "$file" | mysql_root "$db"
  echo "演练恢复完成，备份里的行数（右边是线上现在的行数）："
  for t in users tenants boost_orders ledger_entries withdrawals; do
    printf '  %-16s %10s  %10s\n' "$t" "$(count $db $t)" "$(count gameplatform $t)"
  done
  mysql_root -e "DROP DATABASE $db"
  echo "已删除演练库 $db。线上数据库没有动。"
  exit 0
fi

printf '要用 %s 覆盖线上数据库吗？恢复期间网站不可用。输入 yes 继续：' "$file"
read -r ok
[ "$ok" = yes ] || { echo "已取消"; exit 1; }
echo "先备份当前数据库……"
./backup.sh
echo "停止后端……"
docker compose stop server
mysql_root -e "DROP DATABASE gameplatform; CREATE DATABASE gameplatform"
echo "导入 $file ……"
if ! gunzip -c "$file" | mysql_root gameplatform; then
  echo "导入失败。后端还停着；恢复前的数据在上面那份备份里，可以用它再恢复一次。"
  exit 1
fi
echo "启动后端……"
docker compose start server
echo "恢复完成。用户 $(count gameplatform users) 个，订单 $(count gameplatform boost_orders) 个。"
