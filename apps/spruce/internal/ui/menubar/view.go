package menubar

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"strings"

	enginesettings "spruce/apps/spruce/internal/engine/settings"
	"spruce/apps/spruce/internal/engine/sysinfo"
	"spruce/apps/spruce/internal/ui/menubar/locales"
)

// Template icons are rendered at 2x Retina (36x36 px -> 18x18 pt, or 56x36 px -> 28x18 pt for mini charts) using black + alpha only.
// Passing Template: true lets macOS NSStatusBarButton tint them automatically for light/dark menu bars and wallpaper vibrancy.
const (
	iconPx       = 36
	chartWidthPx = 56
	chartBars    = 12
)

// trayPresentation holds the native icon PNG and native status bar title for one indicator.
type trayPresentation struct {
	colored bool
	iconKey string
	icon    []byte
	title   string
}

func renderTrayPresentation(msgs locales.Messages, kind Kind, style string, samples []sysinfo.Vitals) trayPresentation {
	switch style {
	case enginesettings.TrayStyleText:
		return trayPresentation{iconKey: "none", title: renderTextOnlyTitle(msgs, kind, samples)}
	case enginesettings.TrayStyleLights:
		bars := chartSeries(kind, samples)
		var levels [5]int
		for i, bar := range bars[chartBars-len(levels):] {
			levels[i] = (bar + 1) / 2
		}
		return trayPresentation{colored: true, iconKey: fmt.Sprintf("lights:%s:%v", kind, levels), icon: encodePNG(drawLights(kind, levels))}
	case enginesettings.TrayStyleChart:
		bars := chartSeries(kind, samples)
		key := fmt.Sprintf("chart:%s:%v", kind, bars)
		return trayPresentation{iconKey: key, icon: encodePNG(drawChartTemplate(bars))}
	}

	p := renderIconAndTitle(kind, samples)
	if style == enginesettings.TrayStyleIcon {
		p.title = ""
	}
	return p
}

func renderTextOnlyTitle(msgs locales.Messages, kind Kind, samples []sysinfo.Vitals) string {
	var latest *sysinfo.Vitals
	if len(samples) > 0 {
		latest = &samples[len(samples)-1]
	}
	switch kind {
	case KindGPU:
		return "GPU " + metricValue(kind, latest)
	case KindBattery:
		return msgs.Battery() + " " + metricValue(kind, latest)
	case KindCPU:
		if latest != nil && latest.CPU != nil {
			return msgs.TitleCPU(wholePercent(latest.CPU.Percent))
		}
		return msgs.TitleCPU("—")
	case KindMemory:
		if latest != nil && latest.Memory != nil {
			return msgs.TitleMemory(wholePercent(latest.Memory.Percent))
		}
		return msgs.TitleMemory("—")
	case KindNetwork:
		if latest != nil && latest.Network != nil {
			return strings.TrimSpace(networkTitle(latest.Network))
		}
		return msgs.TitleNetwork("—")
	case KindTemperature:
		return msgs.TitleTemperature(heatTitle(latest))
	case KindDisk:
		if t := diskTitle(latest); t != " —" {
			return strings.TrimSpace(t)
		}
		return msgs.TitleDisk("—")
	}
	return ""
}

// wholePercent is p without a fraction and without the sign.
func wholePercent(p float64) string { return fmt.Sprintf("%.0f", math.Round(p)) }

