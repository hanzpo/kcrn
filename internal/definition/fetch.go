package definition

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	LauncherAPI    = "https://launcher.keychron.com/vapi/"
	LauncherStatic = "https://launcher.keychron.com/static/"
	VIADefinitions = "https://usevia.app/definitions/"
)

type Client struct {
	HTTP     *http.Client
	CacheDir string
	MaxAge   time.Duration
	Offline  bool
}

func NewClient() *Client {
	dir, err := os.UserCacheDir()
	if err != nil {
		dir = os.TempDir()
	}
	return &Client{
		HTTP:     &http.Client{Timeout: 15 * time.Second},
		CacheDir: filepath.Join(dir, "kcrn"),
		MaxAge:   24 * time.Hour,
	}
}

var ErrNotFound = errors.New("not found")

func (c *Client) get(url, cacheName string) ([]byte, error) {
	path := filepath.Join(c.CacheDir, cacheName)
	if st, err := os.Stat(path); err == nil && (c.Offline || time.Since(st.ModTime()) < c.MaxAge) {
		return os.ReadFile(path)
	}
	if c.Offline {
		return nil, ErrNotFound
	}
	data, err := c.download(url)
	if err != nil {
		if cached, cerr := os.ReadFile(path); cerr == nil && !errors.Is(err, ErrNotFound) {
			return cached, nil
		}
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err == nil {
		os.WriteFile(path, data, 0o644)
	}
	return data, nil
}

func (c *Client) download(url string) ([]byte, error) {
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "kcrn")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == 404 {
		return nil, ErrNotFound
	}
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("GET %s: %s", url, resp.Status)
	}
	return io.ReadAll(resp.Body)
}

func (c *Client) Download(url string) ([]byte, error) { return c.download(url) }

func (c *Client) ScreenIcon(i int) ([]byte, error) {
	name := fmt.Sprintf("ui_l1_icon_p%d.bin", i)
	return c.get("https://launcher.keychron.com/assets/screen-keyboard/"+name, "screen/"+name)
}

type Product struct {
	Name              string
	VID, PID          string
	VPID              string
	Desc              string
	SupportUpdate     bool
	SupportBTUpdate   bool
	WorkMode          int
	Dict              map[string]string
	CategoryName      string
	CategoryType      int
	JSONVersions      []int
	Latest            *Firmware
	Brand             []string
	Patch             json.RawMessage
	SupportBluetooth  bool
	AttachInfo        json.RawMessage
	Protocol          string
	ProductRawPayload json.RawMessage
}

type Firmware struct {
	Version    string `json:"version"`
	Path       string `json:"path"`
	UpdateTime string `json:"updateTime"`
	Type       int    `json:"type"`
}

const (
	CategoryKeyboard  = 0
	CategoryMouse     = 1
	CategoryBridge    = 2
	CategoryTrackball = 3
)

func (c *Client) Product(vpid uint32) (*Product, error) {
	data, err := c.get(fmt.Sprintf("%sv2/product/%d", LauncherAPI, vpid), fmt.Sprintf("product/%d.json", vpid))
	if err != nil {
		return nil, err
	}
	var r struct {
		Code int `json:"code"`
		Data struct {
			Product struct {
				Name            string          `json:"name"`
				PID             string          `json:"pid"`
				VID             string          `json:"vid"`
				VPID            string          `json:"vendor_product_id"`
				Desc            string          `json:"desc"`
				SupportUpdate   int             `json:"support_update"`
				SupportBTUpdate int             `json:"support_bluetooth_update"`
				WorkMode        int             `json:"workMode"`
				Brand           []string        `json:"brand"`
				Dict            []dictEntry     `json:"dict"`
				Patch           json.RawMessage `json:"patch"`
			} `json:"product"`
			JSON []struct {
				Version int `json:"version"`
			} `json:"json"`
			Category struct {
				Name string `json:"name"`
				Type int    `json:"type"`
			} `json:"category"`
			Firmware struct {
				Lasted *Firmware `json:"lasted"`
			} `json:"firmware"`
		} `json:"data"`
	}
	if err := json.Unmarshal(data, &r); err != nil {
		return nil, fmt.Errorf("product %d: %w", vpid, err)
	}
	if r.Code != 200 {
		os.Remove(filepath.Join(c.CacheDir, fmt.Sprintf("product/%d.json", vpid)))
		return nil, ErrNotFound
	}
	p := r.Data.Product
	out := &Product{
		Name: p.Name, VID: p.VID, PID: p.PID, VPID: p.VPID, Desc: p.Desc,
		SupportUpdate: p.SupportUpdate == 1, SupportBTUpdate: p.SupportBTUpdate == 1, WorkMode: p.WorkMode,
		Dict: map[string]string{}, CategoryName: r.Data.Category.Name, CategoryType: r.Data.Category.Type,
		Latest: r.Data.Firmware.Lasted, Brand: p.Brand, Patch: p.Patch, ProductRawPayload: data,
	}
	for _, d := range p.Dict {
		out.Dict[d.Key] = d.Value
	}
	for _, j := range r.Data.JSON {
		out.JSONVersions = append(out.JSONVersions, j.Version)
	}
	return out, nil
}

