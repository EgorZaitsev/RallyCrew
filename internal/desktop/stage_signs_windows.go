package desktop

import (
	"encoding/json"
	"errors"
	"image"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"rallycrew/internal/webui"
	"rallycrew/internal/winui"
)

type stageReaderSettings struct {
	Overlay          *winui.OverlayBounds `json:"overlay,omitempty"`
	OverlayIconScale int                  `json:"overlayIconScale,omitempty"`
	Layout           string               `json:"layout,omitempty"`
	Pack             string               `json:"pack,omitempty"`
	Icons            bool                 `json:"icons"`
	Mode             string               `json:"mode,omitempty"`
	Next             string               `json:"next"`
	Limit            int                  `json:"limit"`
	Lead             float64              `json:"lead,omitempty"`
	HidePrevious     bool                 `json:"hidePrevious,omitempty"`
}

const (
	minOverlayScale  = 50
	maxOverlayScale  = 200
	overlayScaleStep = 25
)

func (s stageReaderSettings) overlayScale() int {
	if s.OverlayIconScale < minOverlayScale || s.OverlayIconScale > maxOverlayScale {
		return 100
	}
	return s.OverlayIconScale
}

func (s *Stage) setOverlayScale(percent int) {
	s.readerSettings.OverlayIconScale = max(minOverlayScale, min(maxOverlayScale, percent))
	s.saveReaderSettings()
}

func (s stageReaderSettings) iconLayout() string {
	if s.Layout == "strip" {
		return "strip"
	}
	return "card"
}

func (s stageReaderSettings) viewMode() string {
	switch s.Mode {
	case "text", "icons", "hybrid":
		return s.Mode
	}
	if s.Icons {
		return "icons"
	}
	return "text"
}

func (s *Stage) setReaderMode(mode string) {
	s.readerSettings.Mode = mode
	s.readerSettings.Icons = mode == "icons"
	s.saveReaderSettings()
}

func stageSettingsPath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "RallyCrew", "reader.json")
}

func readStageSettings(path string) stageReaderSettings {
	defaults := stageReaderSettings{Next: "dim", Limit: 2}
	b, err := os.ReadFile(path)
	settings := defaults
	if err != nil || json.Unmarshal(b, &settings) != nil {
		return defaults
	}
	switch settings.Next {
	case "hide", "dim", "color":
	default:
		settings.Next = "dim"
	}
	if settings.Limit < 0 || settings.Limit > 3 {
		settings.Limit = 2
	}
	settings.Lead = clampLead(settings.Lead)
	return settings
}

func writeStageSettings(path string, settings stageReaderSettings) error {
	if path == "" {
		return errors.New("каталог настроек Windows недоступен")
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".reader-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	err = json.NewEncoder(f).Encode(settings)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

func (s *Stage) saveReaderSettings() {
	if err := writeStageSettings(s.settingsPath, s.readerSettings); err != nil {
		s.notify("Настройки действуют до выхода. Сохранить их не удалось.")
	}
}

type stageSignImage struct{ color, gray, mini, miniGray *image.RGBA }

// Read the canonical ID list without decoding the pictures. A room can refer
// only to built-in names, regardless of the locally selected artwork.
var stageKnownSigns = sync.OnceValue(func() map[string]bool {
	result := make(map[string]bool)
	files, _ := webui.Files.ReadDir(webui.SignPackDir("rallycrew"))
	for _, file := range files {
		if id, ok := strings.CutSuffix(file.Name(), ".png"); ok && !file.IsDir() {
			result[id] = true
		}
	}
	return result
})

// The main window and its overlay share a UI thread and one active pack.
// Each sign is decoded on first use; switching releases the old pack.
type stageSpriteCache struct {
	pack  string
	icons map[string]stageSignImage
}

func (c *stageSpriteCache) get(pack, id string) stageSignImage {
	if !stageKnownSigns()[id] {
		return stageSignImage{}
	}
	if c.pack != pack || c.icons == nil {
		c.pack = pack
		c.icons = make(map[string]stageSignImage)
	}
	if result, ok := c.icons[id]; ok {
		return result
	}
	dir := webui.SignPackDir(pack)
	f, err := webui.Files.Open(dir + "/" + id + ".png")
	if err != nil && pack != "rallycrew" {
		f, err = webui.Files.Open(webui.SignPackDir("rallycrew") + "/" + id + ".png")
	}
	if err != nil {
		return stageSignImage{}
	}
	src, err := png.Decode(f)
	f.Close()
	if err != nil {
		return stageSignImage{}
	}
	colored := image.NewRGBA(src.Bounds())
	draw.Draw(colored, colored.Bounds(), src, src.Bounds().Min, draw.Src)
	gray := image.NewRGBA(src.Bounds())
	for i := 0; i < len(colored.Pix); i += 4 {
		r, g, b := int(colored.Pix[i]), int(colored.Pix[i+1]), int(colored.Pix[i+2])
		y := uint8((299*r + 587*g + 114*b + 500) / 1000)
		gray.Pix[i], gray.Pix[i+1], gray.Pix[i+2], gray.Pix[i+3] = y, y, y, colored.Pix[i+3]
	}
	inner := colored.Bounds().Inset(max(1, colored.Bounds().Dx()*8/100))
	result := stageSignImage{colored, gray, colored.SubImage(inner).(*image.RGBA), gray.SubImage(inner).(*image.RGBA)}
	c.icons[id] = result
	return result
}

func (s *Stage) sprite(id string) stageSignImage {
	return s.sprites.get(s.readerSettings.iconPack(), id)
}
