package nada

import (
	"math"
	"sync"
	"testing"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Loss Intervall", func() {
	Context("test", func() {
		It("outdated events", func() {
			conf := Config{}

			receiver, err := NewReceiver(conf)
			Expect(err).NotTo(HaveOccurred())

			receiver.baseDelay = 30_000 // 30ms

			// 10 packets with same delay
			for i := uint64(1); i <= 10; i++ {
				addPacket(receiver, i, i*10, 50)
			}

			Expect(receiver.baseDelay).To(Equal(uint64(30_000)))
			Expect(receiver.qDelay).To(Equal(uint64(20_000)))
			Expect(receiver.recvRate).To(Equal(uint64(8000 * 10 * 1_000_000 / receiver.config.logWinMicros)))

			// add outdated packet with higher delay
			addPacket(receiver, 11, 20, 90)

			Expect(receiver.baseDelay).To(Equal(uint64(30_000)))

			// ignore outdated packet; already have newer measurements
			Expect(receiver.qDelay).To(Equal(uint64(20_000)))

			// outdated packet should be counted in rate
			Expect(receiver.recvRate).To(Equal(uint64(8000 * 11 * 1_000_000 / receiver.config.logWinMicros)))

			// add outdated packet with lower delay
			addPacket(receiver, 12, 25, 20)

			// use outdated packet for base delay
			Expect(receiver.baseDelay).To(Equal(uint64(20_000)))
			Expect(receiver.recvRate).To(Equal(uint64(8000 * 12 * 1_000_000 / receiver.config.logWinMicros)))

			// ignore for qdelay; but have newer base delay
			Expect(receiver.qDelay).To(Equal(uint64(20_000))) // still 20ms; because of min filter

			// but it should have added the updated the latest delay to 30ms

			// min filter of 15; add 14 bigger so that only the 30ms is left
			for i := uint64(0); i < 14; i++ {
				receiver.delayWin.AddSample(60_000)
			}

			Expect(receiver.delayWin.MinDelay()).To(Equal(uint64(30_000))) // check if 30ms is in delay window -> qdelay was updated despite the out-of-order packet was skipped
		})

		Context("RFC behavior", func() {
			It("uses raw delay samples for queue buildup", func() {
				receiver, err := NewReceiver(Config{QEPS: 10 * time.Millisecond})
				Expect(err).NotTo(HaveOccurred())
				receiver.baseDelay = 10_000

				now := time.Now()
				receiver.PacketArrived(1, now, now.Add(10*time.Millisecond), 1_000, false)
				receiver.PacketArrived(2, now, now.Add(30*time.Millisecond), 1_000, false)

				Expect(receiver.qDelay).To(BeZero())
				Expect(receiver.logWin.QueueBuildup()).To(BeTrue())
			})

			It("expires receiver statistics when feedback is generated", func() {
				receiver, err := NewReceiver(Config{LogWin: 100 * time.Millisecond})
				Expect(err).NotTo(HaveOccurred())
				receiver.PacketArrived(
					1,
					time.Now().Add(-time.Second),
					time.Now().Add(-time.Second+time.Millisecond),
					1_000,
					false,
				)

				feedback := receiver.GenerateFeedback()
				Expect(feedback.RecvRate).To(BeZero())
				Expect(feedback.QueueBuildup).To(BeFalse())
			})

			It("does not create NaN ratios for an empty interval", func() {
				config, err := resolveConfig(Config{})
				Expect(err).NotTo(HaveOccurred())
				ratio := smoothedRatio(config, 0, 0, 0.25)
				Expect(ratio).To(Equal(0.25))
				Expect(math.IsNaN(ratio)).To(BeFalse())
			})

			It("expires sender statistics when loss is registered or feedback is generated", func() {
				sender, err := NewSender(Config{LogWin: 100 * time.Millisecond})
				Expect(err).NotTo(HaveOccurred())
				old := uint64(time.Now().Add(-time.Second).UnixMicro())

				sender.PacketDelivered(1, old, 1_000, false)
				sender.FeedbackReport(Feedback{}, 20*time.Millisecond)
				Expect(sender.logWin.ArrivedPackets()).To(BeZero())

				sender.LostPacket(2, old, 20*time.Millisecond)
				Expect(sender.logWin.LostPackets()).To(BeZero())
			})

			It("serializes concurrent sender and receiver updates", func() {
				receiver, err := NewReceiver(Config{})
				Expect(err).NotTo(HaveOccurred())
				sender, err := NewSender(Config{})
				Expect(err).NotTo(HaveOccurred())
				now := time.Now()

				var wg sync.WaitGroup
				for i := 0; i < 20; i++ {
					wg.Add(2)
					go func(i int) {
						defer wg.Done()
						arrival := now.Add(time.Duration(i) * time.Millisecond)
						receiver.PacketArrived(uint64(i+1), arrival.Add(-10*time.Millisecond), arrival, 1_000, false)
					}(i)
					go func(i int) {
						defer wg.Done()
						sender.PacketDelivered(uint64(i+1), uint64(now.Add(time.Duration(i)*time.Millisecond).UnixMicro()), 1_000, false)
						sender.FeedbackReport(receiver.GenerateFeedback(), 20*time.Millisecond)
					}(i)
				}
				wg.Wait()

				Expect(receiver.GenerateFeedback().RecvRate).To(BeNumerically(">=", 0))
			})

			It("keeps explicitly configured duration units", func() {
				conf, err := resolveConfig(Config{
					FeedbackDelta: 20 * time.Millisecond,
					RefCongLevel:  15 * time.Millisecond,
				})
				Expect(err).NotTo(HaveOccurred())

				Expect(conf.FeedbackDelta).To(Equal(20 * time.Millisecond))
				Expect(conf.RefCongLevel).To(Equal(15 * time.Millisecond))
				Expect(conf.feedbackDeltaMicros).To(Equal(uint64(20_000)))
			})

			It("configures the sample windows with RFC defaults", func() {
				defaultReceiver, err := NewReceiver(Config{})
				Expect(err).NotTo(HaveOccurred())
				Expect(defaultReceiver.config.LossIntervalWin).To(Equal(uint(8)))
				Expect(defaultReceiver.config.DelayWin).To(Equal(uint(15)))

				configuredReceiver, err := NewReceiver(Config{
					LossIntervalWin: 4,
					DelayWin:        9,
				})
				Expect(err).NotTo(HaveOccurred())
				Expect(configuredReceiver.config.LossIntervalWin).To(Equal(uint(4)))
				Expect(configuredReceiver.config.DelayWin).To(Equal(uint(9)))
			})

			It("rejects invalid time configuration", func() {
				_, err := NewSender(Config{FeedbackDelta: -time.Millisecond})
				Expect(err).To(MatchError(ContainSubstring("FeedbackDelta cannot be negative")))

				_, err = NewSender(Config{LogWin: time.Nanosecond})
				Expect(err).To(MatchError(ContainSubstring("LogWin must be at least one microsecond")))

				_, err = NewReceiver(Config{DelayWin: ^uint(0)})
				Expect(err).To(MatchError(ContainSubstring("DelayWin exceeds supported range")))

				_, err = NewSenderOnly(Config{FeedbackDelta: -time.Millisecond})
				Expect(err).To(MatchError(ContainSubstring("FeedbackDelta cannot be negative")))
			})
		})
	})
})

func addPacket(r *Receiver, id uint64, sendTs uint64, owd uint64) {
	departure := time.UnixMilli(int64(sendTs))
	arrival := time.UnixMilli(int64(sendTs + owd))
	size := uint64(8000)
	r.PacketArrived(id, departure, arrival, size, false)
}

func TestAll(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "General Suite")
}
