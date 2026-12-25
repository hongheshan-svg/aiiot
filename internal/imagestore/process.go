package imagestore

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/jpeg"
	"image/png"

	"golang.org/x/image/draw"
	"golang.org/x/image/webp"
)

// Errors that callers may test with errors.Is.
var (
	// ErrUnsupported: not a JPEG, PNG or WebP image that can be read.
	ErrUnsupported = errors.New("imagestore: not a supported image")
	// ErrTooLarge: too many pixels to decode.
	ErrTooLarge = errors.New("imagestore: the image has too many pixels")
)

const (
	// maxSide is the longest side of a stored image.
	maxSide     = 1024
	maxPixels   = 50_000_000
	jpegQuality = 85
)

type codec struct {
	config func([]byte) (image.Config, error)
	decode func([]byte) (image.Image, error)
}

// sniff picks the codec by the first bytes: what a client says about the type
// is not believed.
func sniff(data []byte) (codec, bool) {
	with := func(config func(*bytes.Reader) (image.Config, error), decode func(*bytes.Reader) (image.Image, error)) (codec, bool) {
		return codec{
			func(b []byte) (image.Config, error) { return config(bytes.NewReader(b)) },
			func(b []byte) (image.Image, error) { return decode(bytes.NewReader(b)) },
		}, true
	}
	switch {
	case bytes.HasPrefix(data, []byte{0xff, 0xd8, 0xff}):
		return with(func(r *bytes.Reader) (image.Config, error) { return jpeg.DecodeConfig(r) },
			func(r *bytes.Reader) (image.Image, error) { return jpeg.Decode(r) })
	case bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")):
		return with(func(r *bytes.Reader) (image.Config, error) { return png.DecodeConfig(r) },
			func(r *bytes.Reader) (image.Image, error) { return png.Decode(r) })
	case len(data) > 12 && string(data[:4]) == "RIFF" && string(data[8:12]) == "WEBP":
		return with(func(r *bytes.Reader) (image.Config, error) { return webp.DecodeConfig(r) },
			func(r *bytes.Reader) (image.Image, error) { return webp.Decode(r) })
	}
	return codec{}, false
}

// process re-encodes an image without its metadata, at most maxSide pixels on
// its longer side: JPEG when it is opaque, else PNG.
func process(data []byte) (out []byte, ext, contentType string, err error) {
	c, ok := sniff(data)
	if !ok {
		return nil, "", "", ErrUnsupported
	}
	cfg, err := c.config(data)
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 {
		return nil, "", "", ErrUnsupported
	}
	if cfg.Width > maxPixels/cfg.Height {
		return nil, "", "", ErrTooLarge
	}
	img, err := c.decode(data)
	if err != nil {
		return nil, "", "", ErrUnsupported
	}

	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if long := max(w, h); long > maxSide {
		w, h = max(1, w*maxSide/long), max(1, h*maxSide/long)
	}
	scaled := image.NewNRGBA(image.Rect(0, 0, w, h))
	draw.ApproxBiLinear.Scale(scaled, scaled.Bounds(), img, b, draw.Src, nil)
	upright := orient(scaled, orientation(data))

	var buf bytes.Buffer
	if upright.Opaque() {
		err = jpeg.Encode(&buf, upright, &jpeg.Options{Quality: jpegQuality})
		return buf.Bytes(), ".jpg", "image/jpeg", err
	}
	err = png.Encode(&buf, upright)
	return buf.Bytes(), ".png", "image/png", err
}

// orientation reads the EXIF orientation of a JPEG, 1 to 8; 1 when there is
// none. Without applying it, removing the metadata would turn phone photos.
func orientation(data []byte) int {
	if !bytes.HasPrefix(data, []byte{0xff, 0xd8}) {
		return 1
	}
	for i := 2; i+4 <= len(data) && data[i] == 0xff; {
		marker, n := data[i+1], int(binary.BigEndian.Uint16(data[i+2:]))
		if marker == 0xda || n < 2 || i+2+n > len(data) {
			break
		}
		if segment := data[i+4 : i+2+n]; marker == 0xe1 && bytes.HasPrefix(segment, []byte("Exif\x00\x00")) {
			return tiffOrientation(segment[6:])
		}
		i += 2 + n
	}
	return 1
}

func tiffOrientation(t []byte) int {
	if len(t) < 8 {
		return 1
	}
	var order binary.ByteOrder = binary.BigEndian
	if string(t[:2]) == "II" {
		order = binary.LittleEndian
	}
	ifd := int(order.Uint32(t[4:]))
	if ifd < 8 || ifd > len(t)-2 {
		return 1
	}
	for i := range int(order.Uint16(t[ifd:])) {
		e := ifd + 2 + 12*i
		if e+12 > len(t) {
			break
		}
		if order.Uint16(t[e:]) == 0x0112 {
			if v := int(order.Uint16(t[e+8:])); v >= 1 && v <= 8 {
				return v
			}
			break
		}
	}
	return 1
}

// orient returns src as it is meant to be seen.
func orient(src *image.NRGBA, o int) *image.NRGBA {
	if o <= 1 {
		return src
	}
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	dw, dh := w, h
	if o >= 5 {
		dw, dh = h, w
	}
	dst := image.NewNRGBA(image.Rect(0, 0, dw, dh))
	for y := range h {
		for x := range w {
			var dx, dy int
			switch o {
			case 2:
				dx, dy = w-1-x, y
			case 3:
				dx, dy = w-1-x, h-1-y
			case 4:
				dx, dy = x, h-1-y
			case 5:
				dx, dy = y, x
			case 6:
				dx, dy = h-1-y, x
			case 7:
				dx, dy = h-1-y, w-1-x
			default:
				dx, dy = y, w-1-x
			}
			dst.SetNRGBA(dx, dy, src.NRGBAAt(x, y))
		}
	}
	return dst
}
