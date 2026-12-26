package management

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"

	"github.com/SinghimL/cpa-azure-translator/internal/protocol"
	"github.com/SinghimL/cpa-azure-translator/internal/translator"
)

type Settings struct {
	Endpoint string `json:"endpoint"`
	Region   string `json:"region"`
	Key      string `json:"key"`
}

func settingsDir() (string, error) {
	dir, ok := os.LookupEnv("CPA_AZURE_TRANSLATOR_DIR")
	if !ok {
		base, err := os.UserConfigDir()
		if err != nil {
			return "", err
		}
		dir = filepath.Join(base, "cpa-azure-translator")
	}
	if !filepath.IsAbs(dir) {
		return "", os.ErrInvalid
	}
	return filepath.Clean(dir), nil
}

func checkPrivate(path string, dir bool) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if dir && !info.IsDir() || !dir && (!info.Mode().IsRegular() || info.Size() > 4096) ||
		runtime.GOOS != "windows" && info.Mode().Perm()&0077 != 0 {
		return os.ErrPermission
	}
	return nil
}

func Load() (Settings, error) {
	dir, err := settingsDir()
	if err != nil {
		return Settings{}, err
	}
	path := filepath.Join(dir, "settings.json")
	if err = checkPrivate(dir, true); err == nil {
		err = checkPrivate(path, false)
	}
	if errors.Is(err, os.ErrNotExist) {
		return Settings{}, nil
	}
	if err != nil {
		return Settings{}, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return Settings{}, err
	}
	s, ok := Parse(data, Settings{})
	if !ok {
		return Settings{}, os.ErrInvalid
	}
	return s, nil
}

func Save(s Settings) error {
	dir, err := settingsDir()
	if err != nil {
		return err
	}
	if err = os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	if err = checkPrivate(dir, true); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".settings-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(protocol.Encode(s)); err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), filepath.Join(dir, "settings.json"))
}

// Omit key to preserve it. An explicit empty key revokes it.
func Parse(body []byte, previous Settings) (Settings, bool) {
	if len(body) > 4096 {
		return Settings{}, false
	}
	v, ok := protocol.Decode(body)
	obj, isObject := v.(protocol.Object)
	if !ok || !isObject {
		return Settings{}, false
	}
	s := Settings{Key: previous.Key}
	for k, v := range obj {
		value, valid := v.(string)
		if !valid {
			return Settings{}, false
		}
		switch k {
		case "endpoint":
			s.Endpoint = value
		case "region":
			s.Region = value
		case "key":
			s.Key = value
		default:
			return Settings{}, false
		}
	}
	return s, obj["endpoint"] != nil && obj["region"] != nil && translator.ValidSettings(s.Key, s.Region, s.Endpoint)
}
