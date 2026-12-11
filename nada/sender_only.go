package nada

import (
	"sync"
	"time"
)

type SenderOnly struct {
	sender   *Sender
	receiver *Receiver
	lastRTT  time.Duration
	mtx      sync.Mutex
}

func NewSenderOnly(config Config) (*SenderOnly, error) {
	resolved, err := resolveConfig(config)
	if err != nil {
		return nil, err
	}

	return &SenderOnly{
		sender:   newSender(resolved),
		receiver: newReceiver(resolved),
	}, nil
}

func (s *SenderOnly) OnAcks(rtt time.Duration, acks []Acknowledgment) (newRate uint64) {
	s.mtx.Lock()
	defer s.mtx.Unlock()

	// register packets
	for _, ack := range acks {
		if ack.Arrived {
			s.onAck(ack.SeqNr, ack.Departure, ack.Arrival, ack.SizeBit, ack.Marked)
		} else {
			s.onLoss(ack.SeqNr, ack.Departure, rtt)
		}
	}
	s.lastRTT = rtt
	return s.updateTargetRate()
}

func (s *SenderOnly) OnAck(seqNr uint64, departure, arrival time.Time, sizeBit uint64, marked bool) {
	s.mtx.Lock()
	defer s.mtx.Unlock()
	s.onAck(seqNr, departure, arrival, sizeBit, marked)
}

func (s *SenderOnly) onAck(seqNr uint64, departure, arrival time.Time, sizeBit uint64, marked bool) {
	// register packet at receiver part
	s.receiver.PacketArrived(seqNr, departure, arrival, sizeBit, marked)

	// register at sender part. Necassary for correct ratios
	s.sender.PacketDelivered(seqNr, uint64(arrival.UnixMicro()), sizeBit, marked)
}

func (s *SenderOnly) OnLoss(seqNr uint64, departure time.Time) {
	s.mtx.Lock()
	defer s.mtx.Unlock()
	s.onLoss(seqNr, departure, s.lastRTT)
}

func (s *SenderOnly) onLoss(seqNr uint64, departure time.Time, rtt time.Duration) {
	s.sender.LostPacket(seqNr, uint64(departure.UnixMicro()), rtt)
}

func (s *SenderOnly) UpdateRTT(rtt time.Duration) {
	s.mtx.Lock()
	defer s.mtx.Unlock()
	s.lastRTT = rtt
}

func (s *SenderOnly) UpdateTargetRate() uint64 {
	s.mtx.Lock()
	defer s.mtx.Unlock()
	return s.updateTargetRate()
}

func (s *SenderOnly) updateTargetRate() uint64 {
	internalFeedback := s.receiver.GenerateFeedback()
	return s.sender.FeedbackReport(internalFeedback, s.lastRTT)
}
