package firmware

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/hanzpo/kcrn/internal/definition"
)

type Image struct {
	Name    string
	Version string
	Data    []byte
}

func LoadFile(p string) (*Image, error) {
	data, err := os.ReadFile(p)
	if err != nil {
		return nil, err
	}
	return &Image{Name: filepath.Base(p), Data: data}, nil
}

func ResolveURL(p string) string {
	if strings.HasPrefix(p, "http") {
		return p
	}
	return definition.LauncherStatic + strings.Replace(p, "upload/", "", 1)
}

func PatchFirmware(p *definition.Product) *definition.Firmware {
	var r struct {
		Data struct {
			Firmware struct {
				Patch *definition.Firmware `json:"patch"`
			} `json:"firmware"`
		} `json:"data"`
	}
	if json.Unmarshal(p.ProductRawPayload, &r) != nil {
		return nil
	}
	if f := r.Data.Firmware.Patch; f != nil && f.Path != "" {
		return f
	}
	return nil
}

func Latest(c *definition.Client, vpid uint32) (*definition.Firmware, error) {
	p, err := c.Product(vpid)
	if err != nil {
		return nil, err
	}
	if p.Latest == nil || p.Latest.Path == "" {
		return nil, definition.ErrNotFound
	}
	return p.Latest, nil
}

func History(c *definition.Client, vpid uint32) ([]definition.Firmware, error) {
	return c.FirmwareHistory(vpid)
}

func Download(c *definition.Client, fw definition.Firmware) (*Image, error) {
	if fw.Path == "" {
		return nil, fmt.Errorf("firmware %s: %w", fw.Version, definition.ErrNotFound)
	}
	url := ResolveURL(fw.Path)
	data, err := c.Download(url)
	if err != nil {
		return nil, err
	}
	return &Image{Name: path.Base(url), Version: fw.Version, Data: data}, nil
}

func modelSkipped(vid, pid uint16) bool {
	return vid == 0x3434 && (pid == 0x0a33 || pid == 0x0437)
}

func modelBytes(vid, pid uint16) []byte {
	return []byte{byte(vid), byte(vid >> 8), byte(pid), byte(pid >> 8)}
}

func CheckModel(data []byte, vid, pid uint16) error {
	if modelSkipped(vid, pid) || bytes.Contains(data, modelBytes(vid, pid)) {
		return nil
	}
	return ErrDiffModel
}

func CheckModelZip(data []byte, vid, pid uint16) error {
	files, err := unzip(data)
	if err != nil {
		return err
	}
	for _, f := range files {
		if strings.Index(f.name, "bin") > 0 && bytes.Contains(f.data, modelBytes(vid, pid)) {
			return nil
		}
	}
	return ErrDiffModel
}

func CheckModuleModel(data, model []byte) error {
	if len(model) == 0 || !bytes.Contains(data, model) {
		return ErrDiffModel
	}
	return nil
}

type zipFile struct {
	name string
	data []byte
}

func unzip(data []byte) ([]zipFile, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrBadImage, err)
	}
	var out []zipFile
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return nil, fmt.Errorf("%w: %v", ErrBadImage, err)
		}
		b, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			return nil, fmt.Errorf("%w: %v", ErrBadImage, err)
		}
		out = append(out, zipFile{f.Name, b})
	}
	return out, nil
}
