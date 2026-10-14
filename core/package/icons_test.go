package ipa

import (
	"archive/zip"
	"bytes"
	"compress/flate"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	plist "howett.net/plist"
)

func appleIconFixture(t *testing.T, filtered []byte, width, height uint32) []byte {
	t.Helper()
	var compressed bytes.Buffer
	w, _ := flate.NewWriter(&compressed, flate.BestSpeed)
	w.Write(filtered)
	w.Close()
	var raw bytes.Buffer
	raw.Write(pngSignature)
	writePNGChunk(&raw, "CgBI", []byte{0x40, 0, 0, 0})
	header := make([]byte, 13)
	binary.BigEndian.PutUint32(header, width)
	binary.BigEndian.PutUint32(header[4:], height)
	header[8], header[9] = 8, 6
	writePNGChunk(&raw, "IHDR", header)
	writePNGChunk(&raw, "IDAT", compressed.Bytes())
	writePNGChunk(&raw, "IEND", nil)
	return raw.Bytes()
}

func TestNormalizeAppleIconColorsAndTransparency(t *testing.T) {
	// Two rows include a Sub-filtered row and an Up-filtered row. These are
	// premultiplied BGRA samples, independent of the normal PNG decoder.
	raw := appleIconFixture(t, []byte{
		1, 10, 20, 40, 128, 246, 236, 216, 128,
		2, 20, 40, 60, 127, 5, 15, 25, 255,
	}, 2, 2)
	normal, err := NormalizeIcon(raw)
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(normal))
	if err != nil {
		t.Fatal(err)
	}
	expected := []color.NRGBA{{80, 40, 20, 128}, {0, 0, 0, 0}, {100, 60, 30, 255}, {25, 15, 5, 255}}
	for i, want := range expected {
		got := color.NRGBAModel.Convert(img.At(i%2, i/2)).(color.NRGBA)
		if got != want {
			t.Errorf("pixel %d: got %+v want %+v", i, got, want)
		}
	}
	if bytes.Contains(normal, []byte("CgBI")) {
		t.Fatal("Apple extension was not removed")
	}
}

func TestNormalizeIconRejectsMalformedAndOversizedImages(t *testing.T) {
	good := appleIconFixture(t, []byte{0, 0, 0, 255, 255}, 1, 1)
	badCRC := append([]byte(nil), good...)
	badCRC[len(badCRC)-1] ^= 1
	for name, raw := range map[string][]byte{
		"crc": badCRC, "truncated": good[:25],
		"dimensions":   appleIconFixture(t, []byte{0}, maxIconSide+1, 1),
		"inflate size": appleIconFixture(t, []byte{0, 1, 2, 3, 4, 5}, 1, 1),
		"not an image": []byte("not an icon"),
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := NormalizeIcon(raw); err == nil {
				t.Fatal("malformed image accepted")
			}
		})
	}
}

func testIconPNG(t *testing.T, side int, pixel color.NRGBA) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, side, side))
	for y := 0; y < side; y++ {
		for x := 0; x < side; x++ {
			img.SetNRGBA(x, y, pixel)
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestReadIconUsesDeclaredPrimaryIconFromMainApp(t *testing.T) {
	folder := t.TempDir()
	filename := filepath.Join(folder, "app.ipa")
	f, err := os.Create(filename)
	if err != nil {
		t.Fatal(err)
	}
	z := zip.NewWriter(f)
	info, err := plist.Marshal(map[string]any{
		"CFBundleIdentifier": "com.naga.logo",
		"CFBundleIcons":      map[string]any{"CFBundlePrimaryIcon": map[string]any{"CFBundleIconFiles": []string{"BrandMark"}}},
	}, plist.BinaryFormat)
	if err != nil {
		t.Fatal(err)
	}
	for name, raw := range map[string][]byte{
		"Payload/Main.app/Info.plist":                      info,
		"Payload/Main.app/BrandMark@2x.png":                testIconPNG(t, 2, color.NRGBA{255, 0, 0, 255}),
		"Payload/Main.app/AppIcon-large.png":               testIconPNG(t, 4, color.NRGBA{0, 255, 0, 255}),
		"Payload/Main.app/Watch/Watch.app/AppIcon.png":     testIconPNG(t, 8, color.NRGBA{0, 0, 255, 255}),
		"Payload/Main.app/PlugIns/Share.appex/AppIcon.png": testIconPNG(t, 8, color.NRGBA{0, 0, 255, 255}),
	} {
		entry, err := z.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		entry.Write(raw)
	}
	z.Close()
	f.Close()
	raw, err := ReadIcon(filename)
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil || img.Bounds().Dx() != 2 || color.NRGBAModel.Convert(img.At(0, 0)).(color.NRGBA).R != 255 {
		t.Fatal("wrong icon selected", err)
	}
}
