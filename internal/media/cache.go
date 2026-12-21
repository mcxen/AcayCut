package media

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	workDirPrefix      = "acaycut-"
	staleWorkDirMaxAge = 24 * time.Hour
)

var (
	workRootOnce sync.Once
	workRoot     string
)

// WorkDirRoot returns the per-user scratch root for large intermediate media files
// (slimming reference clips, smart-cut/merge parts, 2-pass stats). It prefers the OS
// user cache directory (Linux: $XDG_CACHE_HOME or ~/.cache/AcayCut/work, Windows:
// %LocalAppData%\AcayCut\work, macOS: ~/Library/Caches/AcayCut/work) instead of the
// system temp directory, which is frequently a small RAM-backed tmpfs. Set
// ACAYCUT_WORK_DIR to override. Stale leftovers from crashed sessions are pruned once.
func WorkDirRoot() string {
	workRootOnce.Do(func() {
		candidates := []string{}
		if env := strings.TrimSpace(os.Getenv("ACAYCUT_WORK_DIR")); env != "" {
			candidates = append(candidates, env)
		}
		if cacheDir, err := os.UserCacheDir(); err == nil && cacheDir != "" {
			candidates = append(candidates, filepath.Join(cacheDir, "AcayCut", "work"))
		}
		for _, dir := range candidates {
			if err := os.MkdirAll(dir, 0o700); err == nil {
				workRoot = dir
				break
			}
		}
		if workRoot == "" {
			workRoot = os.TempDir()
		}
		pruneStaleWorkDirs(workRoot, staleWorkDirMaxAge)
		if tmp := os.TempDir(); filepath.Clean(tmp) != filepath.Clean(workRoot) {
			// Older builds wrote scratch data to the system temp dir; clean those leftovers too.
			pruneStaleWorkDirs(tmp, staleWorkDirMaxAge)
		}
	})
	return workRoot
}

// MkdirWork creates a new scratch directory under WorkDirRoot. pattern follows os.MkdirTemp.
func MkdirWork(pattern string) (string, error) {
	return os.MkdirTemp(WorkDirRoot(), pattern)
}

func pruneStaleWorkDirs(root string, maxAge time.Duration) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return
	}
	cutoff := time.Now().Add(-maxAge)
	for _, e := range entries {
		if !e.IsDir() || !strings.HasPrefix(e.Name(), workDirPrefix) {
			continue
		}
		st, err := e.Info()
		if err != nil || st.ModTime().After(cutoff) {
			continue
		}
		_ = os.RemoveAll(filepath.Join(root, e.Name()))
	}
}

type fileFingerprint struct {
	path        string
	size        int64
	modTimeNano int64
}

func statFingerprint(path string) (fileFingerprint, bool) {
	if path == "" {
		return fileFingerprint{}, false
	}
	clean := filepath.Clean(path)
	st, err := os.Stat(clean)
	if err != nil || st.IsDir() {
		return fileFingerprint{}, false
	}
	return fileFingerprint{
		path:        clean,
		size:        st.Size(),
		modTimeNano: st.ModTime().UnixNano(),
	}, true
}

type probeCacheEntry struct {
	info     VideoInfo
	lastUsed time.Time
}

type keyframeCacheEntry struct {
	kfs      []float64
	lastUsed time.Time
}

type slimRefKey struct {
	fp          fileFingerprint
	resW        int
	resH        int
	square      bool
	deinterlace bool
	sampleCount int
	sampleDurMs int64
}

type slimRefSample struct {
	path       string
	duration   float64
	start      float64
	complexity float64
	isRawY4M   bool
}

type slimRefEntry struct {
	dir       string
	samples   []slimRefSample
	order     []int // sample indices sorted descending by complexity (hardest first)
	sizeBytes int64
	inUse     int
	lastUsed  time.Time
}

type slimEvalKey struct {
	fp          fileFingerprint
	encoder     string
	preset      string
	deinterlace bool
	useGPU      bool
	hwEncoder   string
	sampleCount int
	sampleDurMs int64
}

type slimSampleKey struct {
	resIdx int
	crf    int
	sample int
}

type slimSampleVal struct {
	ssim  float64
	bytes int64
	dur   float64
}

type slimEvalEntry struct {
	samples  map[slimSampleKey]slimSampleVal
	lastUsed time.Time
}

const (
	maxProbeCacheEntries    = 64
	maxKeyframeCacheEntries = 32
	maxSlimRefCacheEntries  = 4
	maxSlimRefCacheBytes    = 512 * 1024 * 1024 // 512 MB cap for cached Y4M/MKV reference clips
	maxSlimEvalCacheEntries = 64
)

