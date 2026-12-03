package firmware

import (
	"context"
	"fmt"
)

type Bulk interface {
	Write(p []byte) (int, error)
	Read(p []byte) (int, error)
}

const (
	wb32Base   = 0x08000000
	wb32Chunk  = 256
	wb32Packet = 268
)

func FlashWB32(ctx context.Context, b Bulk, data []byte, prog Progress) error {
	reply := make([]byte, 64)
	prog.report(StageErase, 0, 1)
	if _, err := b.Write([]byte{0x5E, 0xF0}); err != nil {
		return fmt.Errorf("WB32 erase: %w", err)
	}
	if _, err := b.Read(reply); err != nil {
		return fmt.Errorf("WB32 erase reply: %w", err)
	}
	prog.report(StageErase, 1, 1)
	chunks := (len(data) + wb32Chunk - 1) / wb32Chunk
	for i := range chunks {
		if err := ctx.Err(); err != nil {
			return err
		}
		pkt := make([]byte, wb32Packet)
		pkt[0] = 0x6A
		copy(pkt[4:8], le32(uint32(wb32Base+wb32Chunk*i)))
		pkt[9] = 1
		copy(pkt[12:], data[i*wb32Chunk:min(len(data), (i+1)*wb32Chunk)])
		if _, err := b.Write(pkt); err != nil {
			return fmt.Errorf("WB32 write 0x%08x: %w", wb32Base+wb32Chunk*i, err)
		}
		if _, err := b.Read(reply); err != nil {
			return fmt.Errorf("WB32 write reply: %w", err)
		}
		prog.report(StageWrite, i+1, chunks)
	}
	return nil
}
