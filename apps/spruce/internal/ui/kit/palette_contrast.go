package kit

import "github.com/nsgo-dev/nsgo/core"

// HighContrastDarkPalette and HighContrastLightPalette replace the two palettes while the system asks for more contrast: opaque surfaces, text of at least 7:1 on them and outlines of at least 3:1.
var (
	HighContrastDarkPalette  = highContrastDark()
	HighContrastLightPalette = highContrastLight()
)

func highContrastDark() Palette {
	p := DarkPalette
	p.Accent, p.AccentBright = core.RGB(0x9ecbff), core.RGB(0xb5d7ff)
	p.CheckboxOn, p.CheckboxMark = p.Accent, core.RGB(0x001b37)
	p.ButtonLightBackground, p.ButtonLightText = core.RGB(0xdbeaff), core.RGB(0x07162e)
	p.HighContrast = true

	white, soft := core.RGB(0xffffff), core.RGB(0xf0f3f8)
	page, card, raised, selected, line := core.RGB(0x000000), core.RGB(0x0c1017), core.RGB(0x202938), core.RGB(0x1f4f8f), core.RGB(0x9aa8be)
	p.BgDeep = page
	p.Text, p.TextNav, p.TextNavFooter = white, white, white
	p.TextOverlaySub, p.TextSecondary, p.TextMuted, p.TextSection, p.InputPlaceholder = soft, soft, soft, soft, soft
	p.Danger = core.RGB(0xffb8b0)

	p.SurfaceSidebar, p.SurfaceCard, p.SurfaceCardMuted, p.SurfaceBanner, p.SurfaceDialog, p.SurfaceList = card, card, card, card, card, card
	p.SurfaceButtonGhost, p.SurfaceRowHover, p.CardHover, p.RowIconBg, p.BadgeBg, p.CellGroup = raised, raised, raised, raised, raised, raised
	p.SurfaceBannerIcon, p.SurfaceWarning, p.BadgeRunning = core.RGB(0x332607), core.RGB(0x332607), core.RGB(0x332607)
	p.SurfaceNavActive, p.RowSelected, p.SegmentTrack, p.SegmentSelected, p.SegmentText = selected, selected, card, selected, p.Text
	p.SurfaceTooltip, p.ToastBase, p.ToastSheen, p.InputBackground = page, raised, 0, page
	p.Scrim = core.RGBA(0x000000, 0.8)

	p.BorderSubtle, p.BorderCard, p.BorderDialog, p.InputBorder, p.CellGroupBorder, p.CellEdge, p.CheckboxOff, p.SliderEdge = line, line, line, line, line, line, line, line
	p.BorderBanner, p.BorderWarning, p.BorderCardHint, p.RowSelectedBorder = p.Warning, p.Warning, p.Warning, p.Warning
	p.CellTextShadow = 0

	p.SwitchOn, p.SwitchOff = core.RGB(0x3f7fe0), core.RGB(0x6c788c)
	p.DangerFill = core.RGB(0xa31515)
	track := core.RGB(0x39445a)
	p.ProgressTrack, p.MeterTrack, p.CoreBarTrack, p.SliderTrack = track, track, track, track
	p.SliderFill = p.Accent
	p.HeroGradientFrom, p.HeroGradientTo = core.RGB(0xffffff), core.RGB(0xb5d7ff)
	return p
}

func highContrastLight() Palette {
	p := LightPalette
	p.ButtonLightBackground, p.ButtonLightText = core.RGB(0x123568), core.RGB(0xffffff)
	p.HighContrast = true

	black, soft := core.RGB(0x000000), core.RGB(0x1c2733)
	white, raised, selected, line := core.RGB(0xffffff), core.RGB(0xe6ebf1), core.RGB(0xa9cbe8), core.RGB(0x55606e)
	p.BgDeep = white
	p.Text, p.TextNav, p.TextNavFooter = black, black, black
	p.TextOverlaySub, p.TextSecondary, p.TextMuted, p.TextSection, p.InputPlaceholder = soft, soft, soft, soft, soft
	amber, blue := core.RGB(0x6b3a00), core.RGB(0x0a3a80)
	p.TextLinkHover, p.Accent, p.AccentBright, p.Warning = blue, blue, blue, amber
	p.Danger = core.RGB(0x8f0f0f)

	p.SurfaceSidebar, p.SurfaceCard, p.SurfaceCardMuted, p.SurfaceBanner, p.SurfaceDialog, p.SurfaceList = white, white, white, white, white, white
	p.SurfaceButtonGhost, p.SurfaceRowHover, p.CardHover, p.RowIconBg, p.BadgeBg, p.CellGroup = raised, raised, raised, raised, raised, raised
	p.SurfaceBannerIcon, p.SurfaceWarning, p.BadgeRunning = core.RGB(0xffedcc), core.RGB(0xffedcc), core.RGB(0xffedcc)
	p.SurfaceNavActive, p.RowSelected, p.SegmentTrack, p.SegmentSelected, p.SegmentText = selected, selected, white, selected, p.Text
	p.SurfaceTooltip, p.ToastBase, p.ToastSheen, p.InputBackground = black, white, 0, white
	p.Scrim = core.RGBA(0x000000, 0.6)

	p.BorderSubtle, p.BorderCard, p.BorderDialog, p.InputBorder, p.CellGroupBorder, p.CellEdge, p.CheckboxOff, p.SliderEdge = line, line, line, line, line, line, line, line
	p.BorderBanner, p.BorderWarning, p.BorderCardHint, p.RowSelectedBorder = amber, amber, amber, amber
	p.CellTextShadow = 0

	p.SwitchOn, p.SwitchOff = blue, core.RGB(0x66707e)
	p.CheckboxOn, p.CheckboxMark = blue, white
	p.DangerFill = core.RGB(0xa31515)
	track := core.RGB(0xc3ccd6)
	p.ProgressTrack, p.MeterTrack, p.CoreBarTrack, p.SliderTrack = track, track, track, track
	p.ProgressFill, p.SliderFill = blue, blue
	p.HeroGradientFrom, p.HeroGradientTo = core.RGB(0x072a5e), blue

	p.ChartCPU, p.ChartMemory, p.ChartDiskRead, p.ChartDiskWrite = core.RGB(0x9a4a00), core.RGB(0x5b21b6), core.RGB(0x0a5c72), core.RGB(0x9d174d)
	p.ChartNetDown, p.ChartNetUp, p.PressureNormal, p.ChartGPU = core.RGB(0x1d4ed8), core.RGB(0x065f46), core.RGB(0x065f46), core.RGB(0x9d174d)
	p.DirIcon = core.RGB(0x0a5c72)
	return p
}
