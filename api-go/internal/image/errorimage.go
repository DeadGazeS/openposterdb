package image

import (
	"bytes"
	stderrors "errors"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"image/png"
	"net/http"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	apperr "openposterdb/internal/errors"
	"openposterdb/internal/services"

	"golang.org/x/image/font"
)

// ErrorImage renders the picture that answers a failed image request: black
// at the kind's size (poster, backdrop, episode) with the reason in light
// text, or for a logo a transparent PNG holding only the text. The handler
// sends it with status 200 and "no-store", and it is never written to the
// cache, so fixing the cause shows on the next request.
//
// Answers are kept (errorImageKeep at most): during an outage every request
// fails the same way, and encoding a large JPEG each time would cost more
// than the render it stands in for. Callers must not modify the bytes.
func ErrorImage(kind, message string, size services.ImageSize) ([]byte, string) {
	key := errorImageKey{kind, message, size}
	errorImages.mu.Lock()
	e, ok := errorImages.m[key]
	errorImages.mu.Unlock()
	if ok {
		return e.body, e.contentType
	}
	body, contentType := renderErrorImage(kind, message, size)
	if body != nil {
		errorImages.mu.Lock()
		if len(errorImages.m) >= errorImageKeep {
			clear(errorImages.m) // messages can name an id: no unbounded growth
		}
		errorImages.m[key] = errorImageEntry{body, contentType}
		errorImages.mu.Unlock()
	}
	return body, contentType
}

const errorImageKeep = 64

type errorImageKey struct {
	kind, message string
	size          services.ImageSize
}

type errorImageEntry struct {
	body        []byte
	contentType string
}

var errorImages = struct {
	mu sync.Mutex
	m  map[errorImageKey]errorImageEntry
}{m: map[errorImageKey]errorImageEntry{}}

func renderErrorImage(kind, message string, size services.ImageSize) ([]byte, string) {
	var w, h int
	var divisor float64
	switch kind {
	case "backdrop", "landscape":
		w = int(size.BackdropTargetWidth())
		h = w * 9 / 16
		divisor = 32
	case "episode":
		w = int(size.EpisodeTargetWidth())
		h = w * 9 / 16
		divisor = 22
	case "logo":
		w = int(size.LogoTargetWidth())
		divisor = 26
	default:
		w = int(size.PosterTargetWidth())
		h = int(posterTargetHeight(uint32(w)))
		divisor = 16
	}

	face := newFace(float64(w) / divisor)
	var lines []string
	lineH := w / int(divisor) * 13 / 10
	if face != nil {
		defer face.Close()
		lines = wrapText(message, face, w*85/100)
		lineH = face.Metrics().Height.Ceil() * 12 / 10
	}

	text := color.RGBA{235, 235, 235, 255}
	if kind == "logo" {
		// Room for the text block plus a margin; at least a quarter of the width.
		h = max(len(lines)*lineH+lineH, w/4)
		img := image.NewRGBA(image.Rect(0, 0, w, h))
		drawLines(img, face, lines, lineH, text, max(w/260, 2))
		var buf bytes.Buffer
		if err := png.Encode(&buf, img); err != nil {
			return nil, ImageContentType(kind)
		}
		return buf.Bytes(), ImageContentType(kind)
	}

	img := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(img, img.Bounds(), image.NewUniform(color.Black), image.Point{}, draw.Src)
	drawLines(img, face, lines, lineH, text, 0)
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 90}); err != nil {
		return nil, ImageContentType(kind)
	}
	return buf.Bytes(), ImageContentType(kind)
}

// drawLines centres the lines vertically and horizontally on img. outline > 0
// adds a dark rim that wide around the letters, so light text stays readable
// on a light background (the logo has none of its own).
func drawLines(img *image.RGBA, face font.Face, lines []string, lineH int, col color.RGBA, outline int) {
	if face == nil || len(lines) == 0 {
		return
	}
	b := img.Bounds()
	top := b.Min.Y + (b.Dy()-len(lines)*lineH)/2
	ascent := face.Metrics().Ascent.Ceil()
	for i, ln := range lines {
		x := b.Min.X + (b.Dx()-textWidth(ln, face))/2
		y := top + i*lineH + ascent
		for dy := -outline; dy <= outline; dy++ {
			for dx := -outline; dx <= outline; dx++ {
				if dx != 0 || dy != 0 {
					drawText(img, color.RGBA{0, 0, 0, 255}, x+dx, y+dy, face, ln)
				}
			}
		}
		drawText(img, col, x, y, face, ln)
	}
}

// wrapText breaks text into lines no wider than maxW at face. A word wider
// than a line is cut where it overflows.
func wrapText(text string, face font.Face, maxW int) []string {
	var lines []string
	cur := ""
	flush := func() {
		if cur != "" {
			lines = append(lines, cur)
			cur = ""
		}
	}
	for _, word := range strings.Fields(text) {
		for textWidth(word, face) > maxW {
			// Cut the word at the last rune that still fits.
			flush()
			cut := 0
			for i, r := range word {
				if textWidth(word[:i+utf8.RuneLen(r)], face) > maxW {
					break
				}
				cut = i + utf8.RuneLen(r)
			}
			if cut == 0 {
				cut = utf8.RuneLen([]rune(word)[0])
			}
			lines = append(lines, word[:cut])
			word = word[cut:]
		}
		if cur == "" {
			cur = word
		} else if textWidth(cur+" "+word, face) <= maxW {
			cur += " " + word
		} else {
			flush()
			cur = word
		}
	}
	flush()
	return lines
}

// ErrorImageMessage is the reason shown on the error image for a failed
// request: the message of a "not found" or busy answer, a fixed text for an
// unreachable or slow provider, "Internal error" for everything else. Raw
// error text (provider bodies, SQL, panics) never reaches the image.
func ErrorImageMessage(err error) string {
	var ae *apperr.AppError
	if stderrors.As(err, &ae) {
		switch {
		case strings.HasPrefix(ae.Message, "TMDB API key not configured"):
			return "TMDB API key not configured"
		case ae.Status == http.StatusNotFound || ae.Status == http.StatusUnprocessableEntity || ae.RetryAfter > 0:
			return capitalize(ae.Message)
		}
	}
	switch apperr.UpstreamFailureStatus(err) {
	case http.StatusGatewayTimeout:
		return "A provider did not answer in time, try again later"
	case http.StatusBadGateway:
		return "A provider could not be reached, try again later"
	}
	return "Internal error"
}

// capitalize upper-cases the first letter of a sentence. A message that starts
// with an id (tt0000000, kitsu/1: a first word with a digit or slash) keeps it
// as written.
func capitalize(s string) string {
	first, _, _ := strings.Cut(s, " ")
	if strings.ContainsAny(first, "0123456789/") {
		return s
	}
	r, n := utf8.DecodeRuneInString(s)
	if r == utf8.RuneError {
		return s
	}
	return string(unicode.ToUpper(r)) + s[n:]
}