func renderIconAndTitle(kind Kind, samples []sysinfo.Vitals) trayPresentation {
	var latest *sysinfo.Vitals
	if len(samples) > 0 {
		latest = &samples[len(samples)-1]
	}
	switch kind {
	case KindCPU:
		title := " —%"
		bars := [4]int{1, 1, 1, 1}
		if latest != nil && latest.CPU != nil {
			title = fmt.Sprintf(" %.0f%%", math.Round(latest.CPU.Percent))
		}
		start := max(0, len(samples)-4)
		for i := range 4 {
			idx := start + i - (4 - min(4, len(samples)))
			if idx >= 0 && idx < len(samples) && samples[idx].CPU != nil {
				// Quantize to 0..10 so the icon only re-encodes when visibly changed.
				bars[i] = max(1, int(math.Round(clamp01(samples[idx].CPU.Percent/100)*10)))
			}
		}
		key := fmt.Sprintf("cpu:%d,%d,%d,%d", bars[0], bars[1], bars[2], bars[3])
		return trayPresentation{iconKey: key, icon: encodePNG(drawCPUTemplate(bars)), title: title}

	case KindMemory:
		title := " —%"
		step := 0
		if latest != nil && latest.Memory != nil {
			title = fmt.Sprintf(" %.0f%%", math.Round(latest.Memory.Percent))
			step = int(math.Round(clamp01(latest.Memory.Percent/100) * 20))
		}
		key := fmt.Sprintf("mem:%d", step)
		return trayPresentation{iconKey: key, icon: encodePNG(drawMemoryTemplate(float64(step) / 20)), title: title}

	case KindNetwork:
		title := " —"
		var upActive, downActive bool
		if latest != nil && latest.Network != nil {
			upActive = latest.Network.UploadPerSec >= 1024
			downActive = latest.Network.DownloadPerSec >= 1024
			title = networkTitle(latest.Network)
		}
		key := fmt.Sprintf("net:%v,%v", downActive, upActive)
		return trayPresentation{iconKey: key, icon: encodePNG(drawNetworkTemplate(downActive, upActive)), title: title}

	case KindGPU, KindBattery:
		value := metricValue(kind, latest)
		step := int(math.Round(20 * clamp01(scalar(kind, latest)/100)))
		img := image.NewNRGBA(image.Rect(0, 0, iconPx, iconPx))
		if kind == KindBattery {
			fillRoundedBox(img, 1, 8, 31, 28, 5, 112)
			fillRoundedBox(img, 32, 14, 35, 22, 1.5, 210)
			if step > 0 {
				fillRoundedBox(img, 4, 11, 4+float64(step)*1.2, 25, 2.5, 255)
			}
		} else {
			for i := range 3 {
				y := float64(i*10 + 5)
				fillRoundedBox(img, 4, y, 32, y+6, 2.5, 94)
				frac := clamp01(float64(step)*3/20 - float64(2-i))
				if frac > 0 {
					fillRoundedBox(img, 4, y, 4+frac*28, y+6, 2.5, 255)
				}
			}
		}
		return trayPresentation{iconKey: fmt.Sprintf("%s:%d", kind, step), icon: encodePNG(img), title: " " + value}
	case KindTemperature:
		step := int(heatFraction(latest) * 20)
		img := image.NewNRGBA(image.Rect(0, 0, iconPx, iconPx))
		fillRoundedBox(img, 12, 2, 24, 29, 6, 105)
		fillRoundedBox(img, 15, 24-float64(step), 21, 29, 3, 255)
		fillRoundedBox(img, 10, 19, 26, 35, 8, 255)
		return trayPresentation{iconKey: fmt.Sprintf("heat:%d", step), icon: encodePNG(img), title: " " + heatTitle(latest)}
	case KindDisk:
		title := diskTitle(latest)
		var readActive, writeActive bool
		if latest != nil && latest.DiskIO != nil {
			readActive = latest.DiskIO.ReadPerSec >= 4096
			writeActive = latest.DiskIO.WritePerSec >= 4096
		}
		key := fmt.Sprintf("disk:%v,%v", readActive, writeActive)
		return trayPresentation{iconKey: key, icon: encodePNG(drawDiskTemplate(readActive, writeActive)), title: title}
	}
	return trayPresentation{}
}

func networkTitle(n *sysinfo.NetworkIO) string {
	up, down := n.UploadPerSec, n.DownloadPerSec
	switch {
	case down >= 1000 && up >= 1000:
		return " ↓" + compactRate(down) + " ↑" + compactRate(up)
	case down >= 1000:
		return " ↓" + compactRate(down)
	case up >= 1000:
		return " ↑" + compactRate(up)
	default:
		return " 0B"
	}
}

