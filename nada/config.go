package nada

import "time"

const (
	PRIO               float64 = 1.0
	RMIN               uint64  = 150000  // bps
	RMAX               uint64  = 1500000 // bps
	XREF                       = 10 * time.Millisecond
	KAPPA              float64 = 0.5
	ETA                float64 = 2.0
	TAU                        = 500 * time.Millisecond
	DELTA                      = 100 * time.Millisecond
	LOGWIN                     = 500 * time.Millisecond
	LOSSINTERVALWIN    uint    = 8
	DELAYWIN           uint    = 15
	QEPS                       = 10 * time.Millisecond
	DFILT                      = 120 * time.Millisecond
	GAMMA_MAX          float64 = 0.1
	QBOUND                     = 50 * time.Millisecond
	MULTILOSS          float64 = 7.0
	QTH                        = 50 * time.Millisecond
	LAMBDA             float64 = 0.5
	PLRREF             float64 = 0.01
	PMRREF             float64 = 0.01
	DLOSS                      = 10 * time.Millisecond
	DMARK                      = 2 * time.Millisecond
	ALPHA              float64 = 0.1
	GRAD_UPDATE_FACTOR float64 = 0.02
)

type Config struct {
	Priority               float64       // Weight of priority of the flow
	MinRate                uint64        // minimum rate supported by encoder in bps
	MaxRate                uint64        // maximum rate supported by encoder in bps
	StartRate              uint64        // at which rate NADA should start (default: MinRate)
	RefCongLevel           time.Duration // Reference congestion level
	Kappa                  float64       // Scaling parameter for gradual rate update calculation
	Eta                    float64       // Scaling parameter for gradual rate update calculation
	Tau                    time.Duration // Upper bound of RTT in gradual rate update calculation
	FeedbackDelta          time.Duration // Target feedback interval
	LogWin                 time.Duration // Observation window in time for calculating packet summary statistics at receiver
	LossIntervalWin        uint          // Number of loss intervals used to calculate the average loss interval
	DelayWin               uint          // Number of per-packet delay samples used by the minimum delay filter
	QEPS                   time.Duration // Threshold for determining queuing delay buildup at receiver
	DFILT                  time.Duration // Bound on filtering delay for RampUp Mode
	MaxRampUpFactor        float64       // GAMMA_MAX: Upper bound on rate increase ratio for accelerated ramp up
	MaxGradualUpdateFactor float64       // Upper/Lower bound on rate increase/decrease ratio for gradual updates
	QBOUND                 time.Duration // Upper bound on self-inflicted queuing delay during ramp up
	MULTILOSS              float64       // Multiplier for self-scaling the expiration threshold of the last observed loss (loss_exp) based on measured average loss interval (loss_int)
	QTH                    time.Duration // Delay threshold for invoking non-linear warping
	LAMBDA                 float64       // Scaling parameter in the exponent of non-linear warping
	PLRREF                 float64       // Reference packet loss ratio
	PMRREF                 float64       // Reference packet marking ratio
	DLOSS                  time.Duration // Reference delay penalty for loss when packet loss ratio is at PLRREF
	DMARK                  time.Duration // Reference delay penalty for ECN marking when packet marking is at PM
	ALPHA                  float64       // Smoothing factor in exponential smoothing of packet loss and marking ratios

	DeactivateQDelayWrapping bool // do not apply wrapping of qdely
	SmoothDelaySamples       bool // Smooth delay samples with exponential moving average
	UseDefaultGradualUpdates bool // Use default gradual update mode that depends on MaxRate
}

type runtimeConfig struct {
	Config

	refCongLevelMicros  uint64
	tauMicros           uint64
	feedbackDeltaMicros uint64
	logWinMicros        uint64
	qepsMicros          uint64
	dfiltMicros         uint64
	qboundMicros        uint64
	qthMicros           uint64
	dlossMicros         uint64
	dmarkMicros         uint64
	lossIntervalWin     int
	delayWin            int
}

func resolveConfig(conf Config) runtimeConfig {
	conf.Priority = defaultIfZero(conf.Priority, PRIO)
	conf.MinRate = defaultIfZero(conf.MinRate, RMIN)
	conf.MaxRate = defaultIfZero(conf.MaxRate, RMAX)
	conf.StartRate = defaultIfZero(conf.StartRate, RMIN)
	conf.Kappa = defaultIfZero(conf.Kappa, KAPPA)
	conf.Eta = defaultIfZero(conf.Eta, ETA)
	conf.LossIntervalWin = defaultIfZero(conf.LossIntervalWin, LOSSINTERVALWIN)
	conf.DelayWin = defaultIfZero(conf.DelayWin, DELAYWIN)
	conf.MaxRampUpFactor = defaultIfZero(conf.MaxRampUpFactor, GAMMA_MAX)
	conf.MaxGradualUpdateFactor = defaultIfZero(conf.MaxGradualUpdateFactor, GRAD_UPDATE_FACTOR)
	conf.MULTILOSS = defaultIfZero(conf.MULTILOSS, MULTILOSS)
	conf.LAMBDA = defaultIfZero(conf.LAMBDA, LAMBDA)
	conf.PLRREF = defaultIfZero(conf.PLRREF, PLRREF)
	conf.PMRREF = defaultIfZero(conf.PMRREF, PMRREF)
	conf.ALPHA = defaultIfZero(conf.ALPHA, ALPHA)

	refCongLevelMicros := resolveDuration(&conf.RefCongLevel, XREF)
	tauMicros := resolveDuration(&conf.Tau, TAU)
	feedbackDeltaMicros := resolveDuration(&conf.FeedbackDelta, DELTA)
	logWinMicros := resolveDuration(&conf.LogWin, LOGWIN)
	qepsMicros := resolveDuration(&conf.QEPS, QEPS)
	dfiltMicros := resolveDuration(&conf.DFILT, DFILT)
	qboundMicros := resolveDuration(&conf.QBOUND, QBOUND)
	qthMicros := resolveDuration(&conf.QTH, QTH)
	dlossMicros := resolveDuration(&conf.DLOSS, DLOSS)
	dmarkMicros := resolveDuration(&conf.DMARK, DMARK)

	// UseDefaultGradualUpdates, DeactivateQDelayWrapping & SmoothDelaySamples are false if not given == default

	return runtimeConfig{
		Config:              conf,
		refCongLevelMicros:  refCongLevelMicros,
		tauMicros:           tauMicros,
		feedbackDeltaMicros: feedbackDeltaMicros,
		logWinMicros:        logWinMicros,
		qepsMicros:          qepsMicros,
		dfiltMicros:         dfiltMicros,
		qboundMicros:        qboundMicros,
		qthMicros:           qthMicros,
		dlossMicros:         dlossMicros,
		dmarkMicros:         dmarkMicros,
		lossIntervalWin:     windowSize(conf.LossIntervalWin),
		delayWin:            windowSize(conf.DelayWin),
	}
}

func resolveDuration(value *time.Duration, defaultValue time.Duration) uint64 {
	*value = defaultIfZero(*value, defaultValue)
	if *value < 0 {
		panic("nada: time configuration cannot be negative")
	}

	micros := value.Microseconds()
	if *value > 0 && micros == 0 {
		panic("nada: time configuration must be at least one microsecond")
	}
	return uint64(micros)
}

func windowSize(value uint) int {
	converted := int(value)
	if converted <= 0 || uint(converted) != value {
		panic("nada: window size exceeds supported range")
	}
	return converted
}

func defaultIfZero[T comparable](value, defaultValue T) T {
	var zero T
	if value == zero {
		return defaultValue
	}
	return value
}
