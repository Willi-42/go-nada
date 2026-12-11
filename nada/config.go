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

func populateConfig(c *Config) *Config {
	if c.Priority == 0.0 {
		c.Priority = PRIO
	}

	c.MinRate = setDefaultInt(c.MinRate, RMIN)
	c.MaxRate = setDefaultInt(c.MaxRate, RMAX)
	c.StartRate = setDefaultInt(c.StartRate, RMIN)
	c.RefCongLevel = setDefaultDuration(c.RefCongLevel, XREF)
	c.Kappa = setDefaultFloat(c.Kappa, KAPPA)
	c.Eta = setDefaultFloat(c.Eta, ETA)
	c.Tau = setDefaultDuration(c.Tau, TAU)
	c.FeedbackDelta = setDefaultDuration(c.FeedbackDelta, DELTA)
	c.LogWin = setDefaultDuration(c.LogWin, LOGWIN)
	c.QEPS = setDefaultDuration(c.QEPS, QEPS)
	c.DFILT = setDefaultDuration(c.DFILT, DFILT)
	c.MaxRampUpFactor = setDefaultFloat(c.MaxRampUpFactor, GAMMA_MAX)
	c.MaxGradualUpdateFactor = setDefaultFloat(c.MaxGradualUpdateFactor, GRAD_UPDATE_FACTOR)
	c.QBOUND = setDefaultDuration(c.QBOUND, QBOUND)
	c.MULTILOSS = setDefaultFloat(c.MULTILOSS, MULTILOSS)
	c.QTH = setDefaultDuration(c.QTH, QTH)
	c.LAMBDA = setDefaultFloat(c.LAMBDA, LAMBDA)
	c.PLRREF = setDefaultFloat(c.PLRREF, PLRREF)
	c.PMRREF = setDefaultFloat(c.PMRREF, PMRREF)
	c.DLOSS = setDefaultDuration(c.DLOSS, DLOSS)
	c.DMARK = setDefaultDuration(c.DMARK, DMARK)
	c.ALPHA = setDefaultFloat(c.ALPHA, ALPHA)

	for _, value := range []time.Duration{
		c.RefCongLevel,
		c.Tau,
		c.FeedbackDelta,
		c.LogWin,
		c.QEPS,
		c.DFILT,
		c.QBOUND,
		c.QTH,
		c.DLOSS,
		c.DMARK,
	} {
		durationMicroseconds(value)
	}

	// UseDefaultGradualUpdates, DeactivateQDelayWrapping & SmoothDelaySamples are false if not given == default

	return c
}

func setDefaultDuration(value, defaultValue time.Duration) time.Duration {
	if value == 0 {
		return defaultValue
	}
	return value
}

func durationMicroseconds(value time.Duration) uint64 {
	if value < 0 {
		panic("nada: time configuration cannot be negative")
	}
	micros := value.Microseconds()
	if value > 0 && micros == 0 {
		panic("nada: time configuration must be at least one microsecond")
	}
	return uint64(micros)
}

func setDefaultInt(value, defaultValue uint64) uint64 {
	if value == 0 {
		return defaultValue
	}

	return value
}

func setDefaultFloat(value, defaultValue float64) float64 {
	if value == 0.0 {
		return defaultValue
	}

	return value
}