func diskTitle(latest *sysinfo.Vitals) string {
	if latest == nil {
		return " —"
	}
	if latest.DiskIO != nil {
		sum := latest.DiskIO.ReadPerSec + latest.DiskIO.WritePerSec
		if sum >= 1000 {
			return " " + compactRate(sum) + "/s"
		}
		if latest.Disk != nil {
			v, u := splitBytes(latest.Disk.Free)
			return " " + v + u
		}
		return " 0B/s"
	}
	if latest.Disk != nil {
		v, u := splitBytes(latest.Disk.Free)
		return " " + v + u
	}
	return " —"
}

func chartSeries(kind Kind, samples []sysinfo.Vitals) [chartBars]int {
	var bars [chartBars]int
	if len(samples) == 0 {
		return bars
	}
	window := samples
	if len(window) > chartBars {
		window = window[len(window)-chartBars:]
	}
	topRate := minRateScale
	if kind == KindNetwork || kind == KindDisk {
		for _, v := range window {
			switch kind {
			case KindNetwork:
				if v.Network != nil {
					if sum := v.Network.DownloadPerSec + v.Network.UploadPerSec; sum > topRate {
						topRate = sum
					}
				}
			case KindDisk:
				if v.DiskIO != nil {
					if sum := v.DiskIO.ReadPerSec + v.DiskIO.WritePerSec; sum > topRate {
						topRate = sum
					}
				}
			}
		}
	}
	offset := chartBars - len(window)
	for i, v := range window {
		var frac float64
		switch kind {
		case KindCPU:
			if v.CPU != nil {
				frac = v.CPU.Percent / 100
			}
		case KindMemory:
			if v.Memory != nil {
				frac = v.Memory.Percent / 100
			}
		case KindNetwork:
			if v.Network != nil {
				frac = (v.Network.DownloadPerSec + v.Network.UploadPerSec) / topRate
			}
		case KindGPU, KindBattery:
			frac = scalar(kind, &v) / 100
		case KindTemperature:
			frac = heatFraction(&v)
		case KindDisk:
			if v.DiskIO != nil {
				frac = (v.DiskIO.ReadPerSec + v.DiskIO.WritePerSec) / topRate
			}
		}
		bars[offset+i] = int(math.Round(clamp01(frac) * 10))
	}
	return bars
}

// Each column shows one sample. A dark rim keeps active lights visible on a bright menu bar.
func drawLights(kind Kind, levels [5]int) *image.NRGBA {
	accent := map[Kind]color.NRGBA{
		KindCPU:         {60, 138, 255, 255},
		KindGPU:         {255, 92, 158, 255},
		KindBattery:     {31, 205, 117, 255},
		KindMemory:      {174, 120, 255, 255},
		KindNetwork:     {66, 166, 255, 255},
		KindTemperature: {255, 91, 99, 255},
		KindDisk:        {33, 218, 159, 255},
	}[kind]
	img := image.NewNRGBA(image.Rect(0, 0, iconPx, iconPx))
	for column, level := range levels {
		for row := 0; row < 5; row++ {
			x, y := 4+column*7, 32-row*7
			for dy := -3; dy < 3; dy++ {
				for dx := -3; dx < 3; dx++ {
					radius := math.Hypot(float64(dx)+0.5, float64(dy)+0.5)
					if radius > 3 {
						continue
					}
					dot := color.NRGBA{100, 110, 125, 130}
					if row < level {
						dot = accent
						if radius > 2.2 {
							dot = color.NRGBA{18, 26, 38, 140}
						}
					}
					img.SetNRGBA(x+dx, y+dy, dot)
				}
			}
		}
	}
	return img
}

