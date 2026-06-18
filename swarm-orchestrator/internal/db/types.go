package db

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
)

// StringSlice is a GORM-compatible JSON-serialized string slice.
type StringSlice []string

func (s StringSlice) Value() (driver.Value, error) {
	b, err := json.Marshal(s)
	return string(b), err
}

func (s *StringSlice) Scan(value interface{}) error {
	bytes, ok := value.(string)
	if !ok {
		return fmt.Errorf("cannot scan type %T into StringSlice", value)
	}
	return json.Unmarshal([]byte(bytes), s)
}
