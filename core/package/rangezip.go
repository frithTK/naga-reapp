package ipa

import (
	"bytes"
	"compress/flate"
	"encoding/binary"
	"errors"
	"io"

	plist "howett.net/plist"
)

const (
	sigLocal   = 0x04034b50
	sigCentral = 0x02014b50
	sigEOCD    = 0x06054b50
	sigZIP64   = 0x06064b50
	sigLoc64   = 0x07064b50
	eocdMin    = 22
	zip64Loc   = 20
	zip64EOCD  = 56
	maxComment = 65535
	zip32Max   = 0xffffffff
	zip16Max   = 0xffff
)

// RangeReader reads a slice of an archive without fetching the rest.
type RangeReader interface {
	Size() int64
	ReadAt(off int64, n int) ([]byte, error)
}

// MinimumOS reads MinimumOSVersion from Payload/*.app/Info.plist via the ZIP tail.
// A missing plist or a short prefix is an error, not an empty "compatible" string.
func MinimumOS(r RangeReader) (string, error) {
	if r == nil || r.Size() < eocdMin {
		return "", errors.New("хвост короче EOCD")
	}
	tailLen := r.Size()
	if tailLen > maxComment+eocdMin {
		tailLen = maxComment + eocdMin
	}
	tail, err := r.ReadAt(r.Size()-tailLen, int(tailLen))
	if err != nil {
		return "", err
	}
	eocd, err := findEOCD(tail, r.Size()-tailLen)
	if err != nil {
		return "", err
	}
	cdSize, cdOff := eocd.cdSize, eocd.cdOff
	if eocd.entries == zip16Max || eocd.cdSize == zip32Max || eocd.cdOff == zip32Max {
		cdSize, cdOff, err = zip64Directory(r, eocd.offset)
		if err != nil {
			return "", err
		}
	}
	cd, err := r.ReadAt(int64(cdOff), int(cdSize))
	if err != nil {
		return "", err
	}
	entry, err := parseCD(cd)
	if err != nil {
		return "", err
	}
	local, err := r.ReadAt(entry.local, 30)
	if err != nil {
		return "", err
	}
	if len(local) < 30 || binary.LittleEndian.Uint32(local) != sigLocal {
		return "", errors.New("битый local header")
	}
	nameLen := int(binary.LittleEndian.Uint16(local[26:]))
	extraLen := int(binary.LittleEndian.Uint16(local[28:]))
	dataOff := entry.local + 30 + int64(nameLen) + int64(extraLen)
	compressed, err := r.ReadAt(dataOff, int(entry.comp))
	if err != nil {
		return "", err
	}
	if entry.flags&1 != 0 {
		return "", errors.New("зашифрованный Info.plist")
	}
	var raw []byte
	switch entry.method {
	case 0:
		raw = compressed
	case 8:
		raw, err = inflate(compressed)
		if err != nil {
			return "", err
		}
	default:
		return "", errors.New("сжатие Info.plist не поддержано")
	}
	var doc map[string]any
	if _, err := plist.Unmarshal(raw, &doc); err != nil {
		return "", err
	}
	s, _ := doc["MinimumOSVersion"].(string)
	if s == "" {
		return "", errors.New("в Info.plist нет MinimumOSVersion")
	}
	return s, nil
}

type eocdRec struct {
	offset  int64
	entries uint64
	cdSize  uint64
	cdOff   uint64
}

func findEOCD(tail []byte, tailStart int64) (eocdRec, error) {
	if len(tail) < eocdMin {
		return eocdRec{}, errors.New("хвост короче EOCD")
	}
	for pos := len(tail) - eocdMin; pos >= 0; pos-- {
		if binary.LittleEndian.Uint32(tail[pos:]) != sigEOCD {
			continue
		}
		commentLen := int(binary.LittleEndian.Uint16(tail[pos+20:]))
		if pos+eocdMin+commentLen != len(tail) {
			continue
		}
		return eocdRec{
			offset:  tailStart + int64(pos),
			entries: uint64(binary.LittleEndian.Uint16(tail[pos+10:])),
			cdSize:  uint64(binary.LittleEndian.Uint32(tail[pos+12:])),
			cdOff:   uint64(binary.LittleEndian.Uint32(tail[pos+16:])),
		}, nil
	}
	return eocdRec{}, errors.New("EOCD не найден")
}

