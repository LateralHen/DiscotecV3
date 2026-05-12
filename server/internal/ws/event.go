package ws

import (
	"encoding/json"
	"time"
)

type Event struct {
	Seq  uint64          `json:"seq"`
	Type string          `json:"type"`
	TS   time.Time       `json:"ts"`
	Data json.RawMessage `json:"data"`
}
