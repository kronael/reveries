package storage

import (
	"encoding/json"
	"errors"
)

var ErrUnsafeMetadataKey = errors.New("unsafe metadata key __proto__")

type Metadata struct {
	object rawObject
}

func NewMetadata() Metadata {
	return Metadata{object: rawObject{indices: make(map[string]int)}}
}

func (metadata *Metadata) Set(name string, value json.RawMessage) error {
	if name == "__proto__" {
		return ErrUnsafeMetadataKey
	}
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
	if _, found := object.get("__proto__"); found {
		return ErrUnsafeMetadataKey
	}
	metadata.object = object
	return nil
}
