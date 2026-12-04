package gameconfig

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"golang.org/x/sys/windows"
)

func configPath(documents string) string {
	return filepath.Join(documents, "My Games", "DiRT Rally 2.0", "hardwaresettings", "hardware_settings_config.xml")
}

func Configure(port string) (string, error) {
	docs, err := windows.KnownFolderPath(windows.FOLDERID_Documents, 0)
	if err != nil {
		return "", fmt.Errorf("Windows не удалось найти папку «Документы»: %w", err)
	}
	path := configPath(docs)
	changed, err := configureFile(path, port)
	if err != nil {
		return "", err
	}
	if !changed {
		return "Телеметрия уже настроена на 127.0.0.1:" + port + ".", nil
	}
	return "Телеметрия настроена на 127.0.0.1:" + port + ". Запустите DR2.\n\nИсходная копия:\n" + path + ".rallycrew.bak", nil
}

func configureFile(path, port string) (bool, error) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return false, err
	}
	// Deny readers and writers for the complete read/backup/replace operation.
	// FILE_SHARE_DELETE lets Windows rename the prepared file onto this name.
	h, err := windows.CreateFile(name, windows.GENERIC_READ, windows.FILE_SHARE_DELETE, nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		if errors.Is(err, windows.ERROR_FILE_NOT_FOUND) || errors.Is(err, windows.ERROR_PATH_NOT_FOUND) {
			return false, fmt.Errorf("конфигурация DR2 ещё не найдена. Сначала запустите игру, закройте её и попробуйте снова.\n\n%s", path)
		}
		if errors.Is(err, windows.ERROR_SHARING_VIOLATION) {
			return false, errors.New("файл конфигурации занят. Закройте DR2 и редактор XML, затем повторите настройку")
		}
		return false, fmt.Errorf("не удалось открыть конфигурацию DR2: %w", err)
	}
	original := os.NewFile(uintptr(h), path)
	defer original.Close()
	src, err := io.ReadAll(original)
	if err != nil {
		return false, err
	}
	updated, err := udpXML(src, port)
	if err != nil || bytes.Equal(updated, src) {
		return false, err
	}
	backup := path + ".rallycrew.bak"
	info, err := os.Lstat(backup)
	switch {
	case errors.Is(err, os.ErrNotExist):
		if err := install(path, backup, src, false); err != nil {
			return false, fmt.Errorf("не удалось сохранить исходную копию %s: %w", backup, err)
		}
	case err != nil:
		return false, err
	case !info.Mode().IsRegular() || info.Size() == 0:
		return false, fmt.Errorf("по пути резервной копии нет обычного непустого файла: %s", backup)
	}
	if err := install(path, path, updated, true); err != nil {
		return false, fmt.Errorf("не удалось заменить XML. Закройте игру и проверьте доступ к файлу: %w", err)
	}
	return true, nil
}

func install(config, dest string, data []byte, replace bool) error {
	f, err := os.CreateTemp(filepath.Dir(config), ".rallycrew-*.tmp")
	if err != nil {
		return err
	}
	temp := f.Name()
	defer os.Remove(temp)
	if _, err = f.Write(data); err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if replace {
		// Directory-relative rename uses Windows' POSIX rename semantics, so
		// the original remains protected by our open handle through replacement.
		dir, err := os.OpenRoot(filepath.Dir(dest))
		if err != nil {
			return err
		}
		defer dir.Close()
		return dir.Rename(filepath.Base(temp), filepath.Base(dest))
	}
	from, err := windows.UTF16PtrFromString(temp)
	if err != nil {
		return err
	}
	to, err := windows.UTF16PtrFromString(dest)
	if err != nil {
		return err
	}
	return windows.MoveFileEx(from, to, windows.MOVEFILE_WRITE_THROUGH)
}
