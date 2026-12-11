package nada

import (
	"math"
	"sync"
	"time"

	"github.com/Willi-42/go-nada/nada/windows"
)

// Receiver: all timestamps are in microseconds
type Receiver struct {
	baseDelay    uint64 // estimated baseline delay (d_base)
	qDelay       uint64 // estimated queuing delay (d_queue)
	recvRate     uint64 // receiving rate (r_recv)
	lastArraival uint64 // timestamp of last arrived packet

	staticOffset uint64

	config   *Config
	logWin   *windows.LogWindow
	delayWin *windows.DelayWindow // used to filter delay samples
	mtx      sync.Mutex
}

func NewReceiver(config Config) Receiver {
	configPopulated := populateConfig(&config)
	logWinSize := durationMicroseconds(configPopulated.LogWin)

	return Receiver{
		baseDelay:    math.MaxUint64, // set to infinity
		config:       configPopulated,
		logWin:       windows.NewLogWindow(logWinSize, 8), // TODO: add to config
		delayWin:     windows.NewDelayWindow(15),          // TODO: add to config
		lastArraival: 0,
	}
}

// PacketArrived registers a new arrived packet.
// sentTs and recvTs are timestamps in microseconds.
// packetSize is the size of the packet in bits.
// marked: packet got ECN
func (r *Receiver) PacketArrived(
	packetNumber uint64,
	departure time.Time,
	arrival time.Time,
	packetSizeBit uint64,
	marked bool,
) {
	r.mtx.Lock()
	defer r.mtx.Unlock()

	// current one-way delay (d_fwd)
	rawDiff := arrival.Sub(departure).Microseconds()

	// if we have negative time offset
	if rawDiff+int64(r.staticOffset) < 0 {
		r.staticOffset = uint64(-rawDiff) + 50_000 // add 50ms to be sure

		r.baseDelay = math.MaxUint64 // recompute base delay
	}
	oneWayDelay := uint64(rawDiff) + r.staticOffset

	recvTs := uint64(arrival.UnixMicro())

	// update base delay
	oldBase := r.baseDelay
	r.baseDelay = min(r.baseDelay, oneWayDelay)

	// TODO: recompute base delay from time to time e.g. 10min

	// update queue delay; only if new measurement
	if recvTs >= r.lastArraival {
		r.lastArraival = recvTs
		currDelay := oneWayDelay - r.baseDelay
		r.addNewDelay(currDelay)

	} else if r.baseDelay != oldBase {
		// we skipped qdelay calculation
		// but the base delay has changed
		updatedDelay := r.qDelay + oldBase - r.baseDelay
		r.addNewDelay(updatedDelay)
	}

	rawQueueDelay := oneWayDelay - r.baseDelay
	queueBuildup := rawQueueDelay >= durationMicroseconds(r.config.QEPS)

	// update logwin
	r.logWin.NewMediaPacketRecieved(packetNumber, recvTs, packetSizeBit, marked, queueBuildup)
	r.logWin.UpdateStats(recvTs)

	// update reciving rate
	// TODO: this might overflow
	recvBitsSeconds := r.logWin.ReceivedBits() * 1000000 // to convert micro seconds to seconds

	r.recvRate = recvBitsSeconds / durationMicroseconds(r.config.LogWin)
}

func (r *Receiver) addNewDelay(newDelay uint64) {
	// filter qdelay with min filter
	r.delayWin.AddSample(newDelay)
	minDelay := r.delayWin.MinDelay()

	r.qDelay = SmoothDelaySamples(*r.config, minDelay, r.qDelay)
}

// GenerateFeedback for loss detection at sender.
// On time to send a new feedback report (t_curr - t_last > DELTA).
func (r *Receiver) GenerateFeedback() (feedback Feedback) {
	r.mtx.Lock()
	defer r.mtx.Unlock()

	now := uint64(time.Now().UnixMicro())
	r.logWin.UpdateStats(now)
	r.updateRecvRate()

	feedback.RecvRate = r.recvRate
	feedback.Delay = r.qDelay
	feedback.QueueBuildup = r.logWin.QueueBuildup()

	return feedback
}

func (r *Receiver) updateRecvRate() {
	recvBitsSeconds := r.logWin.ReceivedBits() * 1_000_000
	r.recvRate = recvBitsSeconds / durationMicroseconds(r.config.LogWin)
}
