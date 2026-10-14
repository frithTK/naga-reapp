package ipa

import (
	"archive/zip"
	"bytes"
	"compress/flate"
	"compress/zlib"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	_ "image/jpeg"
	"image/png"
	"io"
	"path"
	"strings"
)

const MaxIconBytes = 2 << 20
const maxIconSide = 2048

var errIcon = errors.New("не удалось прочитать значок приложения")
var pngSignature = []byte("\x89PNG\r\n\x1a\n")

// ReadIcon only considers the main app's primary icon. Extension and Watch
// icons must never replace the application's logo.
func ReadIcon(ipaPath string) ([]byte, error) {
	info, err := Inspect(ipaPath)
	if err != nil {
		return nil, err
	}
	zr, err := zip.OpenReader(ipaPath)
	if err != nil {
		return nil, errIcon
	}
	defer zr.Close()
	prefix := ""
	for _, f := range zr.File {
		if isMainInfoPlist(f.Name) {
			prefix = path.Dir(f.Name) + "/"
			break
		}
	}
	var best []byte
	bestRank, bestArea := 3, 0
	for _, f := range zr.File {
		if !strings.HasPrefix(f.Name, prefix) || f.UncompressedSize64 > MaxIconBytes {
			continue
		}
		name := strings.TrimPrefix(f.Name, prefix)
		if strings.Contains(name, "/") || !strings.EqualFold(path.Ext(name), ".png") {
			continue
		}
		stem := strings.ToLower(strings.TrimSuffix(name, path.Ext(name)))
		rank := 2
		for _, declared := range info.IconFiles {
			declared = strings.ToLower(strings.TrimSuffix(path.Base(declared), path.Ext(declared)))
			if stem == declared || strings.HasPrefix(stem, declared+"@") || strings.HasPrefix(stem, declared+"~") {
				rank = 0
				break
			}
		}
		if rank == 2 && !(strings.HasPrefix(stem, "appicon") || strings.HasPrefix(stem, "icon") || strings.HasPrefix(stem, "proicon")) {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			continue
		}
		raw, err := io.ReadAll(io.LimitReader(rc, MaxIconBytes+1))
		rc.Close()
		if err != nil || len(raw) > MaxIconBytes {
			continue
		}
		normal, err := NormalizeIcon(raw)
		if err != nil {
			continue
		}
		config, err := png.DecodeConfig(bytes.NewReader(normal))
		if err != nil {
			continue
		}
		area := config.Width * config.Height
		if rank < bestRank || (rank == bestRank && area > bestArea) {
			best, bestRank, bestArea = normal, rank, area
		}
	}
	if best == nil {
		return nil, errIcon
	}
	return best, nil
}

// NormalizeIcon converts Apple's CgBI PNG (raw DEFLATE, premultiplied BGRA)
// into a normal PNG that Flutter can read. Ordinary PNG/JPEG also get validated.
func NormalizeIcon(raw []byte) ([]byte, error) {
	if len(raw) == 0 || len(raw) > MaxIconBytes {
		return nil, errIcon
	}
	apple := false
	if bytes.HasPrefix(raw, pngSignature) {
		for at := 8; at+12 <= len(raw); {
			n := int64(binary.BigEndian.Uint32(raw[at:]))
			if n > int64(len(raw)-at-12) {
				return nil, errIcon
			}
			if string(raw[at+4:at+8]) == "CgBI" {
				apple = true
				break
			}
			at += int(n) + 12
		}
	}
	if apple {
		return normalizeApplePNG(raw)
	}
	config, format, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil || !validIconSize(config.Width, config.Height) {
		return nil, errIcon
	}
	img, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, errIcon
	}
	if format == "png" {
		return raw, nil
	}
	var output bytes.Buffer
	if err := png.Encode(&output, img); err != nil || output.Len() > MaxIconBytes {
		return nil, errIcon
	}
	return output.Bytes(), nil
}

func validIconSize(width, height int) bool {
	return width > 0 && height > 0 && width <= maxIconSide && height <= maxIconSide
}

func normalizeApplePNG(raw []byte) ([]byte, error) {
	var header, compressed []byte
	ended := false
	for at := 8; at+12 <= len(raw); {
		n := int64(binary.BigEndian.Uint32(raw[at:]))
		if n > int64(len(raw)-at-12) {
			return nil, errIcon
		}
		end := at + int(n) + 8
		if crc32.ChecksumIEEE(raw[at+4:end]) != binary.BigEndian.Uint32(raw[end:]) {
			return nil, errIcon
		}
		switch string(raw[at+4 : at+8]) {
		case "IHDR":
			if header != nil || n != 13 {
				return nil, errIcon
			}
			header = raw[at+8 : end]
		case "IDAT":
			compressed = append(compressed, raw[at+8:end]...)
		case "IEND":
			ended = true
		}
		at = end + 4
	}
	if len(header) != 13 || !ended || header[8] != 8 || (header[9] != 2 && header[9] != 6) ||
		header[10] != 0 || header[11] != 0 || header[12] != 0 {
		return nil, errIcon
	}
	width, height := int(binary.BigEndian.Uint32(header)), int(binary.BigEndian.Uint32(header[4:]))
	if !validIconSize(width, height) {
		return nil, errIcon
	}
	channels := 3
	if header[9] == 6 {
		channels = 4
	}
	expected := int64((width*channels + 1) * height)
	reader := flate.NewReader(bytes.NewReader(compressed))
	filtered, err := io.ReadAll(io.LimitReader(reader, expected+1))
	reader.Close()
	if err != nil || int64(len(filtered)) != expected {
		return nil, errIcon
	}
	var deflated bytes.Buffer
	writer := zlib.NewWriter(&deflated)
	if _, err := writer.Write(filtered); err != nil {
		return nil, errIcon
	}
	if err := writer.Close(); err != nil {
		return nil, errIcon
	}
	var standard bytes.Buffer
	standard.Write(pngSignature)
	writePNGChunk(&standard, "IHDR", header)
	writePNGChunk(&standard, "IDAT", deflated.Bytes())
	writePNGChunk(&standard, "IEND", nil)
	img, err := png.Decode(bytes.NewReader(standard.Bytes()))
	if err != nil {
		return nil, errIcon
	}
	output := image.NewNRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			pixel := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
			pixel.R, pixel.B = pixel.B, pixel.R
			if channels == 4 {
				if pixel.A == 0 {
					pixel.R, pixel.G, pixel.B = 0, 0, 0
				} else {
					unpremultiply := func(v uint8) uint8 { return uint8(min(255, (int(v)*255+int(pixel.A)/2)/int(pixel.A))) }
					pixel.R, pixel.G, pixel.B = unpremultiply(pixel.R), unpremultiply(pixel.G), unpremultiply(pixel.B)
				}
			}
			output.SetNRGBA(x, y, pixel)
		}
	}
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, output); err != nil || encoded.Len() > MaxIconBytes {
		return nil, errIcon
	}
	return encoded.Bytes(), nil
}

func writePNGChunk(output *bytes.Buffer, kind string, body []byte) {
	_ = binary.Write(output, binary.BigEndian, uint32(len(body)))
	output.WriteString(kind)
	output.Write(body)
	crc := crc32.NewIEEE()
	crc.Write([]byte(kind))
	crc.Write(body)
	_ = binary.Write(output, binary.BigEndian, crc.Sum32())
}