type dictEntry struct {
	Key   string `json:"dictKey"`
	Value string `json:"dictValue"`
}

func (p *Product) DictList(key string) []string {
	v := p.Dict[key]
	if v == "" {
		return nil
	}
	parts := strings.Split(v, ",")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	return parts
}

func (c *Client) FirmwareHistory(vpid uint32) ([]Firmware, error) {
	data, err := c.get(fmt.Sprintf("%sv2/firmware/%d", LauncherAPI, vpid), fmt.Sprintf("firmware/%d.json", vpid))
	if err != nil {
		return nil, err
	}
	var r struct {
		Data struct {
			List []struct {
				Version    string `json:"version"`
				Path       string `json:"path"`
				UpdateTime string `json:"update_time"`
				Type       int    `json:"type"`
			} `json:"list"`
		} `json:"data"`
	}
	if err := json.Unmarshal(data, &r); err != nil {
		return nil, err
	}
	var out []Firmware
	for _, f := range r.Data.List {
		out = append(out, Firmware{Version: f.Version, Path: f.Path, UpdateTime: f.UpdateTime, Type: f.Type})
	}
	return out, nil
}

func (c *Client) RawDefinition(vpid uint32, protocol, jsonVersion int) ([]byte, string, error) {
	base := "v2"
	if protocol >= 11 {
		base = "v3"
	}
	var names []string
	if jsonVersion > 0 && jsonVersion <= 100 {
		names = append(names, fmt.Sprintf("%s-%d.json", base, jsonVersion))
	}
	names = append(names, base+".json")
	if base == "v3" {
		names = append(names, "v2.json")
	}
	var lastErr error = ErrNotFound
	for _, n := range names {
		url := fmt.Sprintf("%sdevice/%d/json/%s", LauncherStatic, vpid, n)
		data, err := c.get(url, fmt.Sprintf("device/%d/%s", vpid, n))
		if err == nil {
			return data, url, nil
		}
		lastErr = err
	}
	for _, v := range []string{"v3", "v2"} {
		url := fmt.Sprintf("%s%s/%d.json", VIADefinitions, v, vpid)
		data, err := c.get(url, fmt.Sprintf("via/%s/%d.json", v, vpid))
		if err == nil {
			return data, url, nil
		}
		lastErr = err
	}
	return nil, "", lastErr
}

func (c *Client) Definition(vpid uint32, protocol, jsonVersion int) (*Definition, error) {
	data, _, err := c.RawDefinition(vpid, protocol, jsonVersion)
	if err != nil {
		return nil, fmt.Errorf("definition for %08x: %w", vpid, err)
	}
	return Parse(data)
}

func LoadFile(path string) (*Definition, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return Parse(data)
}

func (c *Client) MouseDefinition(vpid uint32) (json.RawMessage, error) {
	data, err := c.get(fmt.Sprintf("%sdevice/%d/json/v3.json", LauncherStatic, vpid), fmt.Sprintf("device/%d/v3.json", vpid))
	return data, err
}

type KeycodeGroup struct {
	ID       string        `json:"id"`
	Label    string        `json:"label"`
	Keycodes []KeycodeInfo `json:"keycodes"`
}

type KeycodeInfo struct {
	Name      string `json:"name"`
	Code      string `json:"code"`
	Title     string `json:"title"`
	ShortName string `json:"shortName"`
	CapName   string `json:"capName"`
	Keys      string `json:"keys"`
}

func (c *Client) KeycodeGroups(lang, os string) ([]KeycodeGroup, error) {
	name := fmt.Sprintf("keycode-%s-%s.json", lang, os)
	data, err := c.get(LauncherStatic+"layouts/"+name, "layouts/"+name)
	if err != nil {
		return nil, err
	}
	var out []KeycodeGroup
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	return out, nil
}

type KeymapLanguage struct {
	Code string `json:"layout"`
	Name string `json:"layout_name"`
}

func (c *Client) KeymapLanguages() ([]KeymapLanguage, error) {
	data, err := c.get(LauncherAPI+"v2/layouts", "layouts/languages.json")
	if err != nil {
		return nil, err
	}
	var r struct {
		Data []KeymapLanguage `json:"data"`
	}
	if err := json.Unmarshal(data, &r); err != nil {
		return nil, fmt.Errorf("languages: %w", err)
	}
	return r.Data, nil
}