var (
	probeCacheMu sync.Mutex
	probeCache   = make(map[fileFingerprint]probeCacheEntry)

	keyframeCacheMu sync.Mutex
	keyframeCache   = make(map[fileFingerprint]keyframeCacheEntry)

	slimRefCacheMu sync.Mutex
	slimRefCache   = make(map[slimRefKey]*slimRefEntry)

	slimEvalCacheMu sync.Mutex
	slimEvalCache   = make(map[slimEvalKey]*slimEvalEntry)
)

func cloneVideoInfo(info VideoInfo) VideoInfo {
	cp := info
	if info.VideoBitrate != nil {
		v := *info.VideoBitrate
		cp.VideoBitrate = &v
	}
	if info.AudioBitrate != nil {
		v := *info.AudioBitrate
		cp.AudioBitrate = &v
	}
	if len(info.AudioStreams) > 0 {
		cp.AudioStreams = make([]AudioStreamInfo, len(info.AudioStreams))
		for i, st := range info.AudioStreams {
			cp.AudioStreams[i] = st
			if st.Bitrate != nil {
				v := *st.Bitrate
				cp.AudioStreams[i].Bitrate = &v
			}
		}
	}
	if len(info.SubtitleStreams) > 0 {
		cp.SubtitleStreams = append([]SubtitleStreamInfo(nil), info.SubtitleStreams...)
	}
	return cp
}

func getCachedProbe(fp fileFingerprint) (VideoInfo, bool) {
	probeCacheMu.Lock()
	defer probeCacheMu.Unlock()
	ent, ok := probeCache[fp]
	if !ok {
		return VideoInfo{}, false
	}
	ent.lastUsed = time.Now()
	probeCache[fp] = ent
	return cloneVideoInfo(ent.info), true
}

func putCachedProbe(fp fileFingerprint, info VideoInfo) {
	probeCacheMu.Lock()
	defer probeCacheMu.Unlock()
	if len(probeCache) >= maxProbeCacheEntries {
		var oldestKey fileFingerprint
		var oldestTime time.Time
		first := true
		for k, v := range probeCache {
			if first || v.lastUsed.Before(oldestTime) {
				oldestKey = k
				oldestTime = v.lastUsed
				first = false
			}
		}
		if !first {
			delete(probeCache, oldestKey)
		}
	}
	probeCache[fp] = probeCacheEntry{
		info:     cloneVideoInfo(info),
		lastUsed: time.Now(),
	}
}

func getCachedKeyframes(fp fileFingerprint) ([]float64, bool) {
	keyframeCacheMu.Lock()
	defer keyframeCacheMu.Unlock()
	ent, ok := keyframeCache[fp]
	if !ok {
		return nil, false
	}
	ent.lastUsed = time.Now()
	keyframeCache[fp] = ent
	out := make([]float64, len(ent.kfs))
	copy(out, ent.kfs)
	return out, true
}

func putCachedKeyframes(fp fileFingerprint, kfs []float64) {
	keyframeCacheMu.Lock()
	defer keyframeCacheMu.Unlock()
	if len(keyframeCache) >= maxKeyframeCacheEntries {
		var oldestKey fileFingerprint
		var oldestTime time.Time
		first := true
		for k, v := range keyframeCache {
			if first || v.lastUsed.Before(oldestTime) {
				oldestKey = k
				oldestTime = v.lastUsed
				first = false
			}
		}
		if !first {
			delete(keyframeCache, oldestKey)
		}
	}
	cp := make([]float64, len(kfs))
	copy(cp, kfs)
	keyframeCache[fp] = keyframeCacheEntry{
		kfs:      cp,
		lastUsed: time.Now(),
	}
}

func dirSizeBytes(samples []slimRefSample) int64 {
	var total int64
	for _, s := range samples {
		if st, err := os.Stat(s.path); err == nil {
			total += st.Size()
		}
	}
	return total
}

func slimRefCacheTotalBytesLocked() int64 {
	var total int64
	for _, ent := range slimRefCache {
		if ent != nil {
			total += ent.sizeBytes
		}
	}
	return total
}

func evictSlimRefsLocked(keepKey slimRefKey, incomingBytes int64) {
	for len(slimRefCache) >= maxSlimRefCacheEntries || (slimRefCacheTotalBytesLocked()+incomingBytes > maxSlimRefCacheBytes && len(slimRefCache) > 0) {
		var oldestKey slimRefKey
		var oldestTime time.Time
		first := true
		for k, v := range slimRefCache {
			if k == keepKey || v == nil || v.inUse > 0 {
				continue
			}
			if first || v.lastUsed.Before(oldestTime) {
				oldestKey = k
				oldestTime = v.lastUsed
				first = false
			}
		}
		if first {
			break
		}
		if evicted := slimRefCache[oldestKey]; evicted != nil && evicted.dir != "" {
			_ = os.RemoveAll(evicted.dir)
		}
		delete(slimRefCache, oldestKey)
	}
}

