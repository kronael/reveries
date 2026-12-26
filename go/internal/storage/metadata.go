package storage

import (
	"encoding/json"
)

type Metadata struct {
	object rawObject
}

func NewMetadata() Metadata {
	return Metadata{object: rawObject{indices: make(map[string]int)}}
}

func (metadata *Metadata) Set(name string, value json.RawMessage) error {
	value, err := compactRaw(value)
	if err != nil {
		return err
	}
	metadata.object.set(name, value)
	return nil
}

func (metadata Metadata) Get(name string) (json.RawMessage, bool) {
	return metadata.object.get(name)
}

func (metadata Metadata) Names() []string {
	return metadata.object.names()
}

func (metadata Metadata) MarshalJSON() ([]byte, error) {
	if metadata.object.indices == nil {
		return []byte("{}"), nil
	}
	return metadata.object.marshalJSON()
}

func (metadata *Metadata) UnmarshalJSON(data []byte) error {
	object, err := parseRawObject(data)
	if err != nil {
		return err
	}
	metadata.object = object
	return nil
}