func encodePNG(img *image.NRGBA) []byte {
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

// blendAlpha composites a black pixel with alpha a (0..255) onto img using Porter-Duff over.
func blendAlpha(img *image.NRGBA, x, y int, a uint8) {
	b := img.Bounds()
	if x < b.Min.X || y < b.Min.Y || x >= b.Max.X || y >= b.Max.Y || a == 0 {
		return
	}
	cur := img.NRGBAAt(x, y).A
	out := uint16(a) + uint16(cur)*(255-uint16(a))/255
	if out > 255 {
		out = 255
	}
	img.SetNRGBA(x, y, color.NRGBA{R: 0, G: 0, B: 0, A: uint8(out)})
}

// fillRoundedBox draws an anti-aliased rounded rectangle into a template image.
func fillRoundedBox(img *image.NRGBA, x0, y0, x1, y1, r float64, alpha uint8) {
	b := img.Bounds()
	minX := max(b.Min.X, int(math.Floor(x0))-1)
	maxX := min(b.Max.X-1, int(math.Ceil(x1))+1)
	minY := max(b.Min.Y, int(math.Floor(y0))-1)
	maxY := min(b.Max.Y-1, int(math.Ceil(y1))+1)
	cx, cy := (x0+x1)/2, (y0+y1)/2
	hx, hy := (x1-x0)/2-r, (y1-y0)/2-r
	for y := minY; y <= maxY; y++ {
		for x := minX; x <= maxX; x++ {
			px, py := float64(x)+0.5, float64(y)+0.5
			dx := max(0, math.Abs(px-cx)-hx)
			dy := max(0, math.Abs(py-cy)-hy)
			dist := math.Hypot(dx, dy) - r
			cov := clamp01(0.5 - dist)
			if cov > 0 {
				blendAlpha(img, x, y, uint8(math.Round(cov*float64(alpha))))
			}
		}
	}
}

// drawArcRing draws an anti-aliased circular arc (angles in radians, 0 at +x, clockwise) into a template image.
func drawArcRing(img *image.NRGBA, cx, cy, r, halfWidth, startAngle, sweep float64, alpha uint8) {
	if sweep <= 0 {
		return
	}
	full := sweep >= 2*math.Pi-1e-4
	endAngle := startAngle + sweep
	for y := 0; y < iconPx; y++ {
		for x := 0; x < iconPx; x++ {
			px, py := float64(x)+0.5-cx, float64(y)+0.5-cy
			d := math.Hypot(px, py)
			radDist := math.Abs(d-r) - halfWidth
			cov := clamp01(0.5 - radDist)
			if cov <= 0 {
				continue
			}
			if !full {
				ang := math.Atan2(py, px)
				for ang < startAngle {
					ang += 2 * math.Pi
				}
				if ang > endAngle {
					// Rounded end-caps at startAngle and endAngle.
					sx, sy := cx+r*math.Cos(startAngle), cy+r*math.Sin(startAngle)
					ex, ey := cx+r*math.Cos(endAngle), cy+r*math.Sin(endAngle)
					capD := min(math.Hypot(float64(x)+0.5-sx, float64(y)+0.5-sy), math.Hypot(float64(x)+0.5-ex, float64(y)+0.5-ey)) - halfWidth
					cov = clamp01(0.5 - capD)
				}
			}
			if cov > 0 {
				blendAlpha(img, x, y, uint8(math.Round(cov*float64(alpha))))
			}
		}
	}
}

// drawCPUTemplate draws 4 miniature rounded vertical telemetry bars inside a soft frame.
func drawCPUTemplate(bars [4]int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, iconPx, iconPx))
	// Subtle baseline
	fillRoundedBox(img, 5, 29, 31, 31, 1, 90)
	barW := 4.4
	gap := 2.4
	startX := 6.0
	bottomY := 27.5
	maxH := 20.0
	for i, level := range bars {
		x0 := startX + float64(i)*(barW+gap)
		// Soft track
		fillRoundedBox(img, x0, bottomY-maxH, x0+barW, bottomY, 2, 55)
		// Live fill
		h := max(3.5, maxH*float64(level)/10.0)
		alpha := uint8(185 + i*20)
		if alpha > 245 {
			alpha = 245
		}
		fillRoundedBox(img, x0, bottomY-h, x0+barW, bottomY, 2, alpha)
	}
	return img
}

