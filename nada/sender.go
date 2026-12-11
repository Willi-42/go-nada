package nada

import (
	"sync"
	"time"

	"github.com/Willi-42/go-nada/nada/windows"
)

type Sender struct {
	prevRate   uint64 // Previous reference rate based on network congestion
	xPerv      uint64 // Previous value of aggregate congestion signal
	lastReport uint64 // in micro sec
	lastRTT    uint64 // in micro sec

	lossRatio    float64 // estimated packet loss ratio (p_loss)
	markingRatio float64 // estimated packet ECN marking ratio (p_mark)

	mtx sync.Mutex

	config *runtimeConfig
	logWin *windows.LogWindow
}

func NewSender(config Config) (*Sender, error) {
	resolved, err := resolveConfig(config)
	if err != nil {
		return nil, err
	}
	return newSender(resolved), nil
}

func newSender(resolved runtimeConfig) *Sender {
	return &Sender{
		prevRate: resolved.StartRate,
		config:   &resolved,
		logWin:   windows.NewLogWindow(resolved.logWinMicros, resolved.lossIntervalWin),
	}
}

// PacketDelivered register a delivered packet.
// QueueBuildUp is calculated at receiver.
// Use arrival ts of Ack for the LogWindow.
func (s *Sender) PacketDelivered(
	packetNumber uint64,
	ackTs uint64,
	packetSize uint64,
	marked bool,
) {
	s.mtx.Lock()
	defer s.mtx.Unlock()

	s.logWin.NewMediaPacketRecieved(packetNumber, ackTs, packetSize, marked, false)

	s.logWin.UpdateStats(ackTs)
}

// LostPacket registers a lost packet
func (r *Sender) LostPacket(pn, tsReceived uint64, rtt ...time.Duration) {
	r.mtx.Lock()
	defer r.mtx.Unlock()

	rttMicros := r.lastRTT
	if len(rtt) > 0 {
		rttMicros = uint64(max(rtt[0], 0).Microseconds())
	}

	r.logWin.AddLostPacket(pn, tsReceived, rttMicros)
	r.logWin.UpdateStats(uint64(time.Now().UnixMicro()))
}

// FeedbackReport calculates the new rate with the feedback from the receiver.
// recvRate, delay, queueBuildup are from the receiver feedback.
// rtt is the current rtt.
func (s *Sender) FeedbackReport(feedback Feedback, rtt time.Duration) (newRate uint64) {
	s.mtx.Lock()
	defer s.mtx.Unlock()

	currTime := uint64(time.Now().UnixMicro())
	s.logWin.UpdateStats(currTime)

	// default feedback interval
	deltaMicros := s.config.feedbackDeltaMicros

	// skip for first feedback
	if s.lastReport != 0 {
		deltaMicros = currTime - s.lastReport
	}

	// update congestion values
	updatedDelay := wrapQDelay(*s.config, feedback.Delay, s.logWin)

	lostPackets := s.logWin.LostPackets()
	markedpackets := s.logWin.MarkedPackets()

	totoalPackets := s.logWin.ArrivedPackets() + lostPackets

	s.lossRatio = smoothedRatio(*s.config, lostPackets, totoalPackets, s.lossRatio)
	s.markingRatio = smoothedRatio(*s.config, markedpackets, totoalPackets, s.markingRatio)

	xCurr := aggregateCng(*s.config, updatedDelay, s.markingRatio, s.lossRatio)

	// calc new rate
	rttMicros := uint64(max(rtt, 0).Microseconds())
	if lostPackets == 0 && !feedback.QueueBuildup {
		// RampUp
		newRate = rampUpRate(*s.config, rttMicros, s.prevRate, feedback.RecvRate)
	} else {
		newRate = gradualUpdateRate(*s.config, s.prevRate, xCurr, s.xPerv, deltaMicros)
	}

	// clip rate within minimum rate and maximum rate
	newRate = max(s.config.MinRate, newRate)
	newRate = min(s.config.MaxRate, newRate)

	s.prevRate = newRate
	s.xPerv = xCurr
	s.lastReport = currTime
	s.lastRTT = rttMicros

	return newRate
}
