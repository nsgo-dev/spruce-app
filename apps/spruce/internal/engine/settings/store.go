package settings

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	fileMode = 0o600
	dirMode  = 0o700
)

// Store keeps the settings file. It is safe for concurrent use.
type Store struct {
	path     string
	home     string
	defaults func() AppSettings
	log      *slog.Logger

	mu      sync.Mutex
	loaded  bool
	cur     AppSettings
	problem LoadProblem
	subs    map[chan AppSettings]struct{}
}

// LoadProblemKind says why the settings file could not be used.
type LoadProblemKind string

const (
	// LoadCorrupt: the file does not decode. A copy of it was kept, and the next Set replaces it.
	LoadCorrupt LoadProblemKind = "corrupt"
	// LoadUnreadable: the file is there but cannot be read, or not be copied. Nothing replaces it until a read succeeds.
	LoadUnreadable LoadProblemKind = "unreadable"
)

// LoadProblem says why the defaults apply in place of the user's settings, among them no exclusions; the zero value is no problem.
type LoadProblem struct {
	Kind LoadProblemKind
	// Copy is where the corrupt file was kept.
	Copy string
}

var (
	// ErrUnreadable is what a write fails with while the file cannot be read: it would replace settings nobody has seen.
	ErrUnreadable = errors.New("settings: the file cannot be read, so it is not replaced")
	// ErrReloaded is what Set fails with when the file could be read again just then: next was made from the defaults, so storing it would lose the settings read.
	ErrReloaded = errors.New("settings: the file was read again")
	// ErrCorrupt is what Set fails with when the file could be read again just then but does not decode: a copy of it was kept, and the defaults still apply.
	ErrCorrupt = errors.New("settings: the file is corrupt")
)

// Open returns a Store for the file at path; home expands "~" in paths. defaults supplies the settings the file does not (usually func() AppSettings { return Defaults(home) }); it is called once, on first use.
func Open(path, home string, defaults func() AppSettings) (*Store, error) {
	if path == "" {
		return nil, errors.New("settings: empty path")
	}
	if defaults == nil {
		return nil, errors.New("settings: nil defaults")
	}
	return &Store{
		path:     filepath.Clean(path),
		home:     home,
		defaults: defaults,
		log:      slog.Default().With("component", "settings"),
		subs:     make(map[chan AppSettings]struct{}),
	}, nil
}

// Get returns the current settings.
func (s *Store) Get() AppSettings {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.loadLocked()
	return clone(s.cur)
}

// Set normalizes next, writes it and notifies subscribers when it differs from the current settings. It returns what is stored; on a write error the settings stay as they were.
func (s *Store) Set(next AppSettings) (AppSettings, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.loadLocked()
	if err := s.readAgainLocked(); err != nil {
		return clone(s.cur), err
	}
	return s.setLocked(next)
}

// Problem returns why the file could not be used, until a Set, an Update or a Reset stored settings again.
func (s *Store) Problem() LoadProblem {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.loadLocked()
	return s.problem
}

// readAgainLocked reads a file that could not be read once more before a write: nil when the settings were known already or there is no file any more, ErrReloaded when they are known now, ErrCorrupt when the file turned out not to decode, ErrUnreadable when it still cannot be read.
func (s *Store) readAgainLocked() error {
	if s.problem.Kind != LoadUnreadable {
		return nil
	}
	s.loaded = false
	s.loadLocked()
	if s.problem.Kind == LoadUnreadable {
		return ErrUnreadable
	}
	s.announceLocked()
	if s.problem.Kind == LoadCorrupt {
		return ErrCorrupt
	}
	if _, err := os.Stat(s.path); errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return ErrReloaded
}

func (s *Store) announceLocked() {
	for ch := range s.subs {
		offer(ch, clone(s.cur))
	}
}

// Update applies fn to a copy of the current settings and stores the result as Set does.
func (s *Store) Update(fn func(*AppSettings)) (AppSettings, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.loadLocked()
	if err := s.readAgainLocked(); errors.Is(err, ErrUnreadable) {
		return clone(s.cur), err
	}
	next := clone(s.cur)
	fn(&next)
	return s.setLocked(next)
}

