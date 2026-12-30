package kit

import "github.com/nsgo-dev/nsgo/core"

// Palette holds the semantic colors for one appearance (DarkPalette or LightPalette, or their high-contrast versions).
// Components and pages read it via PaletteOf(cx), which follows cx.Dark() and the system's contrast setting.
type Palette struct {
	Dark bool
	// HighContrast is set while the system asks for more contrast: gradients and glows behind text give way to plain surfaces.
	HighContrast bool

	BgDeep         core.Color
	Text           core.Color
	TextLinkHover  core.Color
	TextNav        core.Color
	TextNavFooter  core.Color
	TextOverlaySub core.Color
	TextSecondary  core.Color
	TextMuted      core.Color
	TextSection    core.Color

	Accent           core.Color
	AccentBright     core.Color
	Warning          core.Color
	Danger           core.Color
	ShadowAccent     core.Color
	ShadowAccentSoft core.Color

	SurfaceSidebar     core.Color
	SurfaceNavActive   core.Color
	SurfaceCard        core.Color
	SurfaceCardMuted   core.Color
	SurfaceBanner      core.Color
	SurfaceBannerIcon  core.Color
	SurfaceButtonGhost core.Color
	SurfaceDialog      core.Color
	SurfaceRowHover    core.Color
	SurfaceList        core.Color
	SurfaceTooltip     core.Color
	TextTooltip        core.Color
	ToastBase          core.Color
	ToastSheen         core.Color

	BorderSubtle   core.Color
	BorderCard     core.Color
	BorderDialog   core.Color
	BorderBanner   core.Color
	BorderCardHint core.Color

	SwitchOn    core.Color
	SwitchOff   core.Color
	SwitchThumb core.Color

	RunButtonText         core.Color
	RunButtonRingInner    core.Color
	RunButtonRingOuter    core.Color
	Scrim                 core.Color
	ShadowDialog          core.Color
	ButtonLightText       core.Color
	ButtonLightBackground core.Color
	ButtonDangerText      core.Color
	// DangerFill is the destructive button's plain fill, in place of its gradient, in the high-contrast palettes.
	DangerFill core.Color

	ProgressTrack core.Color
	ProgressFill  core.Color
	RingGlint     core.Color
	CheckboxOff   core.Color
	CheckboxOn    core.Color
	CheckboxMark  core.Color

	MeterTrack       core.Color
	InputBackground  core.Color
	InputBorder      core.Color
	InputPlaceholder core.Color

	SliderTrack core.Color
	SliderEdge  core.Color
	SliderFill  core.Color

	HeroGradientFrom core.Color
	HeroGradientTo   core.Color

	ChartCPU       core.Color
	ChartMemory    core.Color
	ChartDiskRead  core.Color
	ChartDiskWrite core.Color
	ChartNetDown   core.Color
	ChartNetUp     core.Color
	ChartGPU       core.Color
	PressureNormal core.Color
	CoreBarTrack   core.Color

	RowIconBg         core.Color
	DirIcon           core.Color
	RowSelected       core.Color
	RowSelectedBorder core.Color
	ListSelected      core.Color
	CardHover         core.Color
	CellGroup         core.Color
	CellGroupBorder   core.Color
	CellEdge          core.Color
	CellTextShadow    core.Color
	BadgeBg           core.Color
	BadgeRunning      core.Color
	IconShadow        core.Color

	TileBorder core.Color
	TileShadow core.Color
}

