package editor

import (
	"math"
	"time"

	"github.com/mcxen/AcayCut/internal/media"
)

const (
	playbackEndEpsilon      = 0.02
	defaultSeekGuardTimeout = 1200 * time.Millisecond
	seekGuardBackTolerance  = 0.15
	seekGuardAheadTolerance = 0.35
)

// playbackPlan describes where PlayFromCurrent should start, stop, loop,
// and whether selection should sync to a different segment covering the playhead.
type playbackPlan struct {
	Valid           bool
	StartPos        float64
	EndPos          float64
	LoopStart       float64
	SegmentID       int
	SelectSegmentID int
	InSegment       bool
	Speed           float64
	Volume          float64
}

func segmentCoversPlayhead(seg media.ClipSegment, pos float64) bool {
	dur := seg.End - seg.Start
	if dur <= 0 {
		return false
	}
	tol := math.Min(playbackEndEpsilon, dur*0.25)
	return pos >= seg.Start-1e-6 && pos < seg.End-tol
}

// resolvePlaybackPlan resolves playback from the current playhead position without
// snapping back to the selected segment's start:
//   - If pos is inside the selected segment, play from pos to seg.End.
//   - Else if pos is inside another segment, sync selection to that segment and play from pos to its End.
//   - Else if pos is in a gap or outside all segments before video EOF, play from pos to video duration.
//   - Only when pos is already at video EOF does playback wrap (to the selected segment's start if it ends at EOF, or 0).
func resolvePlaybackPlan(pos, duration float64, segments []media.ClipSegment, selectedID int) playbackPlan {
	if duration <= 0 {
		return playbackPlan{}
	}
	pos = clampF(pos, 0, duration)

	var selectedSeg *media.ClipSegment
	for i := range segments {
		if segments[i].ID == selectedID {
			selectedSeg = &segments[i]
			break
		}
	}

	// 1. Inside currently selected segment.
	if selectedSeg != nil && segmentCoversPlayhead(*selectedSeg, pos) {
		return playbackPlan{
			Valid:     true,
			StartPos:  math.Max(selectedSeg.Start, pos),
			EndPos:    selectedSeg.End,
			LoopStart: selectedSeg.Start,
			SegmentID: selectedSeg.ID,
			InSegment: true,
			Speed:     math.Max(0.25, selectedSeg.Speed),
			Volume:    clampF(selectedSeg.Volume, 0, 2),
		}
	}

	// 2. Inside another segment -> sync selection to it, keep current playhead.
	for _, seg := range segments {
		if seg.ID == selectedID {
			continue
		}
		if segmentCoversPlayhead(seg, pos) {
			return playbackPlan{
				Valid:           true,
				StartPos:        math.Max(seg.Start, pos),
				EndPos:          seg.End,
				LoopStart:       seg.Start,
				SegmentID:       seg.ID,
				SelectSegmentID: seg.ID,
				InSegment:       true,
				Speed:           math.Max(0.25, seg.Speed),
				Volume:          clampF(seg.Volume, 0, 2),
			}
		}
	}

	// 3. In a gap / outside all segments, with remaining video ahead.
	if pos < duration-playbackEndEpsilon {
		return playbackPlan{
			Valid:     true,
			StartPos:  pos,
			EndPos:    duration,
			LoopStart: 0,
			InSegment: false,
			Speed:     1.0,
			Volume:    1.0,
		}
	}

	// 4. At video EOF: wrap so pressing Play at the very end still starts playback.
	if selectedSeg != nil && selectedSeg.End >= duration-playbackEndEpsilon && selectedSeg.End-selectedSeg.Start > 0 {
		return playbackPlan{
			Valid:     true,
			StartPos:  selectedSeg.Start,
			EndPos:    selectedSeg.End,
			LoopStart: selectedSeg.Start,
			SegmentID: selectedSeg.ID,
			InSegment: true,
			Speed:     math.Max(0.25, selectedSeg.Speed),
			Volume:    clampF(selectedSeg.Volume, 0, 2),
		}
	}
	if len(segments) > 0 {
		for _, seg := range segments {
			if segmentCoversPlayhead(seg, 0) {
				selChange := 0
				if seg.ID != selectedID {
					selChange = seg.ID
				}
				return playbackPlan{
					Valid:           true,
					StartPos:        0,
					EndPos:          seg.End,
					LoopStart:       seg.Start,
					SegmentID:       seg.ID,
					SelectSegmentID: selChange,
					InSegment:       true,
					Speed:           math.Max(0.25, seg.Speed),
					Volume:          clampF(seg.Volume, 0, 2),
				}
			}
		}
	}
	return playbackPlan{
		Valid:     true,
		StartPos:  0,
		EndPos:    duration,
		LoopStart: 0,
		InSegment: false,
		Speed:     1.0,
		Volume:    1.0,
	}
}

// shouldIssueNativeSeek avoids redundant async re-seeks right before Play when
// the native player is already positioned at targetPos and has not ended.
func shouldIssueNativeSeek(currentPos, targetPos float64, ended bool) bool {
	if ended {
		return true
	}
	return math.Abs(currentPos-targetPos) > 0.05
}

// playbackSeekGuard prevents stale native player Position()/Ended() readings
// immediately after Seek+Play from snapping the UI Playhead back to 0 or an old position.
type playbackSeekGuard struct {
	active    bool
	targetPos float64
	rate      float64
	startedAt time.Time
	timeout   time.Duration
}

func (g *playbackSeekGuard) Arm(targetPos, rate float64, now time.Time) {
	if rate <= 0 {
		rate = 1
	}
	g.active = true
	g.targetPos = math.Max(0, targetPos)
	g.rate = math.Max(0.25, rate)
	g.startedAt = now
	if g.timeout <= 0 {
		g.timeout = defaultSeekGuardTimeout
	}
}

func (g *playbackSeekGuard) Clear() {
	g.active = false
}

func (g *playbackSeekGuard) Active() bool {
	return g.active
}

// Resolve filters a native player's reported position and ended state while a seek
// is settling. Until the player reports a position near targetPos (or the guard
// times out), effectivePos stays at targetPos and stale Ended flags are ignored.
func (g *playbackSeekGuard) Resolve(reportedPos float64, ended bool, now time.Time) (effectivePos float64, settled bool, ignoreEnded bool) {
	if !g.active {
		return reportedPos, true, false
	}
	elapsed := now.Sub(g.startedAt)
	if elapsed < 0 {
		elapsed = 0
	}
	timeout := g.timeout
	if timeout <= 0 {
		timeout = defaultSeekGuardTimeout
	}
	expected := g.targetPos + elapsed.Seconds()*g.rate
	low := g.targetPos - seekGuardBackTolerance
	high := expected + seekGuardAheadTolerance

	if reportedPos >= low && reportedPos <= high {
		g.active = false
		if reportedPos < g.targetPos {
			return g.targetPos, true, false
		}
		return reportedPos, true, false
	}
	if elapsed >= timeout {
		g.active = false
		return reportedPos, true, false
	}
	return g.targetPos, false, true
}
