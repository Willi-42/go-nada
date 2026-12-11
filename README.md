# go-nada

A Go implementation of Network-Assisted Dynamic Adaptation (NADA), a congestion-control algorithm for real-time media.

The algorithm is based on [RFC 8698](https://www.rfc-editor.org/rfc/rfc8698).

## Operation modes

The package supports two ways to obtain the receiver-side measurements needed by NADA.

### Sender-only mode

Use `SenderOnly` when acknowledgments are available at the sender and NADA receives no separate feedback from a remote receiver. The package derives delay, receiving rate, marking ratio, and loss ratio from per-packet acknowledgments.

```go
config := nada.Config{
    MinRate:       150_000,
    MaxRate:       1_500_000,
    StartRate:     300_000,
    FeedbackDelta: 100 * time.Millisecond,
}

controller, err := nada.NewSenderOnly(config)
if err != nil {
    return err
}

// For every acknowledged packet:
controller.OnAck(
    sequenceNumber,
    departure,
    arrival,
    packetSizeBits,
    ecnMarked,
)

// For every packet that the transport reports as lost:
controller.OnLoss(sequenceNumber, departure)

// Keep the RTT estimate current.
controller.UpdateRTT(rtt)

// Call after a feedback interval to calculate the new media rate in bps.
targetRate := controller.UpdateTargetRate()
```

A transport that collects feedback into batches can use `OnAcks` instead. Each batch is processed and produces one new rate:

```go
acks := []nada.Acknowledgment{
    {
        SeqNr:     1,
        Departure: departure,
        Arrival:   arrival,
        SizeBit:   12_000,
        Marked:    false,
        Arrived:   true,
    },
    {
        SeqNr:     2,
        Departure: anotherDeparture,
        Arrived:   false,
    },
}

targetRate := controller.OnAcks(rtt, acks)
```

Feedback should be processed regularly, normally at `FeedbackDelta`. `OnAck` and `OnLoss` update measurements; `UpdateTargetRate` performs the rate calculation.

### Split mode

Use split mode when a remote receiver can measure arrivals and send compact feedback back to the sender.

The receiver registers every media packet and periodically creates feedback:

```go
receiver, err := nada.NewReceiver(config)
if err != nil {
    return err
}

receiver.PacketArrived(
    sequenceNumber,
    departure,
    arrival,
    packetSizeBits,
    ecnMarked,
)

feedback := receiver.GenerateFeedback()
// Send feedback to the sender side.
```

The sender registers local delivery/loss information and processes the received feedback together with its current RTT:

```go
sender, err := nada.NewSender(config)
if err != nil {
    return err
}

sender.PacketDelivered(
    sequenceNumber,
    uint64(arrival.UnixMicro()),
    packetSizeBits,
    ecnMarked,
)

// Register transport-detected losses, for example from a NACK.
sender.LostPacket(sequenceNumber, timestampMicros, rtt)

targetRate := sender.FeedbackReport(feedback, rtt)
```

`Feedback` contains:

- `RecvRate`: receiving rate in bits per second
- `Delay`: latest filtered queueing-delay estimate in microseconds
- `QueueBuildup`: whether queue buildup was observed within the logging window

The application is responsible for transporting feedback between the receiver and sender.

## Configuration

All NADA time values use `time.Duration`. Specify units explicitly:

```go
config := nada.Config{
    FeedbackDelta: 20 * time.Millisecond,
    LogWin:        500 * time.Millisecond,
    RefCongLevel:  10 * time.Millisecond,
}
```

Zero-valued fields receive the RFC-oriented defaults from `nada/config.go`. Constructors return an error for invalid durations or unsupported window sizes.

The main tuning parameters are:

- `RefCongLevel`: reference congestion level; the default is 10 ms. Increasing it generally makes the target rate more stable but permits more standing delay.
- `Kappa`: overall reactivity of gradual updates. Values below `0.5` are less reactive; values above `0.5` are more reactive.
- `Eta`: weight of the recent change in congestion. Values below `2` react less strongly to changes; values above `2` react more strongly.
- `DelayWin`: number of per-packet delay samples used by the minimum filter; the default is 15.

## Differences from RFC 8698

- Equation 5 in [Section 4.3](https://www.rfc-editor.org/rfc/rfc8698#name-sender-side-algorithm) does not depend on the maximum target rate by default. Set `UseDefaultGradualUpdates` to restore the RFC calculation with `RMAX`.
- The gradual-update increase is limited to `MaxGradualUpdateFactor`.
- Losses are registered by the transport, for example from NACKs, instead of being inferred only from received-packet sequence-number gaps.

## Practical notes

### Clock skew

If a receiver timestamp is earlier than the corresponding sender timestamp, the receiver treats the difference as clock skew. It applies a positive offset to subsequent one-way-delay measurements and recomputes the baseline delay so measurements remain non-negative.

### Pacing

NADA requires a paced media stream for stable operation. Bursty transmission can create latency spikes in delay measurements and make the calculated target rate unstable, even if the average sending rate is correct.