// DarkPalette is Spruce's dark appearance: deep slate with warm accents and translucent cards.
var DarkPalette = Palette{
	Dark: true,

	BgDeep:         core.RGB(0x101622),
	Text:           core.RGB(0xffffff),
	TextLinkHover:  core.RGB(0xfff0c2),
	TextNav:        core.RGBA(0xffffff, 0.88),
	TextNavFooter:  core.RGBA(0xffffff, 0.8),
	TextOverlaySub: core.RGBA(0xffffff, 0.78),
	TextSecondary:  core.RGBA(0xffffff, 0.75),
	TextMuted:      core.RGBA(0xffffff, 0.72),
	TextSection:    core.RGBA(0xffffff, 0.55),

	Accent:           core.RGB(0xf5a623),
	AccentBright:     core.RGB(0xffd23f),
	Warning:          core.RGB(0xffd27a),
	Danger:           core.RGB(0xff8a80),
	ShadowAccent:     core.RGBA(0xf5a623, 0.55),
	ShadowAccentSoft: core.RGBA(0xf5a623, 0.45),

	SurfaceSidebar:     core.RGBA(0xffffff, 0.05),
	SurfaceNavActive:   core.RGBA(0xffffff, 0.14),
	SurfaceCard:        core.RGBA(0xffffff, 0.09),
	SurfaceCardMuted:   core.RGBA(0xffffff, 0.05),
	SurfaceBanner:      core.RGBA(0x000000, 0.22),
	SurfaceBannerIcon:  core.RGBA(0xffd278, 0.18),
	SurfaceButtonGhost: core.RGBA(0xffffff, 0.14),
	SurfaceDialog:      core.RGBA(0xffffff, 0.1),
	SurfaceRowHover:    core.RGBA(0xffffff, 0.06),
	SurfaceList:        core.RGBA(0x000000, 0.14),
	SurfaceTooltip:     core.RGBA(0x1a1030, 0.94),
	TextTooltip:        core.RGB(0xffffff),
	ToastBase:          core.RGBA(0x2a1f33, 0.97),
	ToastSheen:         core.RGBA(0xffffff, 0.1),

	BorderSubtle:   core.RGBA(0xffffff, 0.08),
	BorderCard:     core.RGBA(0xffffff, 0.14),
	BorderDialog:   core.RGBA(0xffffff, 0.18),
	BorderBanner:   core.RGBA(0xffd278, 0.35),
	BorderCardHint: core.RGBA(0xffd278, 0.5),

	SwitchOn:    core.RGB(0xf5a623),
	SwitchOff:   core.RGBA(0xffffff, 0.22),
	SwitchThumb: core.RGB(0xffffff),

	RunButtonText:         core.RGB(0x3a2600),
	RunButtonRingInner:    core.RGBA(0xffffff, 0.07),
	RunButtonRingOuter:    core.RGBA(0xffffff, 0.035),
	Scrim:                 core.RGBA(0x0a0614, 0.45),
	ShadowDialog:          core.RGBA(0x000000, 0.35),
	ButtonLightText:       core.RGB(0x1a1030),
	ButtonLightBackground: core.RGB(0xffffff),
	ButtonDangerText:      core.RGB(0xffffff),

	ProgressTrack: core.RGBA(0xffffff, 0.15),
	ProgressFill:  core.RGB(0xffd23f),
	RingGlint:     core.RGBA(0xffffff, 0.28),
	CheckboxOff:   core.RGBA(0xffffff, 0.28),
	CheckboxOn:    core.RGB(0xf5a623),
	CheckboxMark:  core.RGB(0x3a2600),

	MeterTrack:       core.RGBA(0xffffff, 0.14),
	InputBackground:  core.RGBA(0x000000, 0.2),
	InputBorder:      core.RGBA(0xffffff, 0.16),
	InputPlaceholder: core.RGBA(0xffffff, 0.5),

	SliderTrack: core.RGB(0x343434),
	SliderEdge:  core.RGB(0x1e1e1e),
	SliderFill:  core.RGB(0x666666),

	HeroGradientFrom: core.RGB(0xffe066),
	HeroGradientTo:   core.RGB(0xf5a623),

	ChartCPU:       core.RGB(0xffd23f),
	ChartMemory:    core.RGB(0xc08bff),
	ChartDiskRead:  core.RGB(0x5cf0e6),
	ChartDiskWrite: core.RGB(0xff8fc8),
	ChartNetDown:   core.RGB(0x6cc4ff),
	ChartNetUp:     core.RGB(0x4be3a0),
	ChartGPU:       core.RGB(0xf472b6),
	PressureNormal: core.RGB(0x4be3a0),
	CoreBarTrack:   core.RGBA(0xffffff, 0.1),

	RowIconBg:         core.RGBA(0xffffff, 0.08),
	DirIcon:           core.RGB(0x5cf0e6),
	RowSelected:       core.RGBA(0xffffff, 0.16),
	RowSelectedBorder: core.RGBA(0xffd278, 0.55),
	ListSelected:      core.RGBA(0x10a3c4, 0.14),
	CardHover:         core.RGBA(0xffffff, 0.13),
	CellGroup:         core.RGBA(0xffffff, 0.08),
	CellGroupBorder:   core.RGBA(0xffffff, 0.3),
	CellEdge:          core.RGBA(0xffffff, 0.16),
	CellTextShadow:    core.RGBA(0x000000, 0.45),
	BadgeBg:           core.RGBA(0xffffff, 0.14),
	BadgeRunning:      core.RGBA(0xffd278, 0.2),
	IconShadow:        core.RGBA(0x000000, 0.25),

	TileBorder: core.RGBA(0xffffff, 0.22),
	TileShadow: core.RGBA(0x000000, 0.28),
}

