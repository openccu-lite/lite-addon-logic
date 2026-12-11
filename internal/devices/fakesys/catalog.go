package fakesys

import (
	"bytes"
	"embed"
	"hash/fnv"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"regexp"
	"strconv"
)

// catalog is the fake system's device catalogue, served where openccu-lite's web server serves
// the WebUI's: /config/devdescr/DEVDB.tcl and the description language files. Its words are the
// fake's own; no picture or text of the WebUI is in this repository.
//
//go:embed catalog
var catalog embed.FS

var pictureName = regexp.MustCompile(`^/config/img/devices/(50|250)/[A-Za-z0-9_.+-]+\.png$`)

// serveCatalog answers the catalogue's files and draws the pictures it names: a square of one
// colour per file name, 50 or 250 pixels.
func serveCatalog(w http.ResponseWriter, r *http.Request) bool {
	var file string
	switch r.URL.Path {
	case "/config/devdescr/DEVDB.tcl":
		file = "catalog/DEVDB.tcl"
	case "/webui/js/lang/de/translate.lang.deviceDescription.js":
		file = "catalog/de/translate.lang.deviceDescription.js"
	case "/webui/js/lang/en/translate.lang.deviceDescription.js":
		file = "catalog/en/translate.lang.deviceDescription.js"
	}
	if file != "" {
		b, _ := catalog.ReadFile(file)
		w.Header().Set("Content-Type", "text/plain; charset=iso-8859-1")
		_, _ = w.Write(b)
		return true
	}
	m := pictureName.FindStringSubmatch(r.URL.Path)
	if m == nil {
		return false
	}
	size, _ := strconv.Atoi(m[1])
	w.Header().Set("Content-Type", "image/png")
	_, _ = w.Write(picture(r.URL.Path, size))
	return true
}

// picture draws a square of size pixels in a colour taken from name.
func picture(name string, size int) []byte {
	h := fnv.New32a()
	_, _ = h.Write([]byte(name))
	v := h.Sum32()
	c := color.RGBA{R: uint8(80 + v%120), G: uint8(80 + (v>>8)%120), B: uint8(80 + (v>>16)%120), A: 255}
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	inset := size / 8
	for y := inset; y < size-inset; y++ {
		for x := inset; x < size-inset; x++ {
			img.Set(x, y, c)
		}
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}
