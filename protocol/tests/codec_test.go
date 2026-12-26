// Package protocol_test — tests/codec_test.go
//
// Codec round trip of every message against testdata/ (doc 09 §6), framing
// limits, version negotiation and a server round trip with Waiting and
// ImagesNeeded frames.
package protocol_test

import (
	"bytes"
	"flag"
	"os"
	"path/filepath"
	"testing"

	"google.golang.org/protobuf/proto"

	. "github.com/virtual-db/vdb-mysql-storage/protocol"
)

var update = flag.Bool("update", false, "rewrite the golden files")

func TestGoldenFrames(t *testing.T) {
	for _, g := range Goldens() {
		var buf bytes.Buffer
		if err := Encode(&buf, g.Op, g.Msg); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join("..", "testdata", g.Name+".bin")
		if *update {
			if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
				t.Fatal(err)
			}
			continue
		}
		want, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("%s: %v (run go test ./protocol/tests -update)", g.Name, err)
		}
		if !bytes.Equal(buf.Bytes(), want) {
			t.Fatalf("%s: frame differs from its golden file", g.Name)
		}
		op, body, err := ReadFrame(bytes.NewReader(want))
		if err != nil || op != g.Op {
			t.Fatalf("%s: read back op %s err %v", g.Name, op, err)
		}
		m := g.Msg.ProtoReflect().New().Interface()
		if err := Decode(body, m); err != nil || !proto.Equal(m, g.Msg) {
			t.Fatalf("%s: round trip differs", g.Name)
		}
	}
}

func TestFrameLimit(t *testing.T) {
	hdr := []byte{0x10, 0xff, 0xff, 0xff, 0x7f}
	if _, _, err := ReadFrame(bytes.NewReader(hdr)); err != ErrTooLarge {
		t.Fatalf("want ErrTooLarge, got %v", err)
	}
}

func TestVersions(t *testing.T) {
	if !Accepts(Version) || Accepts(Version+1) || Accepts(0) {
		t.Fatal("version range")
	}
}