// LightPalette is Spruce's light appearance: cool neutrals with dark ink and amber accents.
var LightPalette = Palette{
	Dark: false,

	BgDeep:         core.RGB(0xf1f5f8),
	Text:           core.RGB(0x172536),
	TextLinkHover:  core.RGB(0x9e5b00),
	TextNav:        core.RGBA(0x172536, 0.86),
	TextNavFooter:  core.RGBA(0x172536, 0.72),
	TextOverlaySub: core.RGBA(0x172536, 0.72),
	TextSecondary:  core.RGBA(0x172536, 0.66),
	TextMuted:      core.RGBA(0x172536, 0.56),
	TextSection:    core.RGBA(0x172536, 0.46),

	Accent:           core.RGB(0xd9820b),
	AccentBright:     core.RGB(0xeb9b14),
	Warning:          core.RGB(0xb45309),
	Danger:           core.RGB(0xdc2626),
	ShadowAccent:     core.RGBA(0xe08b0a, 0.35),
	ShadowAccentSoft: core.RGBA(0xe08b0a, 0.26),

	SurfaceSidebar:     core.RGBA(0xffffff, 0.52),
	SurfaceNavActive:   core.RGBA(0x206f86, 0.11),
	SurfaceCard:        core.RGBA(0xffffff, 0.74),
	SurfaceCardMuted:   core.RGBA(0xffffff, 0.48),
	SurfaceBanner:      core.RGBA(0x2e1740, 0.06),
	SurfaceBannerIcon:  core.RGBA(0xd9820b, 0.14),
	SurfaceButtonGhost: core.RGBA(0x2e1740, 0.08),
	SurfaceDialog:      core.RGBA(0xffffff, 0.94),
	SurfaceRowHover:    core.RGBA(0x2e1740, 0.05),
	SurfaceList:        core.RGBA(0x2e1740, 0.045),
	SurfaceTooltip:     core.RGBA(0x241630, 0.94),
	TextTooltip:        core.RGB(0xffffff),
	ToastBase:          core.RGBA(0xffffff, 0.96),
	ToastSheen:         core.RGBA(0x2e1740, 0.02),

	BorderSubtle:   core.RGBA(0x2e1740, 0.08),
	BorderCard:     core.RGBA(0x2e1740, 0.11),
	BorderDialog:   core.RGBA(0x2e1740, 0.14),
	BorderBanner:   core.RGBA(0xd9820b, 0.35),
	BorderCardHint: core.RGBA(0xd9820b, 0.48),

	SwitchOn:    core.RGB(0xe69500),
	SwitchOff:   core.RGBA(0x2e1740, 0.18),
	SwitchThumb: core.RGB(0xffffff),

	RunButtonText:         core.RGB(0x3a2600),
	RunButtonRingInner:    core.RGBA(0xd9820b, 0.12),
	RunButtonRingOuter:    core.RGBA(0xd9820b, 0.06),
	Scrim:                 core.RGBA(0x172536, 0.26),
	ShadowDialog:          core.RGBA(0x172536, 0.18),
	ButtonLightText:       core.RGB(0xffffff),
	ButtonLightBackground: core.RGB(0x2a183b),
	ButtonDangerText:      core.RGB(0xffffff),

	ProgressTrack: core.RGBA(0x2e1740, 0.12),
	ProgressFill:  core.RGB(0xe69500),
	RingGlint:     core.RGBA(0xffffff, 0.65),
	CheckboxOff:   core.RGBA(0x2e1740, 0.26),
	CheckboxOn:    core.RGB(0xe69500),
	CheckboxMark:  core.RGB(0x3a2600),

	MeterTrack:       core.RGBA(0x2e1740, 0.1),
	InputBackground:  core.RGBA(0xffffff, 0.78),
	InputBorder:      core.RGBA(0x2e1740, 0.16),
	InputPlaceholder: core.RGBA(0x172536, 0.42),

	SliderTrack: core.RGBA(0x2e1740, 0.14),
	SliderEdge:  core.RGBA(0x2e1740, 0.18),
	SliderFill:  core.RGB(0xe69500),

	HeroGradientFrom: core.RGB(0xe68a00),
	HeroGradientTo:   core.RGB(0xb45309),

	ChartCPU:       core.RGB(0xd97706),
	ChartMemory:    core.RGB(0x7c3aed),
	ChartDiskRead:  core.RGB(0x0891b2),
	ChartDiskWrite: core.RGB(0xdb2777),
	ChartNetDown:   core.RGB(0x2563eb),
	ChartNetUp:     core.RGB(0x059669),
	ChartGPU:       core.RGB(0xdb2777),
	PressureNormal: core.RGB(0x059669),
	CoreBarTrack:   core.RGBA(0x206f86, 0.11),

	RowIconBg:         core.RGBA(0x2e1740, 0.06),
	DirIcon:           core.RGB(0x0891b2),
	RowSelected:       core.RGBA(0x206f86, 0.11),
	RowSelectedBorder: core.RGBA(0xd9820b, 0.5),
	ListSelected:      core.RGBA(0x10a3c4, 0.14),
	CardHover:         core.RGBA(0xffffff, 0.92),
	CellGroup:         core.RGBA(0x2e1740, 0.06),
	CellGroupBorder:   core.RGBA(0x2e1740, 0.22),
	CellEdge:          core.RGBA(0xffffff, 0.45),
	CellTextShadow:    core.RGBA(0x000000, 0.35),
	BadgeBg:           core.RGBA(0x2e1740, 0.08),
	BadgeRunning:      core.RGBA(0xd9820b, 0.16),
	IconShadow:        core.RGBA(0x172536, 0.14),

	TileBorder: core.RGBA(0xffffff, 0.42),
	TileShadow: core.RGBA(0x172536, 0.16),
}

