package gitstore

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
)

func TestReadBlobsChecksBinaryPrefix(t *testing.T) {
	ids := []string{
		strings.Repeat("1", 40),
		strings.Repeat("2", 40),
		strings.Repeat("3", 40),
	}
	nulInsideProbe := append(bytes.Repeat([]byte{'x'}, binaryProbeBytes-1), 0, 'x')
	nulAfterProbe := append(bytes.Repeat([]byte{'x'}, binaryProbeBytes), 0)
	contents := [][]byte{nil, nulInsideProbe, nulAfterProbe}
	var output bytes.Buffer
	for i, id := range ids {
		fmt.Fprintf(&output, "%s blob %d\n", id, len(contents[i]))
		output.Write(contents[i])
		output.WriteByte('\n')
	}
	blobs := make(map[string]blobMetadata)
	if err := readBlobs(&output, ids, blobs); err != nil {
		t.Fatal(err)
	}
	for i, id := range ids {
		want := blobMetadata{size: int64(len(contents[i])), binary: i == 1}
		if got := blobs[id]; got != want {
			t.Errorf("blob %s has metadata %+v, want %+v", id, got, want)
		}
	}
}

func TestReadBlobsRejectsTruncatedBlob(t *testing.T) {
	id := strings.Repeat("1", 40)
	output := strings.NewReader(id + " blob 15\nshort\n")
	if err := readBlobs(output, []string{id}, make(map[string]blobMetadata)); err == nil {
		t.Fatal("truncated cat-file output passed validation")
	}
}
