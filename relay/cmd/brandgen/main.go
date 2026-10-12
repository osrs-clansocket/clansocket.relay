package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
)

const (
	iconSource  = "../clansocket-silver.ico"
	badgeSource = "../clansocket-silver-badge.png"
	iconPath    = "web/assets/favicon.ico"
	badgePath   = "web/assets/badge.png"
	badgeSize   = 320
	iconHeader  = 6
	iconEntry   = 16
	iconMaxSide = 48
	fullSide    = 256
)

type iconImage struct {
	entry []byte
	data  []byte
}

func side(b byte) int {
	if b == 0 {
		return fullSide
	}
	return int(b)
}

func smallIcon(ico []byte) ([]byte, error) {
	if len(ico) < iconHeader || binary.LittleEndian.Uint16(ico[2:4]) != 1 {
		return nil, errors.New("the source is no icon file")
	}
	count := int(binary.LittleEndian.Uint16(ico[4:6]))
	var kept []iconImage
	for i := range count {
		at := iconHeader + i*iconEntry
		if at+iconEntry > len(ico) {
			return nil, errors.New("the icon directory runs past the file")
		}
		entry := ico[at : at+iconEntry]
		if side(entry[0]) > iconMaxSide {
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
	offset := iconHeader + len(kept)*iconEntry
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

func badge(source []byte) ([]byte, error) {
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

type asset struct {
	source string
	target string
	derive func([]byte) ([]byte, error)
}

var assets = []asset{
	{iconSource, iconPath, smallIcon},
	{badgeSource, badgePath, badge},
}

func derived(a asset) ([]byte, error) {
	source, err := os.ReadFile(a.source)
	if err != nil {
		return nil, err
	}
	return a.derive(source)
}

func main() {
	for _, a := range assets {
		data, err := derived(a)
		if err != nil {
			fmt.Fprintf(os.Stderr, "brandgen: %s: %v\n", a.source, err)
			os.Exit(1)
		}
		if err := os.WriteFile(a.target, data, 0o644); err != nil {
			fmt.Fprintf(os.Stderr, "brandgen: %s: %v\n", a.target, err)
			os.Exit(1)
		}
		fmt.Println("wrote", a.target)
	}
}
