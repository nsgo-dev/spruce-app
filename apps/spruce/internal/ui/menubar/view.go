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

const (
	// iconPx is the 18 points of an icon in the menu bar at 2x.
	iconPx    = 36
	lightCols = 5
)

// trayPresentation is an indicator that the menu bar draws itself: a coloured icon or a text.
type trayPresentation struct {
	iconKey string
	icon    []byte
	title   string
}

func renderTrayPresentation(msgs locales.Messages, kind Kind, style string, samples []sysinfo.Vitals) trayPresentation {
	if style == enginesettings.TrayStyleLights {
		levels := lightLevels(kind, samples)
		return trayPresentation{iconKey: fmt.Sprintf("lights:%s:%v", kind, levels), icon: encodePNG(drawLights(kind, levels))}
	}
	return trayPresentation{iconKey: "none", title: renderTextOnlyTitle(msgs, kind, samples)}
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

// lightLevels are how many lights of each column are on, a column per sample.
func lightLevels(kind Kind, samples []sysinfo.Vitals) (levels [lightCols]int) {
	values := metricSeries(samples, kind, 0, lightCols)[0].Values
	for i, v := range values {
		levels[lightCols-len(values)+i] = int(math.Round(clamp01(v) * 5))
	}
	return levels
}

// Each column shows one sample. A dark rim keeps active lights visible on a bright menu bar.
func drawLights(kind Kind, levels [lightCols]int) *image.NRGBA {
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
