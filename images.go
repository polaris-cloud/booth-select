package main

import (
	"errors"
	"image"
	"image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"golang.org/x/image/draw"
)

// Bound simultaneous full-resolution decodes, including export validation.
var slots = make(chan struct{}, 2)

func checkHeader(f *os.File) error {
	if _, err := f.Seek(0, 0); err != nil {
		return err
	}
	c, format, err := image.DecodeConfig(f)
	if err != nil || (format != "jpeg" && format != "png") {
		return errors.New("图片无法解码")
	}
	if c.Width <= 0 || c.Height <= 0 || int64(c.Width)*int64(c.Height) > 80000000 {
		return errors.New("尺寸超过 8000 万像素或无效")
	}
	return nil
}

func decode(f *os.File) (image.Image, error) {
	if err := checkHeader(f); err != nil {
		return nil, err
	}
	if _, err := f.Seek(0, 0); err != nil {
		return nil, err
	}
	im, _, err := image.Decode(f)
	if err != nil {
		return nil, errors.New("图片无法解码")
	}
	return im, nil
}

func thumbnail(src image.Image, orientation int) image.Image {
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	if edge := max(w, h); edge > 640 {
		w, h = max(1, w*640/edge), max(1, h*640/edge)
	}
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	draw.ApproxBiLinear.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Src, nil)
	if orientation < 2 || orientation > 8 {
		return dst
	}
	bounds := dst.Bounds()
	if orientation >= 5 {
		bounds = image.Rect(0, 0, h, w)
	}
	out := image.NewNRGBA(bounds)
	for y := range h {
		for x := range w {
			u, v := x, y
			switch orientation {
			case 2:
				u = w - 1 - x
			case 3:
				u, v = w-1-x, h-1-y
			case 4:
				v = h - 1 - y
			case 5:
				u, v = y, x
			case 6:
				u, v = h-1-y, x
			case 7:
				u, v = h-1-y, w-1-x
			case 8:
				u, v = y, w-1-x
			}
			out.SetNRGBA(u, v, dst.NRGBAAt(x, y))
		}
	}
	return out
}

func (s *server) image(w http.ResponseWriter, r *http.Request) {
	i, err := strconv.Atoi(r.PathValue("index"))
	s.mu.Lock()
	a := s.album
	if a == nil || a.ID != r.PathValue("id") || err != nil || i < 0 || i >= len(a.Photos) {
		s.mu.Unlock()
		http.NotFound(w, r)
		return
	}
	p := a.Photos[i]
	s.mu.Unlock()
	if p.Problem != "" {
		http.NotFound(w, r)
		return
	}
	cache := filepath.Join(s.store, p.Digest+".thumb.jpg")
	full := r.URL.Query().Has("full")
	if !full {
		if file, err := os.Open(cache); err == nil {
			defer file.Close()
			w.Header().Set("Content-Type", "image/jpeg")
			io.Copy(w, file)
			return
		}
	}
	select {
	case slots <- struct{}{}:
		defer func() { <-slots }()
	case <-r.Context().Done():
		return
	}
	root, err := os.OpenRoot(a.source)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer root.Close()
	f, err := regular(root, p.Path)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	hash, err := digest(f)
	if err != nil || hash != p.Digest {
		http.NotFound(w, r)
		return
	}
	if full {
		f.Seek(0, 0)
		http.ServeContent(w, r, p.Path, time.Time{}, f)
		return
	}
	im, err := decode(f)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	thumb := thumbnail(im, p.Orientation)
	w.Header().Set("Content-Type", "image/jpeg")
	out, err := os.CreateTemp(s.store, ".preview-*")
	if err != nil {
		jpeg.Encode(w, thumb, nil)
		return
	}
	defer os.Remove(out.Name())
	err = jpeg.Encode(io.MultiWriter(w, out), thumb, &jpeg.Options{Quality: 88})
	if out.Close() == nil && err == nil {
		os.Rename(out.Name(), cache)
	}
}
