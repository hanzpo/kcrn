package device

import "fmt"

type ScreenProgress func(step string, done, total int)

func (k *Keyboard) HasScreen() bool { return k.Def != nil && k.Def.HasFeature("SCREEN") }

func (k *Keyboard) UploadWallpaper(frames [][]byte, prog ScreenProgress) error {
	if prog == nil {
		prog = func(string, int, int) {}
	}
	if k.defs == nil {
		return fmt.Errorf("the screen icons need the Keychron site")
	}
	var icons [][]byte
	for i := 0; i < 5; i++ {
		b, err := k.defs.ScreenIcon(i)
		if err != nil {
			return fmt.Errorf("download screen icon %d: %w", i, err)
		}
		icons = append(icons, b)
	}
	prog("Clearing the screen storage", 0, 1)
	if err := k.KB.ScreenFormat(); err != nil {
		return err
	}
	for i, b := range icons {
		if err := k.KB.ScreenSetCount(1); err != nil {
			return err
		}
		err := k.KB.ScreenWriteFile(fmt.Sprintf("ui_l1_icon_p%d.bin", i), b, func(d, t int) { prog(fmt.Sprintf("Writing icon %d of 5", i+1), d, t) })
		if err != nil {
			return err
		}
	}
	if err := k.KB.ScreenSetCount(len(frames)); err != nil {
		return err
	}
	for i, f := range frames {
		step := "Writing the wallpaper"
		if len(frames) > 1 {
			step = fmt.Sprintf("Writing frame %d of %d", i+1, len(frames))
		}
		if err := k.KB.ScreenWriteFile(fmt.Sprintf("user%d.bin", i+1), f, func(d, t int) { prog(step, d, t) }); err != nil {
			return err
		}
	}
	return nil
}
