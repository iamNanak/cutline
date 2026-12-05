package bus_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/iamNanak/cutline/pkg/bus"
)

func TestPublishReachesEveryConsumerEvenWhenOneFails(t *testing.T) {
	b := bus.New()
	var calls []string
	b.Subscribe("render.finished", "first", func(context.Context, bus.Message) error {
		calls = append(calls, "first")
		return errors.New("busy")
	})
	b.Subscribe("render.finished", "second", func(context.Context, bus.Message) error {
		calls = append(calls, "second")
		return nil
	})
	b.Subscribe("other.topic", "third", func(context.Context, bus.Message) error {
		calls = append(calls, "third")
		return nil
	})

	err := b.Publish(context.Background(), bus.Message{ID: "evt_1", Topic: "render.finished"})
	if err == nil || !strings.Contains(err.Error(), "consumer first") {
		t.Fatalf("want the failing consumer named in the error, got %v", err)
	}
	if strings.Join(calls, ",") != "first,second" {
		t.Fatalf("calls = %v; want both render consumers, in order, and not the other topic", calls)
	}
}

func TestPublishWithoutConsumersIsFine(t *testing.T) {
	if err := bus.New().Publish(context.Background(), bus.Message{Topic: "nobody.listens"}); err != nil {
		t.Fatal(err)
	}
}
