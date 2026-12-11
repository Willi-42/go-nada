package nada

import (
	"math"

	"github.com/Willi-42/go-nada/nada/windows"
)

// smoothedRatio calculates the smoothed loss/marking ratio
func smoothedRatio(conf runtimeConfig, currentCnt uint64, totoalCnt uint64, prevRatio float64) float64 {
	if totoalCnt == 0 {
		return prevRatio
	}

	currRatio := float64(currentCnt) / float64(totoalCnt)
	return conf.ALPHA*currRatio + (1-conf.ALPHA)*prevRatio
}

// aggregateCng calculates the aggregated congestion signal (x_curr)
func aggregateCng(conf runtimeConfig, d_tilde uint64, p_mark, p_loss float64) uint64 {
	dmark := float64(conf.dmarkMicros) * math.Pow(p_mark/conf.PMRREF, 2)
	dloss := float64(conf.dlossMicros) * math.Pow(p_loss/conf.PLRREF, 2)

	// max penalty caused by losses/marks
	dloss = min(dloss, 100000)
	dmark = min(dmark, 100000)

	return d_tilde + uint64(dmark+dloss)
}

// nonLinWrappingQDelay calculates the non linear wrapping (d_tilde) of the queueing delay (d_queue)
func nonLinWrappingQDelay(conf runtimeConfig, qDelay uint64) uint64 {
	exponent := -conf.LAMBDA * (float64(qDelay-conf.qthMicros) / float64(conf.qthMicros))
	return uint64(float64(conf.qthMicros) * math.Exp(exponent))
}

func wrapQDelay(conf runtimeConfig, qDelay uint64, logWin *windows.LogWindow) uint64 {
	updatedDelay := qDelay

	if conf.DeactivateQDelayWrapping {
		return updatedDelay
	}

	// loss_exp self-scales with the average packet loss interval with a multiplier MULTILOSS
	// Threshold value for setting the last observed packet loss to expiration.
	// Measured in terms of packet counts.
	avgLossInt := logWin.AvgLossInterval()
	lossExpirationWindow := uint64(conf.MULTILOSS * avgLossInt)

	// calculate non-linear warping of delay (d_tilde)
	// if the last observed packet loss is within the expiration window of lossExpirationWindow

	packetsSinceLoss, gotLoss := logWin.PacketsSinceLoss()

	if gotLoss && packetsSinceLoss <= lossExpirationWindow && qDelay >= conf.qthMicros {
		updatedDelay = nonLinWrappingQDelay(conf, qDelay)
	}

	return updatedDelay
}

func smoothDelaySamples(conf runtimeConfig, newDelay, oldDelay uint64) uint64 {
	// exponential moving average
	if conf.SmoothDelaySamples {
		beta := 0.9
		return uint64((1-beta)*float64(newDelay) + beta*float64(oldDelay))
	} else {
		return newDelay
	}
}

// rampUpRate calculates the reference rate in rampUp mode
func rampUpRate(
	config runtimeConfig,
	rttMicros uint64,
	prevRefRate uint64,
	recvRate uint64,
) uint64 {
	bound := float64(config.qboundMicros) / float64(rttMicros+config.feedbackDeltaMicros+config.dfiltMicros)
	rampUpFactor := min(config.MaxRampUpFactor, bound)

	incrRecvRate := (1 + rampUpFactor) * float64(recvRate)

	return max(prevRefRate, uint64(incrRecvRate))
}

// gradualUpdateRate calculates the reference rate in gradual update mode
func gradualUpdateRate(
	conf runtimeConfig,
	prevRefRate uint64,
	xCurr uint64,
	xPrev uint64,
	feedbackDeltaMicros uint64,
) uint64 {
	if prevRefRate == 0 {
		prevRefRate = 1 // prevent division by 0
	}

	// offset to the ideal congestion
	xIdeal := conf.Priority * float64(conf.refCongLevelMicros)

	if conf.UseDefaultGradualUpdates {
		xIdeal *= float64(conf.MaxRate) / float64(prevRefRate)
	}

	xOffset := float64(xCurr) - xIdeal

	// current congestion signal change
	xDiff := float64(xCurr) - float64(xPrev)

	tauMicros := float64(conf.tauMicros)
	updateIdeal := conf.Kappa * (float64(feedbackDeltaMicros) / tauMicros)
	updateIdeal *= (xOffset / tauMicros) * float64(prevRefRate)

	updateCurrent := conf.Kappa * conf.Eta * (xDiff / tauMicros) * float64(prevRefRate)

	totalChange := -updateIdeal - updateCurrent

	// clip rate change
	maxTotalChange := conf.MaxGradualUpdateFactor * float64(prevRefRate)

	// updatedChange := max(-maxTotalChange, totoalChange)
	updatedChange := min(maxTotalChange, totalChange)

	res := float64(prevRefRate) + updatedChange

	if res < 0 {
		res = 0
	}

	return uint64(res)
}
