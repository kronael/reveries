package logging

import (
	"bytes"
	"errors"
	"io"
	"reflect"
	"sync"
	"testing"
)

func TestSplitterPreservesCompleteRecords(t *testing.T) {
	t.Parallel()

	splitter, err := NewSplitter([]byte("<=>"))
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := splitter.Next(); ok {
		t.Fatal("new splitter returned a record")
	}
	splitter.Append([]byte("first<="))
	if _, ok := splitter.Next(); ok {
		t.Fatal("partial separator returned a record")
	}
	splitter.Append([]byte(">second<=><=>tail"))
	assertNextLine(t, splitter, "first<=>")
	assertNextLine(t, splitter, "second<=>")
	assertNextLine(t, splitter, "<=>")
	if _, ok := splitter.Next(); ok {
		t.Fatal("unterminated tail returned a record")
	}
	splitter.Append([]byte("-continued<=>"))
	assertNextLine(t, splitter, "tail-continued<=>")
}

func TestSplitterRejectsEmptySeparator(t *testing.T) {
	t.Parallel()

	_, err := NewSplitter(nil)
	if !errors.Is(err, ErrEmptySeparator) {
		t.Fatalf("NewSplitter(nil) error = %v", err)
	}
}

func TestRouterMatchesRawJavaScriptLevelRouting(t *testing.T) {
	t.Parallel()

	router := NewRouter()
	streams := map[Level]*bytes.Buffer{}
	for _, level := range []Level{LevelTrace, LevelInfo, LevelError, LevelFatal} {
		streams[level] = &bytes.Buffer{}
		if err := router.Add(Destination{MinLevel: level, Writer: streams[level]}); err != nil {
			t.Fatal(err)
		}
	}
	lines := [][]byte{
		[]byte("{\"id\":\"trace\",\"level\":10}\n"),
		[]byte("{\"id\":\"info\",\"level\":30}\n"),
		[]byte("{\"id\":\"error\",\"level\":50}\n"),
		[]byte("{\"id\":\"fatal\",\"level\":60}\n"),
		[]byte("not-json\n"),
		[]byte("null\n"),
		[]byte("{\"id\":\"missing\"}\n"),
		[]byte("{\"id\":\"nil\",\"level\":null}\n"),
		[]byte("{\"id\":\"string\",\"level\":\"50\"}\n"),
	}
	for _, line := range lines {
		if err := router.WriteRaw(line); err != nil {
			t.Fatal(err)
		}
	}
	assertBuffer(t, streams[LevelTrace], lines[0], lines[1], lines[2], lines[3], lines[4], lines[5], lines[8])
	assertBuffer(t, streams[LevelInfo], lines[1], lines[2], lines[3], lines[4], lines[5], lines[8])
	assertBuffer(t, streams[LevelError], lines[2], lines[3], lines[8])
	assertBuffer(t, streams[LevelFatal], lines[3])
}

func TestRouterUsesPinoDestinationOrder(t *testing.T) {
	t.Parallel()

	var calls []string
	router := NewRouter()
	for _, destination := range []struct {
		name  string
		level Level
	}{
		{name: "error", level: LevelError},
		{name: "first-info", level: LevelInfo},
		{name: "trace", level: LevelTrace},
		{name: "second-info", level: LevelInfo},
	} {
		writer := namedWriter{name: destination.name, calls: &calls}
		if err := router.Add(Destination{MinLevel: destination.level, Writer: writer}); err != nil {
			t.Fatal(err)
		}
	}
	if err := router.WriteRaw([]byte("{\"level\":50}\n")); err != nil {
		t.Fatal(err)
	}
	want := []string{"trace", "second-info", "first-info", "error"}
	if !reflect.DeepEqual(calls, want) {
		t.Fatalf("destination calls = %#v, want %#v", calls, want)
	}
}

func TestRouterReturnsDestinationErrors(t *testing.T) {
	t.Parallel()

	want := errors.New("write failed")
	router := NewRouter()
	if err := router.Add(Destination{
		MinLevel: LevelInfo,
		Writer:   errorWriter{err: want},
	}); err != nil {
		t.Fatal(err)
	}
	if err := router.WriteRaw([]byte("not-json\n")); !errors.Is(err, want) {
		t.Fatalf("WriteRaw error = %v", err)
	}

	shortRouter := NewRouter()
	if err := shortRouter.Add(Destination{
		MinLevel: LevelInfo,
		Writer:   shortWriter{},
	}); err != nil {
		t.Fatal(err)
	}
	if err := shortRouter.WriteRaw([]byte("null\n")); !errors.Is(err, io.ErrShortWrite) {
		t.Fatalf("short WriteRaw error = %v", err)
	}
}

