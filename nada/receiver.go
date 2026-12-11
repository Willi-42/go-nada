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

	config   *runtimeConfig
	logWin   *windows.LogWindow
	delayWin *windows.DelayWindow // used to filter delay samples
	mtx      sync.Mutex
}

func NewReceiver(config Config) (*Receiver, error) {
	resolved, err := resolveConfig(config)
	if err != nil {
		return nil, err
	}
	return newReceiver(resolved), nil
}

func newReceiver(resolved runtimeConfig) *Receiver {
	return &Receiver{
		baseDelay:    math.MaxUint64, // set to infinity
		config:       &resolved,
		logWin:       windows.NewLogWindow(resolved.logWinMicros, resolved.lossIntervalWin),
		delayWin:     windows.NewDelayWindow(resolved.delayWin),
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
	queueBuildup := rawQueueDelay >= r.config.qepsMicros

	// update logwin
	r.logWin.NewMediaPacketRecieved(packetNumber, recvTs, packetSizeBit, marked, queueBuildup)
	r.logWin.UpdateStats(recvTs)

	// This intermediate uint64 product assumes realistic media rates. It
	// overflows only above approximately 36.9 Tbps with the default 500 ms
	// observation window.
	recvBitsSeconds := r.logWin.ReceivedBits() * 1_000_000

	r.recvRate = recvBitsSeconds / r.config.logWinMicros
}

func (r *Receiver) addNewDelay(newDelay uint64) {
	// filter qdelay with min filter
	r.delayWin.AddSample(newDelay)
	r.qDelay = r.delayWin.MinDelay()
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
	// Keep the same practical rate limit as PacketArrived.
	recvBitsSeconds := r.logWin.ReceivedBits() * 1_000_000
	r.recvRate = recvBitsSeconds / r.config.logWinMicros
}