func acquireCachedSlimRefs(key slimRefKey) ([]slimRefSample, []int, func(), bool) {
	slimRefCacheMu.Lock()
	defer slimRefCacheMu.Unlock()
	ent, ok := slimRefCache[key]
	if !ok || ent == nil || len(ent.samples) == 0 {
		return nil, nil, nil, false
	}
	for _, s := range ent.samples {
		if st, err := os.Stat(s.path); err != nil || st.Size() <= 0 {
			if ent.inUse == 0 {
				delete(slimRefCache, key)
				if ent.dir != "" {
					_ = os.RemoveAll(ent.dir)
				}
			}
			return nil, nil, nil, false
		}
	}
	ent.inUse++
	ent.lastUsed = time.Now()
	samples := append([]slimRefSample(nil), ent.samples...)
	order := append([]int(nil), ent.order...)
	released := false
	release := func() {
		slimRefCacheMu.Lock()
		defer slimRefCacheMu.Unlock()
		if released {
			return
		}
		released = true
		if ent.inUse > 0 {
			ent.inUse--
		}
		ent.lastUsed = time.Now()
	}
	return samples, order, release, true
}

func putAndAcquireCachedSlimRefs(key slimRefKey, dir string, samples []slimRefSample, order []int) func() {
	sizeBytes := dirSizeBytes(samples)
	if sizeBytes > maxSlimRefCacheBytes {
		// A single oversized reference set is never retained; delete it once analysis is done.
		var once sync.Once
		return func() {
			once.Do(func() { _ = os.RemoveAll(dir) })
		}
	}
	slimRefCacheMu.Lock()
	defer slimRefCacheMu.Unlock()
	if old, exists := slimRefCache[key]; exists && old != nil && old.dir != "" && old.dir != dir && old.inUse == 0 {
		_ = os.RemoveAll(old.dir)
	}
	evictSlimRefsLocked(key, sizeBytes)
	ent := &slimRefEntry{
		dir:       dir,
		samples:   append([]slimRefSample(nil), samples...),
		order:     append([]int(nil), order...),
		sizeBytes: sizeBytes,
		inUse:     1,
		lastUsed:  time.Now(),
	}
	slimRefCache[key] = ent
	released := false
	return func() {
		slimRefCacheMu.Lock()
		defer slimRefCacheMu.Unlock()
		if released {
			return
		}
		released = true
		if ent.inUse > 0 {
			ent.inUse--
		}
		ent.lastUsed = time.Now()
		evictSlimRefsLocked(slimRefKey{}, 0)
	}
}

func getCachedSlimSample(key slimEvalKey, sk slimSampleKey) (slimSampleVal, bool) {
	slimEvalCacheMu.Lock()
	defer slimEvalCacheMu.Unlock()
	ent, ok := slimEvalCache[key]
	if !ok || ent == nil {
		return slimSampleVal{}, false
	}
	val, found := ent.samples[sk]
	if !found {
		return slimSampleVal{}, false
	}
	ent.lastUsed = time.Now()
	return val, true
}

func putCachedSlimSample(key slimEvalKey, sk slimSampleKey, val slimSampleVal) {
	slimEvalCacheMu.Lock()
	defer slimEvalCacheMu.Unlock()
	ent, ok := slimEvalCache[key]
	if !ok || ent == nil {
		for len(slimEvalCache) >= maxSlimEvalCacheEntries {
			var oldestKey slimEvalKey
			var oldestTime time.Time
			first := true
			for k, v := range slimEvalCache {
				if first || v.lastUsed.Before(oldestTime) {
					oldestKey = k
					oldestTime = v.lastUsed
					first = false
				}
			}
			if first {
				break
			}
			delete(slimEvalCache, oldestKey)
		}
		ent = &slimEvalEntry{
			samples: make(map[slimSampleKey]slimSampleVal),
		}
		slimEvalCache[key] = ent
	}
	ent.samples[sk] = val
	ent.lastUsed = time.Now()
}

// CleanupCaches removes any cached temporary reference clips and clears in-memory media caches.
func CleanupCaches() {
	slimRefCacheMu.Lock()
	for k, ent := range slimRefCache {
		if ent != nil && ent.dir != "" {
			_ = os.RemoveAll(ent.dir)
		}
		delete(slimRefCache, k)
	}
	slimRefCacheMu.Unlock()

	slimEvalCacheMu.Lock()
	clear(slimEvalCache)
	slimEvalCacheMu.Unlock()

	probeCacheMu.Lock()
	clear(probeCache)
	probeCacheMu.Unlock()

	keyframeCacheMu.Lock()
	clear(keyframeCache)
	keyframeCacheMu.Unlock()
}
