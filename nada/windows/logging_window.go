package windows

import "container/heap"

type packetEvent struct {
	lost         bool
	marked       bool
	queueBuildup bool
	size         uint64
	tsReceived   uint64
	pNr          uint64
}

type packetEventHeap []*packetEvent

func (h packetEventHeap) Len() int {
	return len(h)
}

func (h packetEventHeap) Less(i, j int) bool {
	if h[i].tsReceived == h[j].tsReceived {
		return h[i].pNr < h[j].pNr
	}
	return h[i].tsReceived < h[j].tsReceived
}

func (h packetEventHeap) Swap(i, j int) {
	h[i], h[j] = h[j], h[i]
}

func (h *packetEventHeap) Push(value any) {
	*h = append(*h, value.(*packetEvent))
}

func (h *packetEventHeap) Pop() any {
	old := *h
	last := len(old) - 1
	event := old[last]
	old[last] = nil
	*h = old[:last]
	return event
}

// LogWindow is a logging window
type LogWindow struct {
	eventsBySequence map[uint64]*packetEvent
	events           packetEventHeap
	windowSize       uint64        // size of the logging window in microseconds
	lossInts         *lossInterval // for the avg loss interval calculation

	// stats of current window
	arrivedPackets  uint64
	markedPackets   uint64
	lostPackets     uint64
	receivedBits    uint64
	queueBuildupCnt uint64 // number of times a queue buildup was detected
}

// NewLogWindow creates a new logging window queue.
// Size has to be in micro seconds!
func NewLogWindow(sizeInMicroS uint64, lossIntervalSize int) *LogWindow {
	return &LogWindow{
		eventsBySequence: make(map[uint64]*packetEvent),
		events:           make(packetEventHeap, 0),
		windowSize:       sizeInMicroS,
		lossInts:         newLossIntervall(lossIntervalSize),
	}
}

func (l *LogWindow) LostPackets() uint64 {
	return l.lostPackets
}

func (l *LogWindow) MarkedPackets() uint64 {
	return l.markedPackets
}

func (l *LogWindow) ArrivedPackets() uint64 {
	return l.arrivedPackets
}

func (l *LogWindow) ReceivedBits() uint64 {
	return l.receivedBits
}

func (l *LogWindow) PacketsSinceLoss() (uint64, bool /* got loss*/) {
	return l.lossInts.currentInt()
}

// QueueBuildup in current window?
func (l *LogWindow) QueueBuildup() bool {
	return l.queueBuildupCnt != 0
}

func (l *LogWindow) AvgLossInterval() float64 {
	return l.lossInts.avgLossInt()
}

// AddLostPacket to register a loss if detected by app.
// For loss detection at sender side
func (l *LogWindow) AddLostPacket(pNr, tsReceived uint64, rtt ...uint64) {
	var rttMicros uint64
	if len(rtt) > 0 {
		rttMicros = rtt[0]
	}
	l.addLossEvent(pNr, tsReceived, rttMicros)
}

func (l *LogWindow) NewMediaPacketRecieved(
	pNr uint64,
	tsReceived uint64,
	size uint64,
	marked bool,
	queueBuildup bool,
) {
	ok := l.addPacketEvent(pNr, tsReceived, size, marked, queueBuildup)
	if !ok {
		// packet duplicated; ignore
		return
	}

	l.receivedBits += size
	l.arrivedPackets++

	if marked {
		l.markedPackets++
	}

	if queueBuildup {
		l.queueBuildupCnt++
	}
}

func (l *LogWindow) UpdateStats(currentTime uint64) {
	if currentTime <= l.windowSize {
		return
	}

	threashold := currentTime - l.windowSize
	for len(l.events) > 0 && l.events[0].tsReceived <= threashold {
		event := heap.Pop(&l.events).(*packetEvent)
		delete(l.eventsBySequence, event.pNr)

		if event.lost {
			l.lostPackets--
			continue
		}

		if event.marked {
			l.markedPackets--
		}
		if event.queueBuildup {
			l.queueBuildupCnt--
		}

		l.arrivedPackets--
		l.receivedBits -= event.size
	}
}

func (l *LogWindow) addLossEvent(lastPnInLossRange, ts, rtt uint64) {
	lossEvent := packetEvent{
		lost:       true,
		tsReceived: ts,
		marked:     false,
		pNr:        lastPnInLossRange,
	}

	ok := l.insertPacketEvent(lossEvent)
	if !ok {
		// duplicated loss event; nothing to do
		return
	}

	l.lostPackets += 1
	l.lossInts.addLoss(lastPnInLossRange, ts, rtt)
}

func (l *LogWindow) addPacketEvent(pNr, tsReceived, size uint64, marked bool, queueBuildup bool) (ok bool) {
	ok = l.insertPacketEvent(packetEvent{
		lost:         false,
		marked:       marked,
		size:         size,
		tsReceived:   tsReceived,
		queueBuildup: queueBuildup,
		pNr:          pNr,
	})
	if !ok {
		return false
	}

	l.lossInts.addPacket(pNr)

	return true
}

func (l *LogWindow) insertPacketEvent(newEvent packetEvent) bool {
	if _, exists := l.eventsBySequence[newEvent.pNr]; exists {
		return false
	}

	event := &newEvent
	l.eventsBySequence[event.pNr] = event
	heap.Push(&l.events, event)
	return true
}
