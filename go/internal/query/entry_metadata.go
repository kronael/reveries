package query

type entryMetadata struct {
	embedding *Embedding
	faces     []Face
	hash      Vector
	date      string
	year      float64
	tags      []string
	text      string
	hasDate   bool
	hasTags   bool
}

// PrepareEntry derives query fields for an immutable generation. The returned
// wrapper shares Raw and Fields with entry; callers must not mutate them.
func PrepareEntry(entry *Entry) *Entry {
	metadata := &entryMetadata{embedding: embeddingOf(entry.Fields), faces: facesOf(entry.Fields), hash: hashOf(entry.Fields)}
	metadata.date, metadata.hasDate = entry.Fields["date"].(string)
	metadata.year, _ = DateField(metadata.date, "year")
	tags, present := entryList(entry.Fields, "tags")
	metadata.hasTags = present
	metadata.tags = make([]string, len(tags))
	for index, tag := range tags {
		metadata.tags[index] = ToLower(tag)
	}
	metadata.text = recognizedText(entry.Fields)
	prepared := *entry
	prepared.metadata = metadata
	return &prepared
}

func (entry *Entry) date() (string, bool) {
	if entry.metadata != nil {
		return entry.metadata.date, entry.metadata.hasDate
	}
	date, found := entry.Fields["date"].(string)
	return date, found
}
