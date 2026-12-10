package mocks

import (
	"time"
)

// MockAudioManager implements audio.Manager for testing
type MockAudioManager struct {
	PlayedPaths         []string
	PausedAllCount      int
	PausedCurrentCount  int
	ResumedCurrentCount int
	FadeOutCurrentCalls int
	FadeInCurrentCalls  int
	FadeInCalls         []MockFadeInCall
	PlayMusicFadeCalls  []MockPlayMusicFadeCall
	VolumeSet           float64
	PlayingPaths        map[string]bool
	LoopSettings        map[string]bool
	StopAllCount        int
	StopAllMusicCount   int
}

type MockFadeInCall struct {
	Path     string
	Duration time.Duration
}

type MockPlayMusicFadeCall struct {
	Path     string
	Loop     bool
	Duration time.Duration
}

func NewMockAudioManager() *MockAudioManager {
	return &MockAudioManager{
		PlayedPaths:  make([]string, 0),
		PlayingPaths: make(map[string]bool),
		LoopSettings: make(map[string]bool),
	}
}

func (m *MockAudioManager) PlayMusic(path string, loop bool) {
	m.PlayedPaths = append(m.PlayedPaths, path)
	m.PlayingPaths[path] = true
	m.LoopSettings[path] = loop
}

func (m *MockAudioManager) PlaySound(path string) {
	m.PlayedPaths = append(m.PlayedPaths, path)
}

func (m *MockAudioManager) PlaySoundAtVolume(path string, _ float64) {
	m.PlayedPaths = append(m.PlayedPaths, path)
}

func (m *MockAudioManager) PauseCurrentMusic() {
	m.PausedCurrentCount++
}

func (m *MockAudioManager) ResumeCurrentMusic() {
	m.ResumedCurrentCount++
}

func (m *MockAudioManager) FadeOutCurrentTrack(_ time.Duration) {
	m.FadeOutCurrentCalls++
}

func (m *MockAudioManager) FadeInCurrentTrack(_ time.Duration) {
	m.FadeInCurrentCalls++
}

func (m *MockAudioManager) FadeIn(path string, duration time.Duration) {
	m.FadeInCalls = append(m.FadeInCalls, MockFadeInCall{Path: path, Duration: duration})
}

func (m *MockAudioManager) PlayMusicFade(path string, loop bool, duration time.Duration) {
	m.PlayMusicFadeCalls = append(m.PlayMusicFadeCalls, MockPlayMusicFadeCall{Path: path, Loop: loop, Duration: duration})
	m.PlayedPaths = append(m.PlayedPaths, path)
	m.PlayingPaths[path] = true
	m.LoopSettings[path] = loop
}

func (m *MockAudioManager) IsPlaying(path string) bool {
	return m.PlayingPaths[path]
}

func (m *MockAudioManager) IsPaused(path string) bool {
	return false
}

func (m *MockAudioManager) SetVolume(volume float64) {
	m.VolumeSet = volume
}

func (m *MockAudioManager) Volume() float64 {
	return m.VolumeSet
}

func (m *MockAudioManager) PauseAll() {
	m.PausedAllCount++
}

func (m *MockAudioManager) FadeOutAll(duration time.Duration) {
	// Mock implementation - no-op
}

func (m *MockAudioManager) Stop(path string) {
	delete(m.PlayingPaths, path)
}

func (m *MockAudioManager) StopAll() {
	m.PlayingPaths = make(map[string]bool)
	m.StopAllCount++
}

func (m *MockAudioManager) StopAllMusic() {
	m.PlayingPaths = make(map[string]bool)
	m.StopAllMusicCount++
}
