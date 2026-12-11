// Package dbtypes 放 sqlc 生成代码用到的自定义列类型。
package dbtypes

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
)

// NullJSON 是可为 NULL 的 JSON 列。NULL 对应长度为 0 的值。
type NullJSON json.RawMessage

func (j *NullJSON) Scan(src any) error {
	switch v := src.(type) {
	case nil:
		*j = nil
	case []byte:
		*j = append((*j)[:0], v...)
	case string:
		*j = NullJSON(v)
	default:
		return fmt.Errorf("dbtypes: cannot scan %T into NullJSON", src)
	}
	return nil
}

func (j NullJSON) Value() (driver.Value, error) {
	if len(j) == 0 {
		return nil, nil
	}
	return []byte(j), nil
}

func (j NullJSON) MarshalJSON() ([]byte, error) {
	if len(j) == 0 {
		return []byte("null"), nil
	}
	return j, nil
}
