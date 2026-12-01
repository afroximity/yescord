// mkicon builds the Windows .ico files from the PNG logo: the coloured one
// (bypass on, also the program icon) and a grey one (bypass off).
//
//	go run ./tools/mkicon assets/src/discord-2-128.png internal/tray installer
package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	_ "image/png"
	"os"
	"path/filepath"

	"golang.org/x/image/draw"
)

var sizes = []int{16, 20, 24, 32, 40, 48, 64, 128}

func main() {
	if len(os.Args) != 4 {
		fmt.Fprintln(os.Stderr, "usage: mkicon logo.png tray-dir installer-dir")
		os.Exit(2)
	}
	f, err := os.Open(os.Args[1])
	check(err)
	src, _, err := image.Decode(f)
	check(err)
	f.Close()
	on := toNRGBA(src)
	check(os.WriteFile(filepath.Join(os.Args[2], "icon_on.ico"), ico(on), 0o644))
	check(os.WriteFile(filepath.Join(os.Args[2], "icon_off.ico"), ico(grey(on)), 0o644))
	check(os.WriteFile(filepath.Join(os.Args[3], "yescord.ico"), ico(on), 0o644))
}

func toNRGBA(src image.Image) *image.NRGBA {
	dst := image.NewNRGBA(src.Bounds())
	draw.Draw(dst, dst.Bounds(), src, src.Bounds().Min, draw.Src)
	return dst
}

// grey keeps the shape and alpha and drops the colour.
func grey(src *image.NRGBA) *image.NRGBA {
	dst := image.NewNRGBA(src.Bounds())
	for i := 0; i < len(src.Pix); i += 4 {
		r, g, b := float64(src.Pix[i]), float64(src.Pix[i+1]), float64(src.Pix[i+2])
		// Lift the luminance so the dark green does not turn near-black.
		y := 0.299*r + 0.587*g + 0.114*b
		v := uint8(110 + y*0.35)
		dst.Pix[i], dst.Pix[i+1], dst.Pix[i+2], dst.Pix[i+3] = v, v, v, src.Pix[i+3]
	}
	return dst
}

// ico writes classic 32-bit BMP entries, which every Windows API and NSIS accept.
func ico(src *image.NRGBA) []byte {
	var dir, data bytes.Buffer
	binary.Write(&dir, binary.LittleEndian, []uint16{0, 1, uint16(len(sizes))})
	offset := 6 + 16*len(sizes)
	for _, n := range sizes {
		img := image.NewNRGBA(image.Rect(0, 0, n, n))
		draw.CatmullRom.Scale(img, img.Bounds(), src, src.Bounds(), draw.Src, nil)
		b := dib(img)
		dir.Write([]byte{byte(n), byte(n), 0, 0})
		binary.Write(&dir, binary.LittleEndian, []uint16{1, 32})
		binary.Write(&dir, binary.LittleEndian, []uint32{uint32(len(b)), uint32(offset)})
		offset += len(b)
		data.Write(b)
	}
	return append(dir.Bytes(), data.Bytes()...)
}

func dib(img *image.NRGBA) []byte {
	n := img.Bounds().Dx()
	var b bytes.Buffer
	binary.Write(&b, binary.LittleEndian, struct {
		Size          uint32
		W, H          int32
		Planes, Bits  uint16
		Compr, ImgSz  uint32
		XPPM, YPPM    int32
		Used, Importt uint32
	}{Size: 40, W: int32(n), H: int32(2 * n), Planes: 1, Bits: 32})
	for y := n - 1; y >= 0; y-- { // bottom-up BGRA
		for x := 0; x < n; x++ {
			c := img.At(x, y).(color.NRGBA)
			b.Write([]byte{c.B, c.G, c.R, c.A})
		}
	}
	// AND mask: 1 bit per pixel, rows padded to 32 bits. Set where transparent.
	row := (n + 31) / 32 * 4
	for y := n - 1; y >= 0; y-- {
		line := make([]byte, row)
		for x := 0; x < n; x++ {
			if img.At(x, y).(color.NRGBA).A == 0 {
				line[x/8] |= 0x80 >> (x % 8)
			}
		}
		b.Write(line)
	}
	return b.Bytes()
}

func check(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
