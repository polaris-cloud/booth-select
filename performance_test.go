package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"image"
	"image/jpeg"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
	"time"
)

var performanceReport = flag.String("performance-report", "", "write synthetic performance results to a new file")

type measurement struct {
	SamplesMS                     []float64
	MedianMS, BaselineMS, LimitMS float64
	Passed                        bool
}

func compareTiming(samples []float64, baseline float64) measurement {
	sorted := slices.Clone(samples)
	slices.Sort(sorted)
	median := sorted[len(sorted)/2]
	limit := baseline * 1.75
	return measurement{samples, median, baseline, limit, baseline > 0 && median <= limit}
}

func TestPerformanceLimit(t *testing.T) {
	for _, tc := range []struct {
		samples []float64
		base    float64
		pass    bool
	}{
		{[]float64{175, 999, 110}, 100, true},
		{[]float64{176, 110, 177}, 100, false},
		{[]float64{0, 0, 0}, 0, false},
	} {
		if got := compareTiming(tc.samples, tc.base); got.Passed != tc.pass {
			t.Fatal(got)
		}
	}
}

func TestPerformanceRegression(t *testing.T) {
	if *performanceReport == "" {
		t.Skip("run node checks/verify.cjs for timed checks")
	}
	data, err := os.ReadFile("checks/baselines/performance.json")
	must(t, err)
	var budgets map[string]map[string]float64
	must(t, json.Unmarshal(data, &budgets))
	results := map[string]measurement{}
	measure := func(name string, work func()) {
		work() // warm up separately
		var samples []float64
		for range 3 {
			start := time.Now()
			work()
			samples = append(samples, float64(time.Since(start).Microseconds())/1000)
		}
		m := compareTiming(samples, budgets[runtime.GOOS][name])
		results[name] = m
		t.Logf("%s median %.2f ms, limit %.2f ms, samples %v", name, m.MedianMS, m.LimitMS, samples)
		if !m.Passed {
			t.Errorf("%s: %.2f ms exceeds %.2f ms or missing baseline. Check docs/verification.md before changing budgets.", name, m.MedianMS, m.LimitMS)
		}
	}

	event, store, _ := fixture(t)
	sample, err := os.ReadFile(filepath.Join(event, "Prints", "001.jpg"))
	must(t, err)
	for i := 9; i < 1000; i++ {
		must(t, os.WriteFile(filepath.Join(event, folders[i%2], fmt.Sprintf("copy-%04d.jpg", i)), sample, 0600))
	}
	measure("scan1000", func() {
		a, err := scan(event, store)
		must(t, err)
		if len(a.Photos) != 1000 {
			t.Fatalf("scan found %d of 1000", len(a.Photos))
		}
		for _, p := range a.Photos {
			if p.Problem != "" {
				t.Fatal(p.Problem)
			}
		}
	})

	// Exercise decode, actual downsampling, EXIF rotation and JPEG encoding.
	im := image.NewRGBA(image.Rect(0, 0, 1600, 1000))
	for i := range im.Pix {
		im.Pix[i] = byte((i / 4) % 251)
	}
	var encoded bytes.Buffer
	must(t, jpeg.Encode(&encoded, im, nil))
	measure("thumbnail8", func() {
		for range 8 {
			src, err := jpeg.Decode(bytes.NewReader(encoded.Bytes()))
			must(t, err)
			thumb := thumbnail(src, 6)
			if thumb.Bounds().Size() != image.Pt(400, 640) {
				t.Fatal(thumb.Bounds())
			}
			must(t, jpeg.Encode(io.Discard, thumb, &jpeg.Options{Quality: 88}))
		}
	})

	small, state, out := fixture(t)
	a, err := loadAlbum(small, state)
	must(t, err)
	if len(a.Photos) != 9 {
		t.Fatal("expected 9 delivery files")
	}
	measure("export9", func() {
		target, err := destination(a, out)
		must(t, err)
		must(t, a.export(target, func(Progress) {}))
	})

	report := struct {
		OS, Arch, Go string
		CPUs         int
		Results      map[string]measurement
	}{runtime.GOOS, runtime.GOARCH, runtime.Version(), runtime.NumCPU(), results}
	f, err := os.OpenFile(*performanceReport, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	must(t, err)
	enc := json.NewEncoder(f)
	enc.SetIndent("", "  ")
	err = enc.Encode(report)
	must(t, f.Close())
	must(t, err)
}
