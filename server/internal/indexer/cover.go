package indexer

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"git.linuxacme.com/liyepan/VoiletBook/server/internal/booktext"
	"git.linuxacme.com/liyepan/VoiletBook/server/internal/db"
)

const (
	coverFileName  = "cover.jpg"
	coverWidth     = 500
	coverMaxHeight = 1500
)

func generateCover(format, src, dir string, rec *db.IndexRecord) error {
	var data []byte
	var err error
	switch format {
	case "pdf":
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		tmp, terr := os.MkdirTemp(dir, ".cover-*")
		if terr != nil {
			return terr
		}
		defer os.RemoveAll(tmp)
		pw, ph := rec.PageWidth, rec.PageHeight
		args := []string{"-f", "1", "-l", "1", "-singlefile", "-jpeg", "-jpegopt", "quality=85"}
		if pw > 0 && ph/pw*coverWidth > coverMaxHeight {
			args = append(args, "-scale-to-x", "-1", "-scale-to-y", strconv.Itoa(coverMaxHeight))
		} else {
			args = append(args, "-scale-to-x", strconv.Itoa(coverWidth), "-scale-to-y", "-1")
		}
		prefix := filepath.Join(tmp, "page")
		args = append(args, filepath.Join(dir, "source.pdf"), prefix)
		if b, e := exec.CommandContext(ctx, "pdftoppm", args...).CombinedOutput(); e != nil {
			return fmt.Errorf("%v %s", e, strings.TrimSpace(string(b)))
		}
		data, err = os.ReadFile(prefix + ".jpg")
	case "epub":
		var e *booktext.Epub
		e, err = booktext.OpenEpub(src)
		if err != nil {
			return err
		}
		defer e.Close()
		found := e.CoverImages(func(b []byte) error {
			j, err := encodeCover(b)
			if err == nil {
				data = j
			}
			return err
		})
		if !found {
			return nil
		}
	default:
		return nil
	}
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, coverFileName), data, 0o644)
}

func encodeCover(data []byte) ([]byte, error) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || int64(cfg.Width)*int64(cfg.Height) > 60_000_000 {
		return nil, errors.New("封面图片尺寸过大或无效")
	}
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	b := src.Bounds()
	sw, sh := b.Dx(), b.Dy()
	scale := math.Min(1, float64(coverWidth)/float64(sw))
	if float64(sh)*scale > coverMaxHeight {
		scale = float64(coverMaxHeight) / float64(sh)
	}
	w := max(1, int(math.Round(float64(sw)*scale)))
	h := max(1, int(math.Round(float64(sh)*scale)))
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	// Area averaging keeps the aspect ratio; transparent pixels are placed on white.
	for y := 0; y < h; y++ {
		y0 := y * sh / h
		y1 := max(y0+1, (y+1)*sh/h)
		for x := 0; x < w; x++ {
			x0 := x * sw / w
			x1 := max(x0+1, (x+1)*sw/w)
			var r, g, bl, n uint64
			// Limit sampling for very large source images.
			stepX := max(1, (x1-x0)/4)
			stepY := max(1, (y1-y0)/4)
			for sy := y0; sy < y1; sy += stepY {
				for sx := x0; sx < x1; sx += stepX {
					pr, pg, pb, pa := src.At(b.Min.X+sx, b.Min.Y+sy).RGBA()
					white := 65535 - pa
					r += uint64(pr + white)
					g += uint64(pg + white)
					bl += uint64(pb + white)
					n++
				}
			}
			dst.SetRGBA(x, y, color.RGBA{uint8(r / n >> 8), uint8(g / n >> 8), uint8(bl / n >> 8), 255})
		}
	}
	var out bytes.Buffer
	if err := jpeg.Encode(&out, dst, &jpeg.Options{Quality: 82}); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// CoverPath returns the stored thumbnail and a version that changes whenever
// indexing writes a new thumbnail. It never generates a missing thumbnail.
func (x *Indexer) CoverPath(id int64) (string, string, bool) {
	p := filepath.Join(x.Dir(id), coverFileName)
	st, err := os.Stat(p)
	if err != nil || !st.Mode().IsRegular() || st.Size() == 0 {
		return "", "", false
	}
	return p, fmt.Sprintf("%x-%x", st.ModTime().UnixNano(), st.Size()), true
}