func TestMergePreservesLinesAndStreamingUTF8(t *testing.T) {
	t.Parallel()

	chunks := [][]byte{
		[]byte("{\"level\":30,\"text\":\""),
		{0xe2},
		{0x82},
		append([]byte{0xac}, []byte("\"}\r\nnot-")...),
		[]byte("json\n{\"level\":null}\nunterminated"),
	}
	reader := &chunkReader{chunks: chunks}
	var output bytes.Buffer
	router := NewRouter()
	if err := router.Add(Destination{MinLevel: LevelInfo, Writer: &output}); err != nil {
		t.Fatal(err)
	}
	if err := router.Merge(reader); err != nil {
		t.Fatal(err)
	}
	want := "{\"level\":30,\"text\":\"€\"}\r\nnot-json\n"
	if output.String() != want {
		t.Fatalf("merged output = %q, want %q", output.String(), want)
	}
}

func TestMergeMatchesNodeInvalidUTF8Replacement(t *testing.T) {
	t.Parallel()

	cases := []struct {
		chunks [][]byte
		want   string
	}{
		{chunks: [][]byte{{0xe2, 0x82}, {'A', '\n'}}, want: "�A\n"},
		{chunks: [][]byte{{0xed, 0xa0, 0x80, '\n'}}, want: "���\n"},
		{chunks: [][]byte{{0x80, 0x80, '\n'}}, want: "��\n"},
		{chunks: [][]byte{{0xf0, 0x9f}, {'A', '\n'}}, want: "�A\n"},
	}
	for _, testCase := range cases {
		var output bytes.Buffer
		router := NewRouter()
		if err := router.Add(Destination{MinLevel: LevelInfo, Writer: &output}); err != nil {
			t.Fatal(err)
		}
		if err := router.Merge(&chunkReader{chunks: testCase.chunks}); err != nil {
			t.Fatal(err)
		}
		if output.String() != testCase.want {
			t.Errorf("merged output = %q, want %q", output.String(), testCase.want)
		}
	}
}

func TestMergeReturnsReadAndWriteErrors(t *testing.T) {
	t.Parallel()

	readFailure := errors.New("read failed")
	router := NewRouter()
	if err := router.Merge(errorReader{err: readFailure}); !errors.Is(err, readFailure) {
		t.Fatalf("Merge read error = %v", err)
	}

	writeFailure := errors.New("write failed")
	if err := router.Add(Destination{
		MinLevel: LevelInfo,
		Writer:   errorWriter{err: writeFailure},
	}); err != nil {
		t.Fatal(err)
	}
	if err := router.Merge(bytes.NewBufferString("not-json\n")); !errors.Is(err, writeFailure) {
		t.Fatalf("Merge write error = %v", err)
	}
}

func TestRouterConcurrentAddAndWrite(t *testing.T) {
	router := NewRouter()
	var group sync.WaitGroup
	for index := 0; index < 8; index++ {
		group.Add(1)
		go func() {
			defer group.Done()
			var output bytes.Buffer
			if err := router.Add(Destination{MinLevel: LevelInfo, Writer: &output}); err != nil {
				t.Error(err)
			}
			if err := router.WriteRaw([]byte("{\"level\":30}\n")); err != nil {
				t.Error(err)
			}
		}()
	}
	group.Wait()
}

func assertNextLine(t *testing.T, splitter *Splitter, expected string) {
	t.Helper()
	line, ok := splitter.Next()
	if !ok || string(line) != expected {
		t.Fatalf("Next() = %q, %v, want %q, true", line, ok, expected)
	}
}

func assertBuffer(t *testing.T, buffer *bytes.Buffer, lines ...[]byte) {
	t.Helper()
	want := bytes.Join(lines, nil)
	if !bytes.Equal(buffer.Bytes(), want) {
		t.Fatalf("buffer = %q, want %q", buffer.Bytes(), want)
	}
}

type namedWriter struct {
	name  string
	calls *[]string
}

func (writer namedWriter) Write(data []byte) (int, error) {
	*writer.calls = append(*writer.calls, writer.name)
	return len(data), nil
}

type errorWriter struct {
	err error
}

func (writer errorWriter) Write([]byte) (int, error) {
	return 0, writer.err
}

type shortWriter struct{}

func (shortWriter) Write(data []byte) (int, error) {
	return len(data) - 1, nil
}

type chunkReader struct {
	chunks [][]byte
	index  int
	offset int
}

func (reader *chunkReader) Read(buffer []byte) (int, error) {
	for reader.index < len(reader.chunks) &&
		reader.offset == len(reader.chunks[reader.index]) {
		reader.index++
		reader.offset = 0
	}
	if reader.index == len(reader.chunks) {
		return 0, io.EOF
	}
	written := copy(buffer, reader.chunks[reader.index][reader.offset:])
	reader.offset += written
	return written, nil
}

type errorReader struct {
	err error
}

func (reader errorReader) Read([]byte) (int, error) {
	return 0, reader.err
}
