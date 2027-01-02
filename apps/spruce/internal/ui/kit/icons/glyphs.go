// Package icons defines Spruce's duotone line icons on a 24x24 optical grid with unified round caps and joins.
package icons

// glyphs are the app's icons on the 24-unit grid, by name: page/<route>, category/<Category.Icon key>, task/<maintenance.Icon> and the shared ones.
// Closed primary surfaces use a subtle translucent fill (fill="currentColor" fill-opacity="0.22") for duotone depth on both gradient tiles and light/dark surfaces.
var glyphs = map[string]glyph{
	"thermometer": {paths: `<path d="M9 13V5a3 3 0 0 1 6 0v8a5 5 0 1 1-6 0Z"/><path d="M12 10v7"/><circle cx="12" cy="17" r="1.5" fill="currentColor"/>`},
	"dashboard":   {paths: `<rect x="3" y="3" width="7" height="10" rx="2"/><rect x="14" y="3" width="7" height="6" rx="2"/><rect x="3" y="17" width="7" height="4" rx="1.5"/><rect x="14" y="13" width="7" height="8" rx="2"/>`},
	// Navigation & page headers.
	"page/overview":    {paths: `<path d="M12 3l2.2 5.8L20 11l-5.8 2.2L12 19l-2.2-5.8L4 11l5.8-2.2z" fill="currentColor" fill-opacity="0.22"/><path d="M19 3.5v3M17.5 5h3"/>`},
	"page/system-junk": {paths: `<path d="M15 3l-3.5 7.5"/><path d="M7.5 10.5h9l2 8.5a1.5 1.5 0 0 1-1.46 1.85H6.96A1.5 1.5 0 0 1 5.5 19z" fill="currentColor" fill-opacity="0.22"/><path d="M6.6 15h10.8M10 18v2.8M14 18v2.8"/>`},
	"page/dev-junk":    {paths: `<path d="M8.5 7.5L4 12l4.5 4.5M15.5 7.5L20 12l-4.5 4.5M13.5 5.5l-3 13"/>`},
	"page/installers":  {paths: `<path d="M4.5 14.5v3a2.5 2.5 0 0 0 2.5 2.5h10a2.5 2.5 0 0 0 2.5-2.5v-3" fill="currentColor" fill-opacity="0.22"/><path d="M12 3.5v11.5M7.5 10.5L12 15l4.5-4.5"/>`},
	"page/uninstall":   {paths: `<rect x="3.5" y="3.5" width="7" height="7" rx="2" fill="currentColor" fill-opacity="0.22"/><rect x="13.5" y="3.5" width="7" height="7" rx="2" fill="currentColor" fill-opacity="0.22"/><rect x="3.5" y="13.5" width="7" height="7" rx="2" fill="currentColor" fill-opacity="0.22"/><circle cx="17" cy="17" r="3.5" fill="currentColor" fill-opacity="0.22"/><path d="M15.4 17h3.2"/>`},
	"page/space":       {paths: `<path d="M11 4.2A8 8 0 1 0 19.8 13H11z" fill="currentColor" fill-opacity="0.22"/><path d="M14.5 3.5A7 7 0 0 1 20.5 9.5h-6z" fill="currentColor" fill-opacity="0.32"/>`},
	"page/maintenance": {paths: `<path d="M13.2 2.8L5.2 13.4h6.1l-1.1 7.8 8.6-10.8h-6.1z" fill="currentColor" fill-opacity="0.24"/>`},
	"page/health":      {paths: `<path d="M2.5 12h4l2.8-6.5 3.4 13 3-6.5h5.8"/>`},
	"page/history":     {paths: `<circle cx="12.5" cy="12" r="8" fill="currentColor" fill-opacity="0.18" stroke="none"/><path d="M4.5 12a8 8 0 1 0 2.35-5.66L4.5 8.5"/><path d="M4.5 4v4.5H9"/><path d="M12.5 7.5V12l3 2"/>`},
	"page/settings":    {paths: `<path d="M4 7h8M16.5 7H20M4 17h3.5M12 17h8"/><circle cx="14.25" cy="7" r="2.25" fill="currentColor" fill-opacity="0.24"/><circle cx="9.75" cy="17" r="2.25" fill="currentColor" fill-opacity="0.24"/>`},

	// Cleaner categories.
	"category/cache":     {paths: `<ellipse cx="12" cy="6.2" rx="7.2" ry="2.8" fill="currentColor" fill-opacity="0.24"/><path d="M4.8 6.2v5.8c0 1.55 3.22 2.8 7.2 2.8s7.2-1.25 7.2-2.8V6.2"/><path d="M4.8 12v5.8c0 1.55 3.22 2.8 7.2 2.8s7.2-1.25 7.2-2.8V12"/>`},
	"category/log":       {paths: `<path d="M6 3.5h8.5L19 8v12.5a1 1 0 0 1-1 1H6a1 1 0 0 1-1-1v-16a1 1 0 0 1 1-1z" fill="currentColor" fill-opacity="0.22"/><path d="M14.5 3.5V8H19M8.5 11.5h7M8.5 15.5h7M8.5 7.5h3"/>`},
	"category/crash":     {paths: `<path d="M10.8 4.4L3.4 17.6A1.4 1.4 0 0 0 4.6 19.7h14.8a1.4 1.4 0 0 0 1.2-2.1L13.2 4.4a1.4 1.4 0 0 0-2.4 0z" fill="currentColor" fill-opacity="0.22"/><path d="M12 9.5v4.2M12 16.6h.01"/>`},
	"category/temp":      {paths: `<circle cx="12" cy="13.2" r="7.2" fill="currentColor" fill-opacity="0.22"/><path d="M12 9.2v4l2.6 1.8M9.5 3h5M12 3v3"/>`},
	"category/trash":     {paths: `<path d="M6.2 7.2h11.6l-.9 12.1a1.5 1.5 0 0 1-1.5 1.4H8.6a1.5 1.5 0 0 1-1.5-1.4z" fill="currentColor" fill-opacity="0.22"/><path d="M4 7.2h16M9.2 7.2V4.8a1.3 1.3 0 0 1 1.3-1.3h3a1.3 1.3 0 0 1 1.3 1.3v2.4M10 11.2v5.5M14 11.2v5.5"/>`},
	"category/browser":   {paths: `<circle cx="12" cy="12" r="8.8" fill="currentColor" fill-opacity="0.2"/><path d="M3.4 12h17.2M12 3.2c2.8 2.8 2.8 14.8 0 17.6M12 3.2c-2.8 2.8-2.8 14.8 0 17.6"/>`},
	"category/mail":      {paths: `<rect x="3" y="5" width="18" height="14" rx="2.5" fill="currentColor" fill-opacity="0.22"/><path d="M3.8 7l7.1 5.1a1.9 1.9 0 0 0 2.2 0L20.2 7"/>`},
	"category/update":    {paths: `<path d="M19.5 9.2A8 8 0 0 0 5.3 7.2L4 9"/><path d="M4 4.2V9h4.8"/><path d="M4.5 14.8a8 8 0 0 0 14.2 2l1.3-1.8"/><path d="M20 19.8V15h-4.8"/>`},
	"category/xcode":     {paths: `<path d="M14.8 4.2a4.8 4.8 0 0 0-5.4 6.4L4.2 15.8a1.6 1.6 0 0 0 0 2.3l1.7 1.7a1.6 1.6 0 0 0 2.3 0l5.2-5.2a4.8 4.8 0 0 0 6.4-5.4l-2.9 2.9-2.8-.9-.9-2.8z" fill="currentColor" fill-opacity="0.22"/>`},
	"category/simulator": {paths: `<rect x="6.5" y="2.5" width="11" height="19" rx="2.8" fill="currentColor" fill-opacity="0.22"/><path d="M10.5 18h3M10.5 5.5h3"/>`},
	"category/node":      {paths: `<path d="M12 2.8l8.2 4.6v9.2L12 21.2l-8.2-4.6V7.4z" fill="currentColor" fill-opacity="0.22"/><path d="M12 21.2V12M20.2 7.4L12 12 3.8 7.4"/>`},
	"category/package":   {paths: `<path d="M3.5 7.4L12 3l8.5 4.4v9.2L12 21l-8.5-4.4z" fill="currentColor" fill-opacity="0.22"/><path d="M3.5 7.4L12 11.8l8.5-4.4M12 11.8V21M7.8 5.2l8.4 4.4"/>`},
	"category/docker":    {paths: `<rect x="3" y="11" width="18" height="7.5" rx="2.5" fill="currentColor" fill-opacity="0.22"/><path d="M6.2 11V8h3.4v3M10.3 11V5.5h3.4V11M14.4 11V8h3.4v3M7.5 14.8h.01"/>`},
	"category/build":     {paths: `<path d="M8.5 7.5L4 12l4.5 4.5M15.5 7.5L20 12l-4.5 4.5M13.5 5.5l-3 13"/>`},
	"category/installer": {paths: `<path d="M4.5 14.5v3a2.5 2.5 0 0 0 2.5 2.5h10a2.5 2.5 0 0 0 2.5-2.5v-3" fill="currentColor" fill-opacity="0.22"/><path d="M12 3.5v11.5M7.5 10.5L12 15l4.5-4.5"/>`},
	"category/disk":      {paths: `<path d="M4.8 13l2.4-7.2A1.8 1.8 0 0 1 8.9 4.5h6.2a1.8 1.8 0 0 1 1.7 1.3L19.2 13"/><rect x="3" y="13" width="18" height="6.8" rx="2.2" fill="currentColor" fill-opacity="0.24"/><path d="M7 16.4h.01M11 16.4h6"/>`},
	"category/app":       {paths: `<rect x="3.5" y="3.5" width="17" height="17" rx="4.2" fill="currentColor" fill-opacity="0.22"/><rect x="8.5" y="8.5" width="7" height="7" rx="1.8" fill="currentColor" fill-opacity="0.26"/>`},
	"category/leftover":  {paths: `<rect x="3.5" y="3.5" width="7" height="7" rx="2" fill="currentColor" fill-opacity="0.22"/><rect x="13.5" y="3.5" width="7" height="7" rx="2" fill="currentColor" fill-opacity="0.22"/><rect x="3.5" y="13.5" width="7" height="7" rx="2" fill="currentColor" fill-opacity="0.22"/><circle cx="17" cy="17" r="3.5" fill="currentColor" fill-opacity="0.22"/><path d="M15.4 17h3.2"/>`},
	"category/file":      {paths: `<path d="M6 3.5h8.5L19 8v12.5a1 1 0 0 1-1 1H6a1 1 0 0 1-1-1v-16a1 1 0 0 1 1-1z" fill="currentColor" fill-opacity="0.22"/><path d="M14.5 3.5V8H19"/>`},
	"category/video":     {paths: `<rect x="2.8" y="6" width="13.4" height="12" rx="2.4" fill="currentColor" fill-opacity="0.22"/><path d="M16.2 10.2l5-2.8v9.2l-5-2.8z" fill="currentColor" fill-opacity="0.22"/>`},
	"category/archive":   {paths: `<rect x="3" y="4" width="18" height="4.8" rx="1.6" fill="currentColor" fill-opacity="0.24"/><path d="M4.8 8.8v10a1.5 1.5 0 0 0 1.5 1.5h11.4a1.5 1.5 0 0 0 1.5-1.5v-10" fill="currentColor" fill-opacity="0.16"/><path d="M10 13.5h4"/>`},
	"category/folder":    {paths: `<path d="M3 7.2A2.2 2.2 0 0 1 5.2 5h4.1l2 2.2h7.5A2.2 2.2 0 0 1 21 9.4v8.4a2.2 2.2 0 0 1-2.2 2.2H5.2A2.2 2.2 0 0 1 3 17.8z" fill="currentColor" fill-opacity="0.22"/>`},

	// Maintenance tasks.
	"task/network":     {paths: `<circle cx="12" cy="12" r="8.8" fill="currentColor" fill-opacity="0.2"/><path d="M3.4 12h17.2M12 3.2c2.8 2.8 2.8 14.8 0 17.6M12 3.2c-2.8 2.8-2.8 14.8 0 17.6"/>`},
	"task/search":      {paths: `<circle cx="10.8" cy="10.8" r="6.8" fill="currentColor" fill-opacity="0.22"/><path d="M19.8 19.8l-4.2-4.2"/>`},
	"task/preview":     {paths: `<path d="M2.5 12s3.8-6.5 9.5-6.5S21.5 12 21.5 12s-3.8 6.5-9.5 6.5S2.5 12 2.5 12z" fill="currentColor" fill-opacity="0.2"/><circle cx="12" cy="12" r="3" fill="currentColor" fill-opacity="0.32"/>`},
	"task/icons":       {paths: `<rect x="3.5" y="3.5" width="17" height="17" rx="4.2" fill="currentColor" fill-opacity="0.22"/><rect x="8.5" y="8.5" width="7" height="7" rx="1.8" fill="currentColor" fill-opacity="0.26"/>`},
	"task/open-with":   {paths: `<rect x="3.5" y="4.5" width="12" height="15" rx="2.4" fill="currentColor" fill-opacity="0.2"/><path d="M10.5 12h10M16.5 8l4 4-4 4"/>`},
	"task/database":    {paths: `<ellipse cx="12" cy="6.2" rx="7.2" ry="2.8" fill="currentColor" fill-opacity="0.24"/><path d="M4.8 6.2v5.8c0 1.55 3.22 2.8 7.2 2.8s7.2-1.25 7.2-2.8V6.2"/><path d="M4.8 12v5.8c0 1.55 3.22 2.8 7.2 2.8s7.2-1.25 7.2-2.8V12"/>`},
	"task/cleanup":     {paths: `<path d="M15 3l-3.5 7.5"/><path d="M7.5 10.5h9l2 8.5a1.5 1.5 0 0 1-1.46 1.85H6.96A1.5 1.5 0 0 1 5.5 19z" fill="currentColor" fill-opacity="0.22"/><path d="M6.6 15h10.8M10 18v2.8M14 18v2.8"/>`},
	"task/repair":      {paths: `<path d="M14.8 4.2a4.8 4.8 0 0 0-5.4 6.4L4.2 15.8a1.6 1.6 0 0 0 0 2.3l1.7 1.7a1.6 1.6 0 0 0 2.3 0l5.2-5.2a4.8 4.8 0 0 0 6.4-5.4l-2.9 2.9-2.8-.9-.9-2.8z" fill="currentColor" fill-opacity="0.22"/>`},
	"task/disk":        {paths: `<path d="M4.8 13l2.4-7.2A1.8 1.8 0 0 1 8.9 4.5h6.2a1.8 1.8 0 0 1 1.7 1.3L19.2 13"/><rect x="3" y="13" width="18" height="6.8" rx="2.2" fill="currentColor" fill-opacity="0.24"/><path d="M7 16.4h.01M11 16.4h6"/>`},
	"task/update":      {paths: `<path d="M19.5 9.2A8 8 0 0 0 5.3 7.2L4 9"/><path d="M4 4.2V9h4.8"/><path d="M4.5 14.8a8 8 0 0 0 14.2 2l1.3-1.8"/><path d="M20 19.8V15h-4.8"/>`},
	"task/font":        {paths: `<path d="M5.2 19.5L12 4.5l6.8 15M8 14.2h8"/>`},
	"task/store":       {paths: `<path d="M4.8 8.2h14.4l-1.1 10.6a1.8 1.8 0 0 1-1.8 1.7H7.7a1.8 1.8 0 0 1-1.8-1.7z" fill="currentColor" fill-opacity="0.22"/><path d="M9 8.2V6.5a3 3 0 0 1 6 0v1.7"/>`},
	"task/network-fix": {paths: `<path d="M9 3.5v4.5M15 3.5v4.5"/><path d="M6.2 8h11.6v3.2a5.8 5.8 0 0 1-11.6 0z" fill="currentColor" fill-opacity="0.22"/><path d="M12 17v3.8"/>`},

	// Shared UI glyphs.
	// Done badge, checkbox mark.
	"check": {paths: `<path d="M5 12.5l4.5 4.5L19 7.5"/>`},
	// Done badge of a run that did not complete.
	"exclaim": {paths: `<path d="M12 6.5v7.2M12 17.6h.01"/>`},
	// Indeterminate checkbox.
	"dash": {paths: `<path d="M6 12h12"/>`},
	// CPU alert banner.
	"alert": {paths: `<path d="M10.8 4.4L3.4 17.6A1.4 1.4 0 0 0 4.6 19.7h14.8a1.4 1.4 0 0 0 1.2-2.1L13.2 4.4a1.4 1.4 0 0 0-2.4 0z" fill="currentColor" fill-opacity="0.22"/><path d="M12 9.5v4.2M12 16.6h.01"/>`},
	// Notifications.
	"bell": {paths: `<path d="M6.2 10.3a5.8 5.8 0 0 1 11.6 0c0 4.4 1.9 5.9 1.9 5.9H4.3s1.9-1.5 1.9-5.9z" fill="currentColor" fill-opacity="0.2"/><path d="M10.1 19.6a2.2 2.2 0 0 0 3.8 0"/>`},
	// Power from the wall.
	"plug": {paths: `<path d="M9 3.4v4M15 3.4v4M12 16.8v3.8"/><path d="M6.4 7.4h11.2v3.8a5.6 5.6 0 0 1-11.2 0z" fill="currentColor" fill-opacity="0.2"/>`},
	// Opens in the browser.
	"external": {paths: `<path d="M7.5 16.5l9-9M9 7.5h7.5V15"/>`},
	// Error empty state.
	"error": {paths: `<circle cx="12" cy="12" r="8.8" fill="currentColor" fill-opacity="0.2"/><path d="M12 8v4.8M12 16.2h.01"/>`},
	// Remove from a list.
	"close": {paths: `<path d="M6.5 6.5l11 11M17.5 6.5l-11 11"/>`},
	// Add to a list.
	"plus": {paths: `<path d="M12 5v14M5 12h14"/>`},
	// Collapsed section.
	"chevron-down": {paths: `<path d="M6.5 9.5L12 15l5.5-5.5"/>`},
	// Expanded category.
	"chevron-up": {paths: `<path d="M6.5 14.5L12 9l5.5 5.5"/>`},
	// Back to the page before.
	"chevron-left": {paths: `<path d="M14.5 6.5L9 12l5.5 5.5"/>`},
	// Collapsed row.
	"chevron-right": {paths: `<path d="M9.5 6.5L15 12l-5.5 5.5"/>`},
	// Put back where it was (放回原处).
	"undo": {paths: `<path d="M4.5 12a8 8 0 1 0 2.35-5.66L4.5 8.5"/><path d="M4.5 4v4.5H9"/>`},
	// Show in Finder or Explorer: a folder with an arrow out of it.
	"reveal": {paths: `<path d="M3 7.2A2.2 2.2 0 0 1 5.2 5h4.1l2 2.2h7.5A2.2 2.2 0 0 1 21 9.4v8.4a2.2 2.2 0 0 1-2.2 2.2H5.2A2.2 2.2 0 0 1 3 17.8z" fill="currentColor" fill-opacity="0.18"/><path d="M9.5 15.5l5-5M10.5 10.5h4v4"/>`},
	// Move to the Trash.
	"trash": {paths: `<path d="M6.2 7.2h11.6l-.9 12.1a1.5 1.5 0 0 1-1.5 1.4H8.6a1.5 1.5 0 0 1-1.5-1.4z" fill="currentColor" fill-opacity="0.18"/><path d="M4 7.2h16M9.2 7.2V4.8a1.3 1.3 0 0 1 1.3-1.3h3a1.3 1.3 0 0 1 1.3 1.3v2.4"/>`},
	// A folder row.
	"folder": {paths: `<path d="M3 7.2A2.2 2.2 0 0 1 5.2 5h4.1l2 2.2h7.5A2.2 2.2 0 0 1 21 9.4v8.4a2.2 2.2 0 0 1-2.2 2.2H5.2A2.2 2.2 0 0 1 3 17.8z" fill="currentColor" fill-opacity="0.22"/>`},
	// A file row.
	"file": {paths: `<path d="M6 3.5h8.2L18.5 8v12.5a1 1 0 0 1-1 1H6a1 1 0 0 1-1-1v-16a1 1 0 0 1 1-1z" fill="currentColor" fill-opacity="0.18"/><path d="M14.2 3.5V8h4.3"/>`},
	// A folded group row.
	"group": {paths: `<circle cx="6" cy="12" r="1.4" fill="currentColor"/><circle cx="12" cy="12" r="1.4" fill="currentColor"/><circle cx="18" cy="12" r="1.4" fill="currentColor"/>`},
	// Permissions.
	"lock": {paths: `<rect x="5" y="10.8" width="14" height="9.4" rx="2.4" fill="currentColor" fill-opacity="0.22"/><path d="M8 10.8V7.8a4 4 0 0 1 8 0v3M12 14.8v1.8"/>`},
	// About / consequence info.
	"info": {paths: `<circle cx="12" cy="12" r="8.8" fill="currentColor" fill-opacity="0.18"/><path d="M12 11.2v4.8M12 8.2h.01"/>`},
	// What is this?
	"question": {paths: `<circle cx="12" cy="12" r="8.8" fill="currentColor" fill-opacity="0.18"/><path d="M9.5 9.7a2.5 2.5 0 1 1 3.9 2.1c-.9.6-1.4 1-1.4 1.9M12 16.5h.01"/>`},
	// CPU card.
	"cpu": {paths: `<rect x="6.2" y="6.2" width="11.6" height="11.6" rx="2.4" fill="currentColor" fill-opacity="0.22"/><rect x="9.6" y="9.6" width="4.8" height="4.8" rx="1" fill="currentColor" fill-opacity="0.3"/><path d="M9.5 2.8v3.4M14.5 2.8v3.4M9.5 17.8v3.4M14.5 17.8v3.4M2.8 9.5h3.4M2.8 14.5h3.4M17.8 9.5h3.4M17.8 14.5h3.4"/>`},
	// Memory card.
	"memory": {paths: `<rect x="3" y="6.2" width="18" height="10" rx="2.2" fill="currentColor" fill-opacity="0.22"/><path d="M7 16.2v3M12 16.2v3M17 16.2v3M7 10.2h2M11 10.2h2M15 10.2h2"/>`},
	// GPU card.
	"gpu": {paths: `<path d="M12 3.2L19.6 7.6v8.8L12 20.8 4.4 16.4V7.6z" fill="currentColor" fill-opacity="0.22"/><path d="M12 12l7.6-4.4M12 12L4.4 7.6M12 12v8.8"/>`},
	// Disk card.
	"disk": {paths: `<path d="M4.8 13l2.4-7.2A1.8 1.8 0 0 1 8.9 4.5h6.2a1.8 1.8 0 0 1 1.7 1.3L19.2 13"/><rect x="3" y="13" width="18" height="6.8" rx="2.2" fill="currentColor" fill-opacity="0.24"/><path d="M7 16.4h.01M11 16.4h6"/>`},
	// Network card.
	"network": {paths: `<path d="M8 19.5V5M4.2 8.8L8 5l3.8 3.8M16 4.5V19M12.2 15.2L16 19l3.8-3.8"/>`},
	// Battery card.
	"battery": {paths: `<rect x="2.5" y="7" width="16.5" height="10" rx="2.4" fill="currentColor" fill-opacity="0.22"/><path d="M21.5 10.4v3.2M6.2 10.2v3.6M9.6 10.2v3.6"/>`},
	// System card.
	"display": {paths: `<rect x="3" y="4" width="18" height="12.2" rx="2.4" fill="currentColor" fill-opacity="0.22"/><path d="M8 20h8M12 16.2V20"/>`},
	// An app without an icon.
	"app": {paths: `<rect x="4.5" y="4.5" width="15" height="15" rx="3.8" fill="currentColor" fill-opacity="0.22"/><rect x="9" y="9" width="6" height="6" rx="1.5" fill="currentColor" fill-opacity="0.26"/>`},
	// A disk on the 空间透视 start screen.
	"volume": {paths: `<rect x="3" y="6" width="18" height="12" rx="3" fill="currentColor" fill-opacity="0.22"/><path d="M7 14h.01M11 14h6"/>`},
	// The applications folder.
	"processes": {paths: `<rect x="3.5" y="4.6" width="8" height="3.2" rx="1.6" fill="currentColor" fill-opacity="0.22"/><rect x="3.5" y="10.4" width="5" height="3.2" rx="1.6" fill="currentColor" fill-opacity="0.22"/><rect x="3.5" y="16.2" width="2.8" height="3.2" rx="1.4" fill="currentColor" fill-opacity="0.22"/><path d="M15.5 6.2h5M12.5 12h8M10.3 17.8h10.2"/>`},
	"terminal":  {paths: `<rect x="3.5" y="4.5" width="17" height="15" rx="3" fill="currentColor" fill-opacity="0.22"/><path d="M7.5 9.5l2.8 2.5-2.8 2.5M12.5 15h4"/>`},
	"service":   {paths: `<path d="M12 3.2l7.6 4.4v8.8L12 20.8l-7.6-4.4V7.6z" fill="currentColor" fill-opacity="0.22"/><circle cx="12" cy="12" r="3"/>`},
	"apps":      {paths: `<rect x="3.5" y="3.5" width="7" height="7" rx="2" fill="currentColor" fill-opacity="0.22"/><rect x="13.5" y="3.5" width="7" height="7" rx="2" fill="currentColor" fill-opacity="0.22"/><rect x="3.5" y="13.5" width="7" height="7" rx="2" fill="currentColor" fill-opacity="0.22"/><rect x="13.5" y="13.5" width="7" height="7" rx="2" fill="currentColor" fill-opacity="0.22"/>`},
	// The home folder.
	"home": {paths: `<path d="M3.8 10.8L12 3.8l8.2 7v8.2a1.5 1.5 0 0 1-1.5 1.5h-4.4v-5.7h-4.6v5.7H5.3a1.5 1.5 0 0 1-1.5-1.5z" fill="currentColor" fill-opacity="0.22"/>`},
	// The downloads folder.
	"downloads": {paths: `<path d="M4.5 14.5v3a2.5 2.5 0 0 0 2.5 2.5h10a2.5 2.5 0 0 0 2.5-2.5v-3" fill="currentColor" fill-opacity="0.22"/><path d="M12 3.5v11.5M7.5 10.5L12 15l4.5-4.5"/>`},
	// pause stops the live charts, and play lets them go on.
	"pause": {paths: `<path d="M9 6.2v11.6M15 6.2v11.6" stroke-width="3"/>`},
	"play":  {paths: `<path d="M8.5 5.8l9.5 6.2-9.5 6.2z" fill="currentColor"/>`},
	// Two sheets, the back one showing at its corner: copy as text.
	"copy": {paths: `<rect x="8.5" y="8.5" width="11.5" height="11.5" rx="2.6" fill="currentColor" fill-opacity="0.22"/><path d="M5.6 15.5A1.8 1.8 0 0 1 4 13.7V6.4A2.4 2.4 0 0 1 6.4 4h7.3a1.8 1.8 0 0 1 1.8 1.6"/>`},
}
