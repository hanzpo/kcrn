package firmware

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"
	"time"

	"github.com/sstallion/go-hid"

	"github.com/hanzpo/kcrn/internal/definition"
)

type fakeTransport struct {
	writes [][]byte
	reads  [][]byte
}

func (t *fakeTransport) Write(r []byte) error {
	t.writes = append(t.writes, append([]byte{}, r...))
	return nil
}

func (t *fakeTransport) Read(buf []byte, _ time.Duration) (int, error) {
	if len(t.reads) == 0 {
		return 0, nil
	}
	n := copy(buf, t.reads[0])
	t.reads = t.reads[1:]
	return n, nil
}

func (t *fakeTransport) SendFeature([]byte) error       { return nil }
func (t *fakeTransport) GetFeature([]byte) (int, error) { return 0, nil }
func (t *fakeTransport) Close() error                   { return nil }

func TestHIDPort(t *testing.T) {
	ft := &fakeTransport{reads: [][]byte{{3, 0, 8, 0, 0xA0}, {0xAA, 0x55}}}
	p := NewHIDPort(ft, true)
	p.Write(2, []byte{1, 2})
	if !bytes.Equal(ft.writes[0], []byte{2, 1, 2}) {
		t.Fatalf("write % x", ft.writes[0])
	}
	id, d, _ := p.Read(time.Millisecond)
	if id != 3 || !bytes.Equal(d, []byte{0, 8, 0, 0xA0}) {
		t.Fatalf("numbered read %d % x", id, d)
	}
	_, d, _ = NewHIDPort(ft, false).Read(time.Millisecond)
	if !bytes.Equal(d, []byte{0xAA, 0x55}) {
		t.Fatalf("plain read % x", d)
	}
	if _, d, _ = p.Read(time.Millisecond); d != nil {
		t.Fatal("timeout must give nil data")
	}
}

func TestHIDFilter(t *testing.T) {
	kb := &hid.DeviceInfo{VendorID: 0x3434, ProductID: 0x0311, ProductStr: "Keychron V1", UsagePage: 0xFF60, Usage: 0x61}
	boot := &hid.DeviceInfo{VendorID: 0x3434, ProductID: 0xF000, ProductStr: "N32 DFU Device", UsagePage: 0xFF00, Usage: 1}
	if FilterNations.match(kb) || !FilterNations.match(boot) {
		t.Fatal("Nations filter must skip the running keyboard")
	}
	if !FilterNXP.match(boot) || FilterNXP.match(kb) {
		t.Fatal("usage page filter")
	}
	if FilterCFU.match(boot) || !FilterCFU.match(&hid.DeviceInfo{VendorID: 0x0BDA, ProductID: 0x4762}) {
		t.Fatal("CFU filter")
	}
	cam := &hid.DeviceInfo{VendorID: 0x046D, ProductID: 0x091D, ProductStr: "MX Brio 705 for Business", UsagePage: 0xFF00, Usage: 1}
	nxp := FilterNXP
	nxp.Accept = bootloaderAccept("")
	if nxp.match(cam) || !nxp.match(boot) {
		t.Fatal("NXP filter must skip vendor-page devices that are not bootloaders")
	}
	nxp.Accept = bootloaderAccept("LPC5516 / USB COMPOSITE DEVICE")
	if nxp.match(boot) || !nxp.match(&hid.DeviceInfo{ProductStr: "USB COMPOSITE DEVICE", UsagePage: 0xFF00, Usage: 1}) {
		t.Fatal("NXP filter with a known DFU name")
	}
	f := HIDFilter{Name: regexp.MustCompile("XJ")}
	if f.match(kb) {
		t.Fatal("name filter")
	}
}

func TestDownload(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/fw/v1_2.0.1.bin" {
			http.NotFound(w, r)
			return
		}
		w.Write([]byte{1, 2, 3})
	}))
	defer srv.Close()
	c := definition.NewClient()
	img, err := Download(c, definition.Firmware{Version: "2.0.1", Path: srv.URL + "/fw/v1_2.0.1.bin"})
	if err != nil || img.Name != "v1_2.0.1.bin" || img.Version != "2.0.1" || !bytes.Equal(img.Data, []byte{1, 2, 3}) {
		t.Fatalf("%+v %v", img, err)
	}
	if _, err := Download(c, definition.Firmware{}); err == nil {
		t.Fatal("empty path accepted")
	}
}

func TestPatchFirmware(t *testing.T) {
	p := &definition.Product{ProductRawPayload: []byte(`{"code":200,"data":{"firmware":{"lasted":{"version":"1.0"},"patch":{"version":"1.0.184","path":"upload/patch/kld.zip"}}}}`)}
	f := PatchFirmware(p)
	if f == nil || f.Version != "1.0.184" || ResolveURL(f.Path) != definition.LauncherStatic+"patch/kld.zip" {
		t.Fatalf("%+v", f)
	}
	if PatchFirmware(&definition.Product{ProductRawPayload: []byte(`{"data":{"firmware":{}}}`)}) != nil {
		t.Fatal("missing patch must give nil")
	}
}
