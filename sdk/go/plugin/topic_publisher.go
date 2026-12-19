package plugin

import (
	"context"
	"log"
	"sync"
)

// TopicPublisher keeps one kernel topic in step with a piece of in-memory state: Mark() says "the state changed";
// a single goroutine then builds the snapshot (when it gets to it, so the newest state wins) and publishes it.
// A burst of changes becomes one or two publishes; publishes never overlap or arrive out of order.
//
// A failed publish is logged and retried on the next Mark — the topic stays at the last snapshot that got through.
type TopicPublisher struct {
	publish func(ctx context.Context, payload any) error
	topic   string
	build   func() any

	wake chan struct{}
	done chan struct{}
	once sync.Once
	wg   sync.WaitGroup
}

// NewTopicPublisher publishes build()'s result on topic through env (a no-op when the plugin runs without a kernel,
// as in unit tests). Close it when the plugin stops.
func NewTopicPublisher(env RuntimeEnv, topic string, build func() any) *TopicPublisher {
	return newTopicPublisher(topic, build, func(ctx context.Context, payload any) error {
		return env.PublishTopic(ctx, topic, payload)
	})
}

func newTopicPublisher(topic string, build func() any, publish func(ctx context.Context, payload any) error) *TopicPublisher {
	p := &TopicPublisher{
		publish: publish,
		topic:   topic,
		build:   build,
		wake:    make(chan struct{}, 1),
		done:    make(chan struct{}),
	}
	p.wg.Add(1)
	go p.loop()
	return p
}

// Mark asks for a publish of the current state. Never blocks.
func (p *TopicPublisher) Mark() {
	select {
	case p.wake <- struct{}{}:
	default:
	}
}

// Close stops the publisher after the publish in flight (if any); later Marks are ignored.
func (p *TopicPublisher) Close() {
	p.once.Do(func() { close(p.done) })
	p.wg.Wait()
}

func (p *TopicPublisher) loop() {
	defer p.wg.Done()
	for {
		select {
		case <-p.done:
			return
		case <-p.wake:
		}
		if err := p.publish(context.Background(), p.build()); err != nil {
			log.Printf("topic %s: publish failed: %v", p.topic, err)
		}
	}
}
