package windows

import (
	"slices"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Delay window test", func() {
	Context("test", func() {
		It("simple test", func() {
			delayWin := NewDelayWindow(5)

			for i := 0; i < 4; i++ {
				delayWin.AddSample(100)
			}

			res := delayWin.MinDelay()
			Expect(res).To(Equal(uint64(100)))

			delayWin.AddSample(50)
			res = delayWin.MinDelay()
			Expect(res).To(Equal(uint64(50)))

			for i := 0; i < 4; i++ {
				delayWin.AddSample(200)
			}

			res = delayWin.MinDelay()
			Expect(res).To(Equal(uint64(50)))

			delayWin.AddSample(300)
			res = delayWin.MinDelay()
			Expect(res).To(Equal(uint64(200)))
		})

		It("matches a reference window across repeated expirations", func() {
			delayWin := NewDelayWindow(7)
			reference := make([]uint64, 0, 7)
			samples := []uint64{9, 8, 7, 6, 10, 11, 5, 4, 20, 3, 15, 2, 30, 1}

			for _, sample := range samples {
				delayWin.AddSample(sample)
				reference = append(reference, sample)
				if len(reference) > 7 {
					reference = reference[1:]
				}
				Expect(delayWin.MinDelay()).To(Equal(slices.Min(reference)))
			}

			Expect(len(delayWin.minimums)).To(BeNumerically("<=", 14))
		})

		It("uses size one for non-positive configurations", func() {
			delayWin := NewDelayWindow(0)
			delayWin.AddSample(10)
			delayWin.AddSample(5)
			Expect(delayWin.MinDelay()).To(Equal(uint64(5)))
		})
	})
})