func zip64Directory(r RangeReader, eocdOff int64) (size, off uint64, err error) {
	loc, err := r.ReadAt(eocdOff-zip64Loc, zip64Loc)
	if err != nil {
		return 0, 0, err
	}
	if len(loc) < zip64Loc || binary.LittleEndian.Uint32(loc) != sigLoc64 {
		return 0, 0, errors.New("нет ZIP64 locator")
	}
	eocd64 := int64(binary.LittleEndian.Uint64(loc[8:]))
	rec, err := r.ReadAt(eocd64, zip64EOCD)
	if err != nil {
		return 0, 0, err
	}
	if len(rec) < zip64EOCD || binary.LittleEndian.Uint32(rec) != sigZIP64 {
		return 0, 0, errors.New("нет ZIP64 EOCD")
	}
	return binary.LittleEndian.Uint64(rec[40:]), binary.LittleEndian.Uint64(rec[48:]), nil
}

type cdEntry struct {
	method uint16
	flags  uint16
	comp   uint64
	local  int64
}

func parseCD(cd []byte) (cdEntry, error) {
	pos := 0
	for pos+46 <= len(cd) {
		if binary.LittleEndian.Uint32(cd[pos:]) != sigCentral {
			return cdEntry{}, errors.New("битый central directory")
		}
		flags := binary.LittleEndian.Uint16(cd[pos+8:])
		method := binary.LittleEndian.Uint16(cd[pos+10:])
		nameLen := int(binary.LittleEndian.Uint16(cd[pos+28:]))
		extraLen := int(binary.LittleEndian.Uint16(cd[pos+30:]))
		commentLen := int(binary.LittleEndian.Uint16(cd[pos+32:]))
		if pos+46+nameLen+extraLen+commentLen > len(cd) {
			return cdEntry{}, errors.New("битый central directory")
		}
		name := string(cd[pos+46 : pos+46+nameLen])
		extra := cd[pos+46+nameLen : pos+46+nameLen+extraLen]
		entry := cdEntry{
			method: method,
			flags:  flags,
			comp:   uint64(binary.LittleEndian.Uint32(cd[pos+20:])),
			local:  int64(binary.LittleEndian.Uint32(cd[pos+42:])),
		}
		uncomp := uint64(binary.LittleEndian.Uint32(cd[pos+24:]))
		if entry.comp == zip32Max || uncomp == zip32Max || entry.local == int64(zip32Max) {
			if err := applyZIP64(&entry, &uncomp, extra); err != nil {
				return cdEntry{}, err
			}
		}
		if isInfoPlist(name) {
			return entry, nil
		}
		pos = pos + 46 + nameLen + extraLen + commentLen
	}
	return cdEntry{}, errors.New("Payload/*.app/Info.plist не найден")
}

func applyZIP64(entry *cdEntry, uncomp *uint64, extra []byte) error {
	epos := 0
	for epos+4 <= len(extra) {
		hid := binary.LittleEndian.Uint16(extra[epos:])
		dsz := int(binary.LittleEndian.Uint16(extra[epos+2:]))
		if epos+4+dsz > len(extra) {
			return errors.New("битый ZIP64 extra")
		}
		data := extra[epos+4 : epos+4+dsz]
		if hid == 1 {
			dpos := 0
			if *uncomp == zip32Max {
				if dpos+8 > len(data) {
					return errors.New("битый ZIP64 extra")
				}
				*uncomp = binary.LittleEndian.Uint64(data[dpos:])
				dpos += 8
			}
			if entry.comp == zip32Max {
				if dpos+8 > len(data) {
					return errors.New("битый ZIP64 extra")
				}
				entry.comp = binary.LittleEndian.Uint64(data[dpos:])
				dpos += 8
			}
			if entry.local == int64(zip32Max) {
				if dpos+8 > len(data) {
					return errors.New("битый ZIP64 extra")
				}
				entry.local = int64(binary.LittleEndian.Uint64(data[dpos:]))
			}
			return nil
		}
		epos += 4 + dsz
	}
	return errors.New("нет ZIP64 extra")
}

func isInfoPlist(name string) bool {
	if len(name) < len("Payload/x.app/Info.plist") {
		return false
	}
	if name[:8] != "Payload/" || !bytes.HasSuffix([]byte(name), []byte(".app/Info.plist")) {
		return false
	}
	if bytes.Contains([]byte(name), []byte("Watch/")) {
		return false
	}
	n := 0
	for _, c := range name {
		if c == '/' {
			n++
		}
	}
	return n == 2
}

func inflate(b []byte) ([]byte, error) {
	zr := flate.NewReader(bytes.NewReader(b))
	defer zr.Close()
	return io.ReadAll(zr)
}
