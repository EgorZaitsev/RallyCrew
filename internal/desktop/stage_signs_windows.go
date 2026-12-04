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
)

type stageReaderSettings struct {
	Icons bool   `json:"icons"`
	Next  string `json:"next"`
}

func stageSettingsPath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "RallyCrew", "reader.json")
}

func readStageSettings(path string) stageReaderSettings {
	defaults := stageReaderSettings{Next: "dim"}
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

type stageSignImage struct{ color, gray *image.RGBA }

// Keys come only from the embedded catalogue. An unknown ID received from a
// room cannot open a path, allocate a cache entry or suppress the call's text.
var stageSignImages = sync.OnceValue(func() map[string]stageSignImage {
	result := make(map[string]stageSignImage)
	const dir = "static/signs"
	files, _ := webui.Files.ReadDir(dir)
	for _, file := range files {
		id, ok := strings.CutSuffix(file.Name(), ".png")
		if !ok || file.IsDir() {
			continue
		}
		f, err := webui.Files.Open(dir + "/" + file.Name())
		if err != nil {
			continue
		}
		source, err := png.Decode(f)
		f.Close()
		if err != nil {
			continue
		}
		color := image.NewRGBA(source.Bounds())
		draw.Draw(color, color.Bounds(), source, source.Bounds().Min, draw.Src)
		gray := image.NewRGBA(source.Bounds())
		for i := 0; i < len(color.Pix); i += 4 {
			r, g, b := int(color.Pix[i]), int(color.Pix[i+1]), int(color.Pix[i+2])
			y := uint8((299*r + 587*g + 114*b + 500) / 1000)
			gray.Pix[i], gray.Pix[i+1], gray.Pix[i+2], gray.Pix[i+3] = y, y, y, color.Pix[i+3]
		}
		result[id] = stageSignImage{color, gray}
	}
	return result
})
