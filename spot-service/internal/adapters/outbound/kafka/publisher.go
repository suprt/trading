package kafka

import (
	"context"

	sharedkafka "github.com/suprt/trading/shared/kafka"
	"github.com/twmb/franz-go/pkg/kgo"
)

type Publisher struct {
	client *kgo.Client
}

func NewPublisher(client *kgo.Client) *Publisher {
	return &Publisher{client: client}
}

func (p *Publisher) Publish(ctx context.Context, topic, key string, payload []byte, headers map[string]string) error {
	rec := &kgo.Record{
		Topic:   topic,
		Key:     []byte(key),
		Value:   payload,
		Headers: sharedkafka.MapToHeaders(headers),
	}
	return p.client.ProduceSync(ctx, rec).FirstErr()
}
