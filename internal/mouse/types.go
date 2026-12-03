package mouse

type Protocol string

const (
	Proto1K     Protocol = "1k"
	Proto8K     Protocol = "8k"
	Proto4K     Protocol = "4k"
	ProtoNordic Protocol = "8k_nordic"
	ProtoKCLite Protocol = "kc_lite"
)

const (
	WorkModeWired    = 0
	WorkModeReceiver = 1
)

var RateHz = [7]int{125, 500, 1000, 2000, 4000, 8000, 250}

type Features struct {
	Scroll        bool
	Debounce      bool
	MaxAndStep    bool
	PollingGears  bool
	Profile       bool
	RouseOrigin   bool
	FPS20K        bool
	Sleep         bool
	LoopDPress    bool
	PairKey       bool
	QuickResponse bool
	ProfileSelect bool
	Angle         bool
	DPISeparate   bool
	RateSeparate  bool
	Rate7Level    bool
	TriggerSense  string
	Motor         bool
	CustomKey     bool
	ScrollSustain bool
	LODLevel      bool
	DynamicDPI    bool
	ScrollGuard   bool
}

type DPI struct {
	Level   [3]int
	LevelY  [3]int
	Values  []int
	ValuesY []int
	Enable  []int
	Count   int
	Max     int
	Step    int
	RGB     [][3]byte
}

type PollRate struct {
	Level [3]int
	Table []int
	Count int
}

func (p PollRate) Hz(workMode int) int {
	l := p.Level[workMode]
	if l < 0 || l >= len(p.Table) {
		return 0
	}
	v := p.Table[l]
	if v < 0 || v >= len(RateHz) {
		return 0
	}
	return RateHz[v]
}

type Sensor struct {
	LOD           int
	LODLevel      int
	LODCount      int
	Ripple        bool
	AngleSnap     bool
	MotionSync    bool
	ScrollReverse bool
	FPS20K        bool
	Angle         int
	FullSpeed     bool
	LiftDown      bool
	Glass         bool
}

type Power struct {
	Value int
	State int
}

type Wheel struct {
	Speed   int
	Inertia int
	SPL     int
}

type Wake struct {
	Key, Scroll, Move, SideScroll                             bool
	KeySupport, ScrollSupport, MoveSupport, SideScrollSupport bool
}

type NordicSystem struct {
	Sleep         int
	BLESleep      int
	Rate          [2]int
	Debounce      int
	QuickResponse int
	ButtonWake    int
	MoveWake      int
	WheelWake     int
	WheelReverse  int
	IRButtonMode  int
	LeftKeyMode   int
	RightKeyMode  int
	RFPower       int
	BLENum        int
	RateFlag      [2]int
	RateTable     [2][6]int
}

type BaseInfo struct {
	Protocol      Protocol
	Version       int
	VID, PID      uint16
	Firmware      string
	WorkMode      int
	BridgeSupport int
	Features      Features
	Power         Power
	Profile       int
	ProfileCount  int
	DPI           DPI
	Rate          PollRate
	RateList      []PollRate
	Sensor        Sensor
	Sleep         int
	Debounce      int
	DebounceTable []int
	Wheel         Wheel
	Wake          Wake
	Colors        [3]int
	Nordic        *NordicSystem
}

type Light struct {
	Mode       int
	Brightness int
	Speed      int
	RGB        [3]byte
}

type PairKey struct {
	Mask int
	Time int
}

type Reset struct {
	All         bool
	Key         bool
	DPI         bool
	Light       bool
	Sensor      bool
	Profile     bool
	Scroll      bool
	ReportRate  bool
	Debounce    bool
	HE          bool
	XYAccel     bool
	PerProfile  bool
	ProfileSlot int
}

func (r Reset) mask1() byte {
	var m byte
	for i, b := range []bool{r.Key, r.DPI, r.Light, r.Sensor, r.Profile, r.Scroll, r.ReportRate} {
		if b {
			m |= 1 << i
		}
	}
	return m
}

func (r Reset) mask2() byte {
	var m byte
	for i, b := range []bool{r.Debounce, r.HE, r.XYAccel} {
		if b {
			m |= 1 << i
		}
	}
	return m
}

type HE struct {
	Index        int
	DeadBand     [2]int
	PercentPoint [2]int
	ScalePoint   [2]int
	PercentValue int
	ScaleValue   int
	TriggerMode  int
	RT           int
	RTValue      [2]int
	ADCFlag      int
	ADC          [2]int
	IRTrigger    int
}

type Motor struct {
	LevelTotal int
	LevelCount int
	Level      [2][2]int
}

type ScrollGuard struct {
	Profile int
	On      bool
	Time    int
}

type DynamicDPIPoint struct {
	Speed int
	Gain  int
}

type DynamicDPI struct {
	Profile int
	Enabled bool
	Mode    int
	Points  []DynamicDPIPoint
}

type Slot struct {
	VID, PID uint16
	State    int
}

func (s Slot) VPID() uint32 { return uint32(s.VID)<<16 | uint32(s.PID) }

type Bonds struct {
	Slots  []Slot
	Active int
}

func (b Bonds) Current() (Slot, bool) {
	if b.Active < 0 || b.Active >= len(b.Slots) {
		return Slot{}, false
	}
	return b.Slots[b.Active], true
}
