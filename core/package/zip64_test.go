package ipa

import (
	"archive/zip"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestZip64HeaderOpens(t *testing.T) {
	path := filepath.Join(t.TempDir(), "huge.ipa")
	if err := os.WriteFile(path, zip64Header(), 0o600); err != nil {
		t.Fatal(err)
	}
	zr, err := zip.OpenReader(path)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "zip") && strings.Contains(err.Error(), "not a valid") {
			t.Fatal(err)
		}
		t.Fatal(err)
	}
	defer zr.Close()
	if len(zr.File) != 1 {
		t.Fatalf("files %d", len(zr.File))
	}
	if zr.File[0].UncompressedSize64 <= 4<<30 {
		t.Fatalf("size %d", zr.File[0].UncompressedSize64)
	}
	if rc, err := zr.File[0].Open(); err == nil {
		rc.Close()
	}
}

func zip64Header() []byte {
	name := "Payload/Demo.app/Info.plist"
	// Local header claims zip64 sizes but the body is absent.
	local := make([]byte, 30+len(name)+4+16)
	binary.LittleEndian.PutUint32(local[0:], 0x04034b50)
	binary.LittleEndian.PutUint16(local[4:], 45)
	binary.LittleEndian.PutUint16(local[8:], 0)
	binary.LittleEndian.PutUint32(local[18:], 0xffffffff)
	binary.LittleEndian.PutUint32(local[22:], 0xffffffff)
	binary.LittleEndian.PutUint16(local[26:], uint16(len(name)))
	binary.LittleEndian.PutUint16(local[28:], 20)
	copy(local[30:], name)
	binary.LittleEndian.PutUint16(local[30+len(name):], 1)
	binary.LittleEndian.PutUint16(local[32+len(name):], 16)
	huge := uint64(5) << 32
	binary.LittleEndian.PutUint64(local[34+len(name):], huge)
	binary.LittleEndian.PutUint64(local[42+len(name):], huge)

	cdOff := uint64(len(local))
	cd := make([]byte, 46+len(name)+4+24)
	binary.LittleEndian.PutUint32(cd[0:], 0x02014b50)
	binary.LittleEndian.PutUint16(cd[4:], 45)
	binary.LittleEndian.PutUint16(cd[6:], 45)
	binary.LittleEndian.PutUint32(cd[20:], 0xffffffff)
	binary.LittleEndian.PutUint32(cd[24:], 0xffffffff)
	binary.LittleEndian.PutUint16(cd[28:], uint16(len(name)))
	binary.LittleEndian.PutUint16(cd[30:], 28)
	binary.LittleEndian.PutUint32(cd[42:], 0xffffffff)
	copy(cd[46:], name)
	extraAt := 46 + len(name)
	binary.LittleEndian.PutUint16(cd[extraAt:], 1)
	binary.LittleEndian.PutUint16(cd[extraAt+2:], 24)
	binary.LittleEndian.PutUint64(cd[extraAt+4:], huge)
	binary.LittleEndian.PutUint64(cd[extraAt+12:], huge)
	binary.LittleEndian.PutUint64(cd[extraAt+20:], 0)

	eocd64Off := cdOff + uint64(len(cd))
	eocd64 := make([]byte, 56)
	binary.LittleEndian.PutUint32(eocd64[0:], 0x06064b50)
	binary.LittleEndian.PutUint64(eocd64[4:], 44)
	binary.LittleEndian.PutUint16(eocd64[12:], 45)
	binary.LittleEndian.PutUint16(eocd64[14:], 45)
	binary.LittleEndian.PutUint64(eocd64[24:], 1)
	binary.LittleEndian.PutUint64(eocd64[32:], 1)
	binary.LittleEndian.PutUint64(eocd64[40:], uint64(len(cd)))
	binary.LittleEndian.PutUint64(eocd64[48:], cdOff)

	loc := make([]byte, 20)
	binary.LittleEndian.PutUint32(loc[0:], 0x07064b50)
	binary.LittleEndian.PutUint64(loc[8:], eocd64Off)
	binary.LittleEndian.PutUint32(loc[16:], 1)

	eocd := make([]byte, 22)
	binary.LittleEndian.PutUint32(eocd[0:], 0x06054b50)
	binary.LittleEndian.PutUint16(eocd[8:], 0xffff)
	binary.LittleEndian.PutUint16(eocd[10:], 0xffff)
	binary.LittleEndian.PutUint32(eocd[12:], 0xffffffff)
	binary.LittleEndian.PutUint32(eocd[16:], 0xffffffff)

	out := append(local, cd...)
	out = append(out, eocd64...)
	out = append(out, loc...)
	out = append(out, eocd...)
	return out
}
