package events

import "time"

type Header struct {
	Type    string `json:"type"`
	Created string `json:"created"`
}

func CreateHeader() Header {
	return CreateHeaderAt(time.Now())
}

func CreateHeaderAt(now time.Time) Header {
	return Header{
		Type:    HeaderType,
		Created: now.UTC().Format("2006-01-02T15:04:05.000Z"),
	}
}