// drawMemoryTemplate draws a 270-degree miniature gauge arc for memory utilization.
func drawMemoryTemplate(frac float64) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, iconPx, iconPx))
	const (
		cx    = 18.0
		cy    = 18.5
		r     = 11.5
		hw    = 2.1
		start = 0.75 * math.Pi // 135 deg (bottom-left)
		span  = 1.5 * math.Pi  // 270 deg sweep
	)
	drawArcRing(img, cx, cy, r, hw, start, span, 75)
	if frac > 0.01 {
		drawArcRing(img, cx, cy, r, hw, start, span*clamp01(frac), 240)
	}
	// Center dot
	fillRoundedBox(img, cx-2.6, cy-2.6, cx+2.6, cy+2.6, 2.6, 190)
	return img
}

// drawNetworkTemplate draws twin vertical up/down chevrons+stems that brighten when active.
func drawNetworkTemplate(downActive, upActive bool) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, iconPx, iconPx))
	downA := uint8(110)
	if downActive {
		downA = 240
	}
	upA := uint8(110)
	if upActive {
		upA = 240
	}
	// Left down-arrow stem + head
	fillRoundedBox(img, 10.5, 7, 13.5, 25, 1.5, downA)
	fillRoundedBox(img, 7, 21.5, 17, 24.5, 1.5, downA)
	fillRoundedBox(img, 9.5, 24, 14.5, 27.5, 1.5, downA)
	// Right up-arrow stem + head
	fillRoundedBox(img, 22.5, 11, 25.5, 29, 1.5, upA)
	fillRoundedBox(img, 19, 11.5, 29, 14.5, 1.5, upA)
	fillRoundedBox(img, 21.5, 8.5, 26.5, 12, 1.5, upA)
	return img
}

// drawDiskTemplate draws a rounded drive silhouette with read/write activity indicator dots.
func drawDiskTemplate(readActive, writeActive bool) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, iconPx, iconPx))
	// Outer drive silhouette (top + bottom horizontal strokes via subtle fill + inner cutout look)
	fillRoundedBox(img, 5, 9, 31, 27, 5, 70)
	fillRoundedBox(img, 7.5, 20.5, 28.5, 24.5, 2, 140)
	rA := uint8(110)
	if readActive {
		rA = 245
	}
	wA := uint8(110)
	if writeActive {
		wA = 245
	}
	// Read & write activity pills on the top half
	fillRoundedBox(img, 8.5, 12.5, 16.5, 16.5, 2, rA)
	fillRoundedBox(img, 19.5, 12.5, 27.5, 16.5, 2, wA)
	return img
}

// drawChartTemplate draws a wide 2x Retina miniature bar sparkline (chartWidthPx x iconPx) for the chart tray appearance.
func drawChartTemplate(bars [chartBars]int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, chartWidthPx, iconPx))
	// Soft outer frame and baseline
	fillRoundedBox(img, 2.5, 5.5, float64(chartWidthPx)-2.5, 30.5, 5, 36)
	fillRoundedBox(img, 5, 28, float64(chartWidthPx)-5, 29.5, 0.75, 90)
	barW := 2.4
	gap := 1.4
	startX := 5.9
	bottomY := 27.0
	maxH := 18.0
	for i, level := range bars {
		x0 := startX + float64(i)*(barW+gap)
		h := 2.4
		if level > 0 {
			h = max(3.0, maxH*float64(level)/10.0)
		}
		alpha := uint8(135 + i*10)
		if level == 0 {
			alpha = 65
		} else if alpha > 245 {
			alpha = 245
		}
		fillRoundedBox(img, x0, bottomY-h, x0+barW, bottomY, 1.1, alpha)
	}
	return img
}
