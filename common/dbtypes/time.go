package dbtypes

import (
	"database/sql"
	"encoding/json"
	"time"
)

// NullTime 是可为 NULL 的时间列。与 sql.NullTime 相同，但 JSON 输出为时间字符串或 null，可以直接返回给前端。
type NullTime struct{ sql.NullTime }

// TimeOf 把可选时间转成 NullTime，nil 对应 NULL。时间统一存为 UTC。
func TimeOf(t *time.Time) NullTime {
	if t == nil {
		return NullTime{}
	}
	return NullTime{sql.NullTime{Time: t.UTC(), Valid: true}}
}

// Ptr 返回时间指针，NULL 时为 nil。
func (n NullTime) Ptr() *time.Time {
	if !n.Valid {
		return nil
	}
	return &n.Time
}

func (n NullTime) MarshalJSON() ([]byte, error) {
	return json.Marshal(n.Ptr())
}
