package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/aws/arn"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/sqs"

	"furniture-digest-generator/internal/logger"
)

type notificationLedgerWriter interface {
	RecordNotificationScheduled(context.Context, string, string, string, time.Time) error
}

type digestSender interface {
	SendDigests(context.Context, []userDigest) error
}

type sqsClient interface {
	GetQueueUrl(context.Context, *sqs.GetQueueUrlInput, ...func(*sqs.Options)) (*sqs.GetQueueUrlOutput, error)
	SendMessage(context.Context, *sqs.SendMessageInput, ...func(*sqs.Options)) (*sqs.SendMessageOutput, error)
}

type notificationsQueue struct {
	client   sqsClient
	queueURL string
}

func enqueueDigests(ctx context.Context, ledger notificationLedgerWriter, queue digestSender, digests []userDigest, scheduledAt time.Time) error {
	logger.Get().Debug("recording notification delivery ledger entries", "count", len(digests))
	for _, digest := range digests {
		if err := ledger.RecordNotificationScheduled(ctx, digest.IdempotencyKey, digest.UserID, digest.Type, scheduledAt); err != nil {
			return fmt.Errorf("record delivery ledger for user %q: %w", digest.UserID, err)
		}
	}
	logger.Get().Debug("recorded notification delivery ledger entries", "count", len(digests))
	return queue.SendDigests(ctx, digests)
}

func notificationsQueueARNFromEnv() (arn.ARN, error) {
	value := strings.TrimSpace(os.Getenv("NOTIFICATIONS_QUEUE_ARN"))
	if value == "" {
		return arn.ARN{}, fmt.Errorf("NOTIFICATIONS_QUEUE_ARN must be set")
	}

	queueARN, err := arn.Parse(value)
	if err != nil {
		return arn.ARN{}, fmt.Errorf("parse NOTIFICATIONS_QUEUE_ARN: %w", err)
	}
	if queueARN.Service != "sqs" || queueARN.Region == "" || queueARN.AccountID == "" || queueARN.Resource == "" {
		return arn.ARN{}, fmt.Errorf("NOTIFICATIONS_QUEUE_ARN must be a complete SQS queue ARN")
	}
	return queueARN, nil
}

func newNotificationsQueue(ctx context.Context, queueARN arn.ARN) (*notificationsQueue, error) {
	logger.Get().Debug("loading AWS configuration for SQS", "region", queueARN.Region)
	cfg, err := config.LoadDefaultConfig(ctx, config.WithRegion(queueARN.Region))
	if err != nil {
		return nil, fmt.Errorf("load AWS configuration: %w", err)
	}
	return newNotificationsQueueWithClient(ctx, sqs.NewFromConfig(cfg), queueARN)
}

func newNotificationsQueueWithClient(ctx context.Context, client sqsClient, queueARN arn.ARN) (*notificationsQueue, error) {
	logger.Get().Info("resolving SQS queue URL")
	queue, err := client.GetQueueUrl(ctx, &sqs.GetQueueUrlInput{
		QueueName:              aws.String(queueARN.Resource),
		QueueOwnerAWSAccountId: aws.String(queueARN.AccountID),
	})
	if err != nil {
		return nil, fmt.Errorf("get SQS queue URL: %w", err)
	}
	if queue == nil || queue.QueueUrl == nil || *queue.QueueUrl == "" {
		return nil, fmt.Errorf("get SQS queue URL: response did not contain a queue URL")
	}

	logger.Get().Debug("resolved SQS queue URL")
	return &notificationsQueue{
		client:   client,
		queueURL: *queue.QueueUrl,
	}, nil
}

func (q *notificationsQueue) SendDigests(ctx context.Context, digests []userDigest) error {
	logger.Get().Info("sending digest messages to SQS", "count", len(digests))
	for _, digest := range digests {
		message, err := json.Marshal(digest)
		if err != nil {
			return fmt.Errorf("encode digest for user %q: %w", digest.UserID, err)
		}
		_, err = q.client.SendMessage(ctx, &sqs.SendMessageInput{
			QueueUrl:    aws.String(q.queueURL),
			MessageBody: aws.String(string(message)),
		})
		if err != nil {
			return fmt.Errorf("send digest for user %q: %w", digest.UserID, err)
		}
	}
	logger.Get().Info("sent digest messages to SQS", "count", len(digests))
	return nil
}
