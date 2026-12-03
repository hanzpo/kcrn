package firmware

import (
	"context"
	"fmt"
	"strings"
	"time"
)

const (
	CFUVendor  = 0x0BDA
	CFUProduct = 0x4762

	cfuOfferReport   = 45
	cfuPayloadReport = 42
	cfuReportSize    = 60
	cfuRecord        = 57
	cfuRecordSkip    = 5
	cfuData          = 52
)

var cfuGap = 10 * time.Millisecond

type CFUPackage struct {
	Offer   []byte
	Payload []byte
}

func ParseCFUZip(data []byte) (*CFUPackage, error) {
	files, err := unzip(data)
	if err != nil {
		return nil, err
	}
	pkg := &CFUPackage{}
	for _, f := range files {
		if strings.Index(f.name, "offer") > 0 {
			pkg.Offer = f.data
		}
		if strings.Index(f.name, "payload") > 0 {
			pkg.Payload = f.data
		}
	}
	if pkg.Offer == nil || pkg.Payload == nil {
		return nil, fmt.Errorf("%w: CFU package needs offer and payload files", ErrBadImage)
	}
	return pkg, nil
}

func FlashCFU(ctx context.Context, p Port, pkg *CFUPackage, prog Progress) error {
	if err := p.Write(cfuOfferReport, pkg.Offer); err != nil {
		return fmt.Errorf("CFU offer: %w", err)
	}
	var records [][]byte
	for off := 0; off < len(pkg.Payload); off += cfuRecord {
		records = append(records, pkg.Payload[min(len(pkg.Payload), off+cfuRecordSkip):min(len(pkg.Payload), off+cfuRecord)])
	}
	for i, rec := range records {
		if err := ctx.Err(); err != nil {
			return err
		}
		m := make([]byte, cfuReportSize)
		switch {
		case i == 0:
			m[0] = 0x80
		case i == len(records)-1:
			m[0] = 0x40
		}
		m[1] = byte(len(rec))
		copy(m[2:4], le16(i))
		copy(m[4:8], le32(uint32(cfuData*i)))
		copy(m[8:], rec)
		if err := p.Write(cfuPayloadReport, m); err != nil {
			return fmt.Errorf("CFU payload %d: %w", i, err)
		}
		prog.report(StageWrite, i+1, len(records))
		if i+1 < len(records) {
			if err := sleep(ctx, cfuGap); err != nil {
				return err
			}
		}
	}
	return nil
}