// Reset stores the defaults, but for a RetentionDays longer than the default, which stays: resetting the settings leaves the history as it is, and the default would delete its older runs at once.
func (s *Store) Reset() (AppSettings, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.loadLocked()
	if err := s.readAgainLocked(); errors.Is(err, ErrUnreadable) {
		return clone(s.cur), err
	}
	next := s.defaults()
	next.History.RetentionDays = max(next.History.RetentionDays, s.cur.History.RetentionDays)
	return s.setLocked(next)
}

func (s *Store) setLocked(next AppSettings) (AppSettings, error) {
	next = Normalize(next, s.home)
	if equal(next, s.cur) && s.problem.Kind == "" {
		if _, err := os.Stat(s.path); err == nil {
			return clone(s.cur), nil
		}
	}
	if err := s.writeLocked(next); err != nil {
		return clone(s.cur), err
	}
	s.cur, s.problem = next, LoadProblem{}
	s.announceLocked()
	return clone(next), nil
}

// loadLocked reads the file once; a missing one leaves the defaults, one that cannot be used the defaults and a problem.
func (s *Store) loadLocked() {
	if s.loaded {
		return
	}
	s.loaded = true
	s.problem = LoadProblem{}
	base := s.defaults()
	s.cur = Normalize(base, s.home)
	data, err := os.ReadFile(s.path)
	if errors.Is(err, fs.ErrNotExist) {
		return
	}
	if err != nil {
		s.log.Warn("cannot read settings, using defaults", "path", s.path, "err", err)
		s.failLocked(LoadProblem{Kind: LoadUnreadable})
		return
	}
	// Decoding over the defaults keeps them for fields the file lacks.
	file := clone(base)
	if err := json.Unmarshal(data, &file); err != nil {
		s.log.Warn("settings file is corrupt, using defaults", "path", s.path, "err", err)
		kept, err := s.keepCorrupt(data)
		if err != nil {
			s.log.Warn("cannot copy the corrupt settings file", "err", err)
			s.failLocked(LoadProblem{Kind: LoadUnreadable})
			return
		}
		s.failLocked(LoadProblem{Kind: LoadCorrupt, Copy: kept})
		return
	}
	if file.Version > SchemaVersion {
		s.log.Info("settings file is from a newer version; reading what this version knows", "path", s.path, "version", file.Version)
	}
	migrateLegacyIndicators(data, &file)
	s.cur = Normalize(file, s.home)
}

// failLocked records p. The history then keeps every run for as long as it can: the retention the user chose is unknown, and the default would delete older runs at once.
func (s *Store) failLocked(p LoadProblem) {
	s.problem = p
	s.cur.History.RetentionDays = MaxRetentionDays
}

// keepCorrupt copies the corrupt file's data beside it and returns the copy's path. The app and the command line each read the file, and again at every start until something is stored, so a copy with the same data is used again.
func (s *Store) keepCorrupt(data []byte) (string, error) {
	prefix := filepath.Base(s.path) + ".corrupt-"
	dir := filepath.Dir(s.path)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", err
	}
	for _, e := range entries {
		if !strings.HasPrefix(e.Name(), prefix) || !e.Type().IsRegular() {
			continue
		}
		path := filepath.Join(dir, e.Name())
		if old, err := os.ReadFile(path); err == nil && bytes.Equal(old, data) {
			return path, nil
		}
	}
	path := filepath.Join(dir, prefix+time.Now().Format("20060102-150405"))
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, fileMode)
	if err != nil {
		return "", err
	}
	_, err = f.Write(data)
	if err = errors.Join(err, f.Sync(), f.Close()); err != nil {
		return "", errors.Join(err, os.Remove(path))
	}
	return path, nil
}

