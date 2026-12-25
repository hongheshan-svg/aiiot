package natsbus_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/infra/bus"
)

func onBenchServers(b *testing.B, f func(b *testing.B, node bus.Bus)) {
	b.Run("embedded", func(b *testing.B) { f(b, openBus(b, embeddedConfig(b.TempDir()))) })
	b.Run("external", func(b *testing.B) { f(b, openBus(b, natsConfig(externalURL(b)))) })
}

// One message at a time: the time from Publish to the handler.
func BenchmarkPublishReceive(b *testing.B) {
	onBenchServers(b, func(b *testing.B, node bus.Bus) {
		got := make(chan struct{}, 1)
		_, err := node.Subscribe("bench.plain", func(*bus.Msg) { got <- struct{}{} })
		require.NoError(b, err)
		data := make([]byte, 256)
		ctx := context.Background()
		for b.Loop() {
			if err := node.Publish(ctx, "bench.plain", data); err != nil {
				b.Fatal(err)
			}
			<-got
		}
	})
}

// One publisher waiting for every acknowledgement.
func BenchmarkPublishDurable(b *testing.B) {
	onBenchServers(b, func(b *testing.B, node bus.Bus) {
		p := newStream(b, node)
		data := make([]byte, 256)
		ctx := context.Background()
		for b.Loop() {
			if err := node.PublishDurable(ctx, p+".x", data); err != nil {
				b.Fatal(err)
			}
		}
	})
}

// One consumer: pull, handle, acknowledge, for each message.
func BenchmarkConsume(b *testing.B) {
	onBenchServers(b, func(b *testing.B, node bus.Bus) {
		p := newStream(b, node)
		data := make([]byte, 256)
		ctx := context.Background()
		got := make(chan struct{})
		_, err := node.Consume(ctx, p, "d", func(ctx context.Context, _ *bus.Msg) error {
			select {
			case got <- struct{}{}:
			case <-ctx.Done():
			}
			return nil
		})
		require.NoError(b, err)
		for b.Loop() {
			if err := node.PublishDurable(ctx, p+".x", data); err != nil {
				b.Fatal(err)
			}
			<-got
		}
	})
}