// PaletteOf returns the active palette for cx's appearance (light when cx is light, dark otherwise), its high-contrast version while the system asks for more contrast.
func PaletteOf(cx *core.Scope) Palette {
	if cx == nil {
		return DarkPalette
	}
	light, contrast := !cx.Dark(), cx.Env().IncreaseContrast()
	switch {
	case light && contrast:
		return HighContrastLightPalette
	case light:
		return LightPalette
	case contrast:
		return HighContrastDarkPalette
	}
	return DarkPalette
}

// FocusRingOf is the focus outline in palette p.
func FocusRingOf(p Palette, width, offset core.Points) *core.Style {
	return &core.Style{OutlineWidth: width, OutlineOffset: offset, OutlineColor: p.Text}
}

// HoverEntryOf is the hover style for an unselected nav or tab entry in palette p.
func HoverEntryOf(p Palette) *core.Style {
	return &core.Style{Background: p.SurfaceRowHover, Color: p.Text}
}

// SectionTitleOf is SectionTitle rendered with palette p.
func SectionTitleOf(p Palette, s string) core.Text {
	return core.Text{Content: s, Role: core.RoleHeader, Style: core.Style{FontFamily: FontSans(), FontSize: FontSection,
		FontWeight: Semibold, LetterSpacingEm: LetterSpacingSection, Color: p.TextSection}}
}

// TooltipOf is Tooltip rendered with palette p.
func TooltipOf(p Palette, s string) core.Node { return tooltipOf(p, core.Text{Content: s}) }

// TooltipFunc is TooltipOf for a text that changes.
func TooltipFunc(p Palette, s func() string) core.Node {
	return tooltipOf(p, core.Text{ContentFunc: s})
}

// tooltipWidth is where a tooltip's text wraps, so that a sentence stays inside the smallest window.
const tooltipWidth core.Points = 420

// tooltipOf is Tooltip around t, whose style it sets, with palette p.
func tooltipOf(p Palette, t core.Text) core.Node {
	t.Style = textStyle(FontSmall, Regular, p.TextTooltip)
	return core.View{Style: core.Style{MaxWidth: core.Pt(tooltipWidth), Padding: core.Symmetric(4, 8), CornerRadius: 6, Background: p.SurfaceTooltip},
		Children: []core.Node{t}}
}
