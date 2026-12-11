package windows

// Loss interval calculation based on https://www.rfc-editor.org/rfc/rfc5348#section-5.4.
type lossInterval struct {
	intervals        []uint64
	maxsize          int
	weigts           []float64
	currentLossSeq   uint64
	currentLossTs    uint64
	lastLossSeq      uint64
	highestSeq       uint64
	packetsSinceLast uint64
}

func newLossIntervall(maxsize int) *lossInterval {
	if maxsize < 1 {
		maxsize = 1
	}

	weigts := make([]float64, maxsize)

	for i := range weigts {
		if i < maxsize/2 {
			weigts[i] = 1
			continue
		}
		weigts[i] = 2 * float64(maxsize-i) / float64(maxsize+2)
	}

	// Keep one additional interval to decide whether the current interval
	// should participate in the weighted average.
	maxsize++

	return &lossInterval{
		intervals: make([]uint64, 0),
		maxsize:   maxsize,
		weigts:    weigts,
	}
}

// addLoss starts a new loss interval unless the loss belongs to the current
// loss event, as determined by RTT.
func (l *lossInterval) addLoss(seq, ts, rtt uint64) {
	if seq <= l.highestSeq {
		l.packetsSinceLast = l.highestSeq - seq
	} else {
		l.packetsSinceLast = 0
	}

	if len(l.intervals) != 0 && l.sameLossEvent(seq, ts, rtt) {
		if seq > l.lastLossSeq {
			l.lastLossSeq = seq
		}
		l.includeSequence(seq)
		return
	}

	if len(l.intervals) != 0 && seq > l.currentLossSeq {
		l.intervals[0] = seq - l.currentLossSeq
	}

	currentInterval := uint64(1)
	if l.highestSeq >= seq {
		currentInterval = l.highestSeq - seq + 1
	}
	l.intervals = append([]uint64{currentInterval}, l.intervals...)
	if len(l.intervals) > l.maxsize {
		l.intervals = l.intervals[:l.maxsize]
	}

	l.currentLossSeq = seq
	l.currentLossTs = ts
	l.lastLossSeq = seq
	l.highestSeq = max(l.highestSeq, seq)
}

func (l *lossInterval) sameLossEvent(seq, ts, rtt uint64) bool {
	if rtt == 0 {
		// Without an RTT sample, only consecutive losses can be grouped
		// reliably.
		return seq == l.lastLossSeq+1
	}

	if ts < l.currentLossTs || l.currentLossTs > ^uint64(0)-rtt {
		return false
	}

	return ts <= l.currentLossTs+rtt
}

// addPacket advances the packet-counted current loss interval.
func (l *lossInterval) addPacket(seq uint64) {
	l.highestSeq = max(l.highestSeq, seq)
	if len(l.intervals) == 0 {
		return
	}

	l.includeSequence(seq)
	if seq > l.lastLossSeq {
		l.packetsSinceLast = seq - l.lastLossSeq
	}
}

// currentInt returns the current interval.
func (l *lossInterval) currentInt() (uint64 /* first interval */, bool /* loss occoured*/) {
	if len(l.intervals) == 0 {
		return 0, false
	}

	return l.packetsSinceLast, true
}

func (l *lossInterval) includeSequence(seq uint64) {
	l.highestSeq = max(l.highestSeq, seq)
	l.intervals[0] = l.highestSeq - l.currentLossSeq + 1
}

// Measured average loss interval in packet count.
func (l *lossInterval) avgLossInt() float64 {
	size := len(l.intervals)
	if size == 0 {
		return 0
	}

	if size == 1 {
		return float64(l.intervals[0])
	}

	intervalCount := len(l.weigts)
	iTot0 := float64(0)
	iTot1 := float64(0)
	wTot := float64(0)

	limit0 := min(size-1, intervalCount)
	for i := 0; i < limit0; i++ {
		iTot0 += float64(l.intervals[i]) * l.weigts[i]
		wTot += l.weigts[i]
	}

	limit1 := min(size, intervalCount+1)
	for i := 1; i < limit1; i++ {
		iTot1 += float64(l.intervals[i]) * l.weigts[i-1]
	}

	return max(iTot0, iTot1) / wTot
}
