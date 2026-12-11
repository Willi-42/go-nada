package windows

type delaySample struct {
	index uint64
	delay uint64
}

type DelayWindow struct {
	minimums  []delaySample
	head      int
	nextIndex uint64
	size      int
}

func NewDelayWindow(size int) *DelayWindow {
	if size < 1 {
		size = 1
	}

	return &DelayWindow{
		minimums: make([]delaySample, 0, size),
		size:     size,
	}
}

// AddSample adds a delay sample to the window
func (d *DelayWindow) AddSample(delay uint64) {
	earliestIndex := uint64(0)
	if d.nextIndex >= uint64(d.size) {
		earliestIndex = d.nextIndex - uint64(d.size) + 1
	}
	for d.head < len(d.minimums) && d.minimums[d.head].index < earliestIndex {
		d.head++
	}

	for len(d.minimums) > d.head && d.minimums[len(d.minimums)-1].delay >= delay {
		d.minimums = d.minimums[:len(d.minimums)-1]
	}

	d.compact()
	d.minimums = append(d.minimums, delaySample{
		index: d.nextIndex,
		delay: delay,
	})
	d.nextIndex++
}

func (d *DelayWindow) compact() {
	if d.head == 0 {
		return
	}
	if d.head < len(d.minimums)/2 && len(d.minimums) < d.size*2 {
		return
	}

	copy(d.minimums, d.minimums[d.head:])
	d.minimums = d.minimums[:len(d.minimums)-d.head]
	d.head = 0
}

// MinDelay returns the minimum delay in the current window
// compare: https://www.rfc-editor.org/rfc/rfc8698.html#name-method-for-delay-loss-and-m
func (d *DelayWindow) MinDelay() uint64 {
	if d.head == len(d.minimums) {
		panic("windows: minimum delay requested from an empty window")
	}
	return d.minimums[d.head].delay
}
