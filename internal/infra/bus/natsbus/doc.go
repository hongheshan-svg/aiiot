// Package natsbus implements the bus on NATS. The "embedded" driver runs a
// NATS server with JetStream inside the process, reached over an in-process
// connection without any network port; the "nats" driver connects to an
// external server or cluster. Both share one implementation of bus.Bus.
//
// Behaviour callers should know beyond the bus contract:
//
//   - While the connection is down, Publish, Request, Subscribe, PublishDurable
//     and Respond fail at once; nothing is buffered for later. A connection that
//     is dead but not yet detected as such can still swallow plain messages,
//     which are at-most-once. Subscriptions and consumers resume by themselves
//     after a reconnect.
//   - In a NATS cluster of several servers, Subscribe returns once the server it
//     is connected to knows the subscription. The other servers learn of it
//     asynchronously, shortly afterwards.
//   - A stream that captures a subject answers requests on it with its own
//     acknowledgement. Request reports that as an error, so request subjects
//     and stream subjects must not overlap.
//   - AckWait and MaxDeliver belong to the durable name, like the filter; the
//     latest Consume sets them for all consumers. Concurrency is per Consume.
//   - Unsubscribe of a consumer can leave a message to wait for the ack wait
//     (plus a tenth) in these cases. The connection drops while it is on its
//     way. In a cluster or behind a leaf node, the server that leads the
//     consumer has not yet learned, for a few milliseconds, that the request is
//     gone. The server does not confirm the withdrawal within 2s and the
//     connection is closed before the message arrives.
//   - The embedded server syncs its files to disk every few seconds, not on
//     every message: a power failure or kernel crash can lose the last ones. A
//     crash of the process alone does not.
package natsbus
