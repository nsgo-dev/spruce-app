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

	SurfaceSidebar    core.Color
	SurfaceNavActive  core.Color
	SurfaceCard       core.Color
	SurfaceCardMuted  core.Color
	SurfaceBanner     core.Color
	SurfaceBannerIcon core.Color
	// SurfaceWarning and BorderWarning are the box, on a card, of what holds an action up until the user acts, with Warning on it.
	SurfaceWarning     core.Color
	SurfaceButtonGhost core.Color
	SurfaceDialog      core.Color
	SurfaceRowHover    core.Color
	SurfaceList        core.Color
	// SegmentTrack holds the choices of a Segmented, SegmentSelected is the chosen one's fill and SegmentText its text.
	SegmentTrack    core.Color
	SegmentSelected core.Color
	SegmentText     core.Color
	SurfaceTooltip  core.Color
	TextTooltip     core.Color
	ToastBase       core.Color
	ToastSheen      core.Color

	BorderSubtle   core.Color
	BorderCard     core.Color
	BorderDialog   core.Color
	BorderBanner   core.Color
	BorderWarning  core.Color
	BorderCardHint core.Color

	SwitchOn    core.Color
	SwitchOff   core.Color
	SwitchThumb core.Color

	RunButtonText         core.Color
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

// DarkPalette is Spruce's dark appearance: neutral graphite and cool highlights.
var DarkPalette = Palette{
	Dark: true,

	BgDeep:         core.RGB(0x16191f),
	Text:           core.RGB(0xf2f5fb),
	TextLinkHover:  core.RGB(0xa6ceff),
	TextNav:        core.RGB(0xced4de),
	TextNavFooter:  core.RGB(0xb4bdd0),
	TextOverlaySub: core.RGBA(0xffffff, 0.78),
	TextSecondary:  core.RGB(0xbac3d2),
	TextMuted:      core.RGB(0x9daabd),
	TextSection:    core.RGB(0x939eaf),

	Accent:           core.RGB(0x70afff),
	AccentBright:     core.RGB(0x96c0ff),
	Warning:          core.RGB(0xffd27a),
	Danger:           core.RGB(0xff8a80),
	ShadowAccent:     core.RGBA(0x3674df, 0.55),
	ShadowAccentSoft: core.RGBA(0x3674df, 0.45),

	SurfaceSidebar:     core.RGB(0x1d2129),
	SurfaceNavActive:   core.RGB(0x243e63),
	SurfaceCard:        core.RGB(0x22262e),
	SurfaceCardMuted:   core.RGB(0x1e232b),
	SurfaceBanner:      core.RGBA(0x000000, 0.22),
	SurfaceBannerIcon:  core.RGBA(0xffd278, 0.18),
	SurfaceWarning:     core.RGBA(0xffd278, 0.12),
	SurfaceButtonGhost: core.RGB(0x313944),
	SurfaceDialog:      core.RGBA(0xffffff, 0.1),
	SurfaceRowHover:    core.RGBA(0xffffff, 0.06),
	SurfaceList:        core.RGBA(0x000000, 0.14),
	SegmentTrack:       core.RGBA(0x000000, 0.3),
	SegmentSelected:    core.RGB(0x313944),
	SegmentText:        core.RGB(0x70afff),
	SurfaceTooltip:     core.RGBA(0x1a1030, 0.94),
	TextTooltip:        core.RGB(0xffffff),
	ToastBase:          core.RGBA(0x222832, 0.97),
	ToastSheen:         core.RGBA(0xffffff, 0.1),

	BorderSubtle:   core.RGB(0x303743),
	BorderCard:     core.RGB(0x363c46),
	BorderDialog:   core.RGBA(0xffffff, 0.18),
	BorderBanner:   core.RGBA(0xffd278, 0.35),
	BorderWarning:  core.RGBA(0xffd278, 0.35),
	BorderCardHint: core.RGBA(0xffd278, 0.5),

	SwitchOn:    core.RGB(0x3278ef),
	SwitchOff:   core.RGBA(0xffffff, 0.38),
	SwitchThumb: core.RGB(0xffffff),

	RunButtonText:         core.RGB(0xffffff),
	Scrim:                 core.RGBA(0x0a0614, 0.45),
	ShadowDialog:          core.RGBA(0x000000, 0.35),
	ButtonLightText:       core.RGB(0xffffff),
	ButtonLightBackground: core.RGB(0x276ada),
	ButtonDangerText:      core.RGB(0xffffff),

	ProgressTrack: core.RGBA(0xffffff, 0.15),
	ProgressFill:  core.RGB(0x5897ff),
	RingGlint:     core.RGBA(0xffffff, 0.28),
	CheckboxOff:   core.RGBA(0xffffff, 0.38),
	CheckboxOn:    core.RGB(0x3677ea),
	CheckboxMark:  core.RGB(0xffffff),

	MeterTrack:       core.RGBA(0xffffff, 0.14),
	InputBackground:  core.RGBA(0x000000, 0.2),
	InputBorder:      core.RGBA(0xffffff, 0.38),
	InputPlaceholder: core.RGBA(0xffffff, 0.5),

	SliderTrack: core.RGB(0x343434),
	SliderEdge:  core.RGB(0x1e1e1e),
	SliderFill:  core.RGB(0x5897ff),

	HeroGradientFrom: core.RGB(0xf1f7ff),
	HeroGradientTo:   core.RGB(0xb6d9ff),
	ChartGPU:         core.RGB(0xf472b6),

	ChartCPU:       core.RGB(0x79b4fc),
	ChartMemory:    core.RGB(0xbe99ff),
	ChartDiskRead:  core.RGB(0x4dcde2),
	ChartDiskWrite: core.RGB(0xff91af),
	ChartNetDown:   core.RGB(0x48d7b5),
	ChartNetUp:     core.RGB(0x8295af),
	PressureNormal: core.RGB(0x4be3a0),
	CoreBarTrack:   core.RGBA(0xffffff, 0.1),

	RowIconBg:         core.RGBA(0xffffff, 0.08),
	DirIcon:           core.RGB(0x5cf0e6),
	RowSelected:       core.RGB(0x233a58),
	RowSelectedBorder: core.RGB(0x3564a2),
	CardHover:         core.RGB(0x2a303c),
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

// LightPalette is Spruce's light appearance: cool neutrals with dark ink and blue accents.
var LightPalette = Palette{
	Dark: false,

	BgDeep:         core.RGB(0xf6f8fb),
	Text:           core.RGB(0x182131),
	TextLinkHover:  core.RGB(0x1346ad),
	TextNav:        core.RGB(0x414c5e),
	TextNavFooter:  core.RGB(0x526074),
	TextOverlaySub: core.RGBA(0x172536, 0.72),
	TextSecondary:  core.RGB(0x56657b),
	TextMuted:      core.RGB(0x5f6c81),
	TextSection:    core.RGB(0x5f6d82),

	Accent:           core.RGB(0x215fd3),
	AccentBright:     core.RGB(0x1854c5),
	Warning:          core.RGB(0xb45309),
	Danger:           core.RGB(0xdc2626),
	ShadowAccent:     core.RGBA(0x2c66d2, 0.35),
	ShadowAccentSoft: core.RGBA(0x2c66d2, 0.26),

	SurfaceSidebar:     core.RGB(0xeef2f7),
	SurfaceNavActive:   core.RGB(0xdae7ff),
	SurfaceCard:        core.RGB(0xffffff),
	SurfaceCardMuted:   core.RGB(0xfafdff),
	SurfaceBanner:      core.RGBA(0x1a365c, 0.06),
	SurfaceBannerIcon:  core.RGBA(0x3674df, 0.14),
	SurfaceWarning:     core.RGBA(0xb45309, 0.08),
	SurfaceButtonGhost: core.RGB(0xe9eef5),
	SurfaceDialog:      core.RGBA(0xffffff, 0.94),
	SurfaceRowHover:    core.RGBA(0x1a365c, 0.05),
	SurfaceList:        core.RGBA(0x1a365c, 0.045),
	SegmentTrack:       core.RGBA(0x1a365c, 0.06),
	SegmentSelected:    core.RGB(0xffffff),
	SegmentText:        core.RGB(0x215fd3),
	SurfaceTooltip:     core.RGBA(0x182237, 0.94),
	TextTooltip:        core.RGB(0xffffff),
	ToastBase:          core.RGBA(0xffffff, 0.96),
	ToastSheen:         core.RGBA(0x1a365c, 0.02),

	BorderSubtle:   core.RGB(0xdde3ec),
	BorderCard:     core.RGB(0xe0e6ee),
	BorderDialog:   core.RGBA(0x1a365c, 0.14),
	BorderBanner:   core.RGBA(0x3674df, 0.35),
	BorderWarning:  core.RGBA(0xb45309, 0.3),
	BorderCardHint: core.RGBA(0x3674df, 0.48),

	SwitchOn:    core.RGB(0x2867db),
	SwitchOff:   core.RGB(0x7f8da2),
	SwitchThumb: core.RGB(0xffffff),

	RunButtonText:         core.RGB(0xffffff),
	Scrim:                 core.RGBA(0x172536, 0.26),
	ShadowDialog:          core.RGBA(0x172536, 0.18),
	ButtonLightText:       core.RGB(0xffffff),
	ButtonLightBackground: core.RGB(0x2265d7),
	ButtonDangerText:      core.RGB(0xffffff),

	ProgressTrack: core.RGBA(0x1a365c, 0.12),
	ProgressFill:  core.RGB(0x296ee0),
	RingGlint:     core.RGBA(0xffffff, 0.65),
	CheckboxOff:   core.RGBA(0x1a365c, 0.55),
	CheckboxOn:    core.RGB(0x2464d6),
	CheckboxMark:  core.RGB(0xffffff),

	MeterTrack:       core.RGBA(0x1a365c, 0.1),
	InputBackground:  core.RGBA(0xffffff, 0.78),
	InputBorder:      core.RGBA(0x1a365c, 0.55),
	InputPlaceholder: core.RGBA(0x172536, 0.66),

	SliderTrack: core.RGBA(0x1a365c, 0.14),
	SliderEdge:  core.RGBA(0x1a365c, 0.18),
	SliderFill:  core.RGB(0x2464d6),

	HeroGradientFrom: core.RGB(0x16408a),
	HeroGradientTo:   core.RGB(0x115bd2),
	ChartGPU:         core.RGB(0xdb2777),

	ChartCPU:       core.RGB(0x377cde),
	ChartMemory:    core.RGB(0x8553d4),
	ChartDiskRead:  core.RGB(0x0686a9),
	ChartDiskWrite: core.RGB(0xd04d80),
	ChartNetDown:   core.RGB(0x008269),
	ChartNetUp:     core.RGB(0x778ba8),
	PressureNormal: core.RGB(0x059669),
	CoreBarTrack:   core.RGBA(0x206f86, 0.11),

	RowIconBg:         core.RGBA(0x1a365c, 0.06),
	DirIcon:           core.RGB(0x0891b2),
	RowSelected:       core.RGB(0xe6efff),
	RowSelectedBorder: core.RGB(0xbad4ff),
	CardHover:         core.RGB(0xf7faff),
	CellGroup:         core.RGBA(0x1a365c, 0.06),
	CellGroupBorder:   core.RGBA(0x1a365c, 0.22),
	CellEdge:          core.RGBA(0xffffff, 0.45),
	CellTextShadow:    core.RGBA(0x000000, 0.35),
	BadgeBg:           core.RGBA(0x1a365c, 0.08),
	BadgeRunning:      core.RGBA(0xb45309, 0.08),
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
	return &core.Style{OutlineWidth: width, OutlineOffset: offset, OutlineColor: p.Accent}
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

// ActivityColors keeps the main graph and its comparison series consistent
// between the hardware pages and the menu bar.
func ActivityColors(p Palette) (primary, secondary core.Color) {
	return p.ChartCPU, p.ChartNetUp
}
