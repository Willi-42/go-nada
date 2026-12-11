package windows

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Loss Intervall", func() {
	Context("test", func() {
		It("counts complete loss intervals by sequence number", func() {
			lossInt := newLossIntervall(8)

			for seq := uint64(0); seq < 5; seq++ {
				lossInt.addPacket(seq)
			}
			Expect(lossInt.avgLossInt()).To(BeZero())

			lossInt.addLoss(5, 100, 1_000)
			lossInt.addPacket(12)
			Expect(lossInt.avgLossInt()).To(Equal(float64(8)))

			lossInt.addLoss(15, 2_000, 1_000)
			Expect(lossInt.avgLossInt()).To(Equal(float64(10)))
		})

		It("groups losses within one RTT", func() {
			lossInt := newLossIntervall(8)
			lossInt.addLoss(10, 100, 1_000)
			lossInt.addLoss(12, 900, 1_000)

			Expect(lossInt.intervals).To(Equal([]uint64{3}))

			lossInt.addPacket(20)
			packetsSinceLoss, gotLoss := lossInt.currentInt()
			Expect(gotLoss).To(BeTrue())
			Expect(packetsSinceLoss).To(Equal(uint64(8)))
		})

		It("starts a new event after one RTT", func() {
			lossInt := newLossIntervall(8)
			lossInt.addLoss(10, 100, 1_000)
			lossInt.addLoss(11, 900, 1_000)
			lossInt.addLoss(12, 1_200, 1_000)

			Expect(lossInt.intervals).To(Equal([]uint64{1, 2}))
		})

		It("accounts for packets received before delayed loss detection", func() {
			lossInt := newLossIntervall(8)
			lossInt.addPacket(20)
			lossInt.addLoss(15, 2_000, 1_000)

			Expect(lossInt.intervals).To(Equal([]uint64{6}))
			packetsSinceLoss, gotLoss := lossInt.currentInt()
			Expect(gotLoss).To(BeTrue())
			Expect(packetsSinceLoss).To(Equal(uint64(5)))
		})

		It("drops old intervals", func() {
			lossInt := newLossIntervall(2)

			lossInt.addLoss(10, 0, 10)
			lossInt.addLoss(20, 20, 10)
			lossInt.addLoss(30, 40, 10)
			lossInt.addLoss(40, 60, 10)

			Expect(lossInt.intervals).To(Equal([]uint64{1, 10, 10}))
		})
	})
})
