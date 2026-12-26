package events

import (
	"time"

	"github.com/kronael/reveries/go/internal/common"
)

type Header struct {
	Type    string `json:"type"`
	Created string `json:"created"`
}

func CreateHeaderAt(now time.Time) Header {
	return Header{
		Type:    HeaderType,
		Created: common.ISOTime(now),
	}
}