// migrateLegacyIndicators preserves v0.3.0 health.indicators booleans when loading a settings file that does not yet have a tray section.
func migrateLegacyIndicators(data []byte, dst *AppSettings) {
	var legacy struct {
		Tray   json.RawMessage `json:"tray"`
		Health struct {
			Indicators *struct {
				CPU     *bool `json:"cpu"`
				Memory  *bool `json:"memory"`
				Network *bool `json:"network"`
				Disk    *bool `json:"disk"`
			} `json:"indicators"`
		} `json:"health"`
	}
	if err := json.Unmarshal(data, &legacy); err != nil || len(legacy.Tray) > 0 || legacy.Health.Indicators == nil {
		return
	}
	ind := legacy.Health.Indicators
	if ind.CPU != nil {
		dst.Tray.CPU.Enabled = *ind.CPU
	}
	if ind.Memory != nil {
		dst.Tray.Memory.Enabled = *ind.Memory
	}
	if ind.Network != nil {
		dst.Tray.Network.Enabled = *ind.Network
	}
	if ind.Disk != nil {
		dst.Tray.Disk.Enabled = *ind.Disk
	}
}

// writeLocked replaces the file through a temporary file in the same folder and a rename.
func (s *Store) writeLocked(v AppSettings) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return fmt.Errorf("settings: encode: %w", err)
	}
	data = append(data, '\n')
	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, dirMode); err != nil {
		return fmt.Errorf("settings: create directory: %w", err)
	}
	tmp, err := os.CreateTemp(dir, filepath.Base(s.path)+".*.tmp")
	if err != nil {
		return fmt.Errorf("settings: create temporary file: %w", err)
	}
	name := tmp.Name()
	fail := func(step string, err error) error {
		tmp.Close()
		os.Remove(name)
		return fmt.Errorf("settings: %s: %w", step, err)
	}
	if err := tmp.Chmod(fileMode); err != nil && !errors.Is(err, errors.ErrUnsupported) {
		return fail("set file mode", err)
	}
	if _, err := tmp.Write(data); err != nil {
		return fail("write temporary file", err)
	}
	if err := tmp.Sync(); err != nil {
		return fail("sync temporary file", err)
	}
	if err := tmp.Close(); err != nil {
		os.Remove(name)
		return fmt.Errorf("settings: close temporary file: %w", err)
	}
	if err := os.Rename(name, s.path); err != nil {
		os.Remove(name)
		return fmt.Errorf("settings: replace file: %w", err)
	}
	return nil
}

// Subscribe returns a channel holding the current settings and then every changed value, and a function that unsubscribes and closes it. A slow subscriber misses intermediate values, never the latest.
func (s *Store) Subscribe() (<-chan AppSettings, func()) {
	ch := make(chan AppSettings, 1)
	s.mu.Lock()
	s.loadLocked()
	s.subs[ch] = struct{}{}
	ch <- clone(s.cur)
	s.mu.Unlock()
	var once sync.Once
	return ch, func() {
		once.Do(func() {
			s.mu.Lock()
			delete(s.subs, ch)
			close(ch)
			s.mu.Unlock()
		})
	}
}

// offer replaces whatever ch holds with v. Only the Store sends, under its lock, so the send after draining cannot block.
func offer(ch chan AppSettings, v AppSettings) {
	select {
	case <-ch:
	default:
	}
	ch <- v
}

func clone(s AppSettings) AppSettings {
	s.Cleanup.Exclusions = slices.Clone(s.Cleanup.Exclusions)
	s.Cleanup.DevProjectRoots = slices.Clone(s.Cleanup.DevProjectRoots)
	s.Cleanup.InstallerRoots = slices.Clone(s.Cleanup.InstallerRoots)
	return s
}

func equal(a, b AppSettings) bool {
	return a.Version == b.Version && a.Health == b.Health && a.History == b.History && a.General == b.General &&
		a.Background == b.Background && a.Automation == b.Automation && a.Tray == b.Tray &&
		a.Cleanup.DevArtifactMinAgeDays == b.Cleanup.DevArtifactMinAgeDays && a.Cleanup.LargeFileMinMB == b.Cleanup.LargeFileMinMB &&
		slices.Equal(a.Cleanup.Exclusions, b.Cleanup.Exclusions) && slices.Equal(a.Cleanup.DevProjectRoots, b.Cleanup.DevProjectRoots) &&
		slices.Equal(a.Cleanup.InstallerRoots, b.Cleanup.InstallerRoots)
}
