package main

import (
	"errors"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func TestViewRendersAllStates(t *testing.T) {
	proj := ProjectInfo{Name: "Alpha", Path: `C:\proj\Alpha.pcwex`, Type: TypePCWEX, Version: "2025.0.0"}

	mk := func(state AppState) model {
		m := initialModel(nil)
		m.width, m.height = 100, 30
		m.config = Config{WorkDir: `C:\proj`}
		m.state = state
		return m
	}

	launching := initialModel(&proj)
	launching.width, launching.height = 100, 30

	listScanning := mk(StateList)
	listScanning.scanning = true

	updating := mk(StateUpdating)
	updating.updateVer = "v1.2.3"
	updating.updateTotal = 1000
	updating.updateDownloaded = 500

	errored := mk(StateError)
	errored.err = errors.New("boom")

	cases := []struct {
		name string
		m    model
	}{
		{"config", mk(StateConfig)},
		{"list-scanning", listScanning},
		{"list-empty", mk(StateList)},
		{"update-found", func() model { m := mk(StateUpdateFound); m.updateVer = "v1.2.3"; return m }()},
		{"updating", updating},
		{"launching", launching},
		{"kill-confirm", func() model {
			m := mk(StateKillConfirm)
			m.confirmVersions = []string{"2021.0", "2023.x"}
			return m
		}()},
		{"success", mk(StateSuccess)},
		{"success-cancelled", func() model {
			m := mk(StateSuccess)
			m.cancelled = true
			m.logMsg = "Launch cancelled: PLCnext Engineer 2021.0 is still running"
			return m
		}()},
		{"error", errored},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if v := tc.m.View(); strings.TrimSpace(v) == "" {
				t.Error("View() returned empty output")
			}
		})
	}
}

func TestStateListUpdateBeforeScanDoesNotPanic(t *testing.T) {
	msgs := []tea.Msg{
		tea.WindowSizeMsg{Width: 80, Height: 24},
		tea.KeyMsg{Type: tea.KeyDown},
		tea.MouseMsg{X: 4, Y: 4, Action: tea.MouseActionMotion},
	}

	for _, scanning := range []bool{true, false} {
		m := initialModel(nil)
		m.state = StateList
		m.scanning = scanning
		m.config.WorkDir = `C:\proj`

		var tm tea.Model = m
		for _, msg := range msgs {
			func() {
				defer func() {
					if r := recover(); r != nil {
						t.Fatalf("scanning=%v Update(%T) panicked: %v", scanning, msg, r)
					}
				}()
				tm, _ = tm.Update(msg)
			}()
		}
	}
}

func TestBuildListAndChrome(t *testing.T) {
	m := initialModel(nil)
	m.width, m.height = 100, 30
	m.scanDur = 800 * 1e6 // 0.8s, as time.Duration

	m.buildList([]ProjectInfo{
		{Name: "Alpha", Path: `C:\proj\Alpha.pcwex`, Type: TypePCWEX, Version: "2025.0.0", GitBranch: "main"},
		{Name: "BetaFlat", Path: `C:\proj\BetaFlat`, Type: TypeFlat, Version: "2025.0.0"},
	})

	if m.state != StateList {
		t.Errorf("state after buildList = %v, want StateList", m.state)
	}
	if v := m.View(); !strings.Contains(v, "Alpha") {
		t.Error("list view should contain the project name")
	}
	if h := m.renderHeader(); !strings.Contains(h, "LazyPLCNext") || !strings.Contains(h, "vdev") {
		t.Errorf("header should contain title and version, got %q", h)
	}
	if s := m.renderStatusBar(); !strings.Contains(s, "projects") || !strings.Contains(s, "scanned in") {
		t.Errorf("status bar should contain counts and scan duration, got %q", s)
	}
}

func TestAppVersionLabel(t *testing.T) {
	orig := AppVersion
	t.Cleanup(func() { AppVersion = orig })

	cases := []struct {
		in, want string
	}{
		{"dev", "vdev"},
		{"2.0.0", "v2.0.0"},
		{"v2.0.0", "v2.0.0"},
		{"V2.0.0", "v2.0.0"},
	}
	for _, tc := range cases {
		AppVersion = tc.in
		if got := appVersionLabel(); got != tc.want {
			t.Errorf("AppVersion=%q: got %q, want %q", tc.in, got, tc.want)
		}
	}

	AppVersion = "v2.0.0"
	m := initialModel(nil)
	m.width, m.height = 100, 30
	h := m.renderHeader()
	if !strings.Contains(h, "v2.0.0") {
		t.Errorf("header missing v2.0.0, got %q", h)
	}
	if strings.Contains(h, "vv2.0.0") {
		t.Errorf("header has doubled v prefix, got %q", h)
	}
}
