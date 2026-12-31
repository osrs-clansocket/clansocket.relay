package converters

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
)

const (
	badgeSize   = 320
	IconHeader  = 6
	IconEntry   = 16
	IconMaxSide = 48
	fullSide    = 256
)

type iconImage struct {
	entry []byte
	data  []byte
}

func IconSide(b byte) int {
	if b == 0 {
		return fullSide
	}
	return int(b)
}

func SmallIcon(ico []byte) ([]byte, error) {
	if len(ico) < IconHeader || binary.LittleEndian.Uint16(ico[2:4]) != 1 {
		return nil, errors.New("the source is no icon file")
	}
	count := int(binary.LittleEndian.Uint16(ico[4:6]))
	var kept []iconImage
	for i := range count {
		at := IconHeader + i*IconEntry
		if at+IconEntry > len(ico) {
			return nil, errors.New("the icon directory runs past the file")
		}
		entry := ico[at : at+IconEntry]
		if IconSide(entry[0]) > IconMaxSide {
			continue
		}
		size := int(binary.LittleEndian.Uint32(entry[8:12]))
		offset := int(binary.LittleEndian.Uint32(entry[12:16]))
		if offset+size > len(ico) {
			return nil, errors.New("an icon image runs past the file")
		}
		kept = append(kept, iconImage{entry: entry, data: ico[offset : offset+size]})
	}
	if len(kept) == 0 {
		return nil, errors.New("the icon holds no image of 48 pixels or less")
	}
	var out bytes.Buffer
	out.Write([]byte{0, 0, 1, 0})
	_ = binary.Write(&out, binary.LittleEndian, uint16(len(kept)))
	offset := IconHeader + len(kept)*IconEntry
	for _, k := range kept {
		out.Write(k.entry[:8])
		_ = binary.Write(&out, binary.LittleEndian, uint32(len(k.data)))
		_ = binary.Write(&out, binary.LittleEndian, uint32(offset))
		offset += len(k.data)
	}
	for _, k := range kept {
		out.Write(k.data)
	}
	return out.Bytes(), nil
}

func span(i, length, size int) (int, int) {
	from := i * length / size
	to := (i + 1) * length / size
	if to <= from {
		to = from + 1
	}
	return from, to
}

func scaled(src image.Image, size int) *image.NRGBA {
	bounds := src.Bounds()
	dst := image.NewNRGBA(image.Rect(0, 0, size, size))
	for y := range size {
		y0, y1 := span(y, bounds.Dy(), size)
		for x := range size {
			x0, x1 := span(x, bounds.Dx(), size)
			var r, g, b, a, n uint64
			for sy := y0; sy < y1; sy++ {
				for sx := x0; sx < x1; sx++ {
					cr, cg, cb, ca := src.At(bounds.Min.X+sx, bounds.Min.Y+sy).RGBA()
					r, g, b, a, n = r+uint64(cr), g+uint64(cg), b+uint64(cb), a+uint64(ca), n+1
				}
			}
			dst.Set(x, y, color.RGBA64{R: uint16(r / n), G: uint16(g / n), B: uint16(b / n), A: uint16(a / n)})
		}
	}
	return dst
}

func Badge(source []byte) ([]byte, error) {
	src, err := png.Decode(bytes.NewReader(source))
	if err != nil {
		return nil, fmt.Errorf("the badge does not decode: %w", err)
	}
	var out bytes.Buffer
	encoder := png.Encoder{CompressionLevel: png.BestCompression}
	if err := encoder.Encode(&out, scaled(src, badgeSize)); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}
