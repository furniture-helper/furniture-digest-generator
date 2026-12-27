package main

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/aws/arn"
	"github.com/aws/aws-sdk-go-v2/service/sqs"
)

type fakeNotificationLedger struct {
	events      *[]string
	userIDs     []string
	keys        []string
	types       []string
	scheduledAt []time.Time
	err         error
}

func (l *fakeNotificationLedger) RecordNotificationScheduled(_ context.Context, key, userID, notificationType string, scheduledAt time.Time) error {
	*l.events = append(*l.events, "ledger")
	l.keys = append(l.keys, key)
	l.userIDs = append(l.userIDs, userID)
	l.types = append(l.types, notificationType)
	l.scheduledAt = append(l.scheduledAt, scheduledAt)
	return l.err
}

type fakeDigestSender struct {
	events  *[]string
	digests []userDigest
	err     error
}

func (s *fakeDigestSender) SendDigests(_ context.Context, digests []userDigest) error {
	*s.events = append(*s.events, "send")
	s.digests = append(s.digests, digests...)
	return s.err
}

type fakeSQSClient struct {
	queueURL    string
	queueInput  *sqs.GetQueueUrlInput
	messageBody []string
}

func TestEnqueueDigestsRecordsLedgerBeforeSending(t *testing.T) {
	runDate := time.Date(2025, time.February, 3, 10, 30, 0, 0, time.FixedZone("UTC+2", 2*60*60))
	digests := []userDigest{
		{UserID: "user-1", IdempotencyKey: "key-1", Type: "daily_digest"},
		{UserID: "user-2", IdempotencyKey: "key-2", Type: "weekly_digest"},
	}
	events := make([]string, 0)
	ledger := &fakeNotificationLedger{events: &events}
	sender := &fakeDigestSender{events: &events}

	if err := enqueueDigests(context.Background(), ledger, sender, digests, runDate); err != nil {
		t.Fatalf("enqueueDigests() error = %v", err)
	}
	if len(events) != len(digests)+1 || events[len(events)-1] != "send" {
		t.Fatalf("event order = %v, want all ledger writes before sending", events)
	}
	for i := range digests {
		if events[i] != "ledger" {
			t.Fatalf("event %d = %q, want ledger write before sending", i, events[i])
		}
		if ledger.keys[i] != digests[i].IdempotencyKey ||
			ledger.userIDs[i] != digests[i].UserID ||
			ledger.types[i] != digests[i].Type {
			t.Fatalf("ledger record %d = (%q, %q, %q), want digest values", i, ledger.keys[i], ledger.userIDs[i], ledger.types[i])
		}
		if !ledger.scheduledAt[i].Equal(runDate.UTC()) {
			t.Fatalf("scheduled_at %d = %s, want UTC run timestamp %s", i, ledger.scheduledAt[i], runDate.UTC())
		}
	}
	if len(sender.digests) != len(digests) {
		t.Fatalf("sent %d digests, want %d", len(sender.digests), len(digests))
	}
}

func TestEnqueueDigestsDoesNotSendWhenLedgerWriteFails(t *testing.T) {
	events := make([]string, 0)
	ledger := &fakeNotificationLedger{events: &events, err: errors.New("ledger unavailable")}
	sender := &fakeDigestSender{events: &events}

	err := enqueueDigests(context.Background(), ledger, sender, []userDigest{{UserID: "user-1"}}, time.Now())
	if err == nil {
		t.Fatal("enqueueDigests() error = nil, want ledger error")
	}
	if len(events) != 1 || events[0] != "ledger" {
		t.Fatalf("events = %v, want ledger write only", events)
	}
}

func (c *fakeSQSClient) GetQueueUrl(_ context.Context, input *sqs.GetQueueUrlInput, _ ...func(*sqs.Options)) (*sqs.GetQueueUrlOutput, error) {
	c.queueInput = input
	return &sqs.GetQueueUrlOutput{QueueUrl: aws.String(c.queueURL)}, nil
}

func (c *fakeSQSClient) SendMessage(_ context.Context, input *sqs.SendMessageInput, _ ...func(*sqs.Options)) (*sqs.SendMessageOutput, error) {
	c.messageBody = append(c.messageBody, aws.ToString(input.MessageBody))
	return &sqs.SendMessageOutput{}, nil
}

func TestNotificationsQueueARNFromEnv(t *testing.T) {
	t.Setenv("NOTIFICATIONS_QUEUE_ARN", "arn:aws:sqs:us-east-1:123456789012:digest-queue")

	got, err := notificationsQueueARNFromEnv()
	if err != nil {
		t.Fatalf("notificationsQueueARNFromEnv() error = %v", err)
	}
	if got.Service != "sqs" || got.Region != "us-east-1" ||
		got.AccountID != "123456789012" || got.Resource != "digest-queue" {
		t.Fatalf("notificationsQueueARNFromEnv() = %+v, want parsed SQS ARN", got)
	}
}

func TestNotificationsQueueARNFromEnvRejectsInvalidARN(t *testing.T) {
	for _, value := range []string{"", "not-an-arn", "arn:aws:sns:us-east-1:123456789012:topic"} {
		t.Run(value, func(t *testing.T) {
			t.Setenv("NOTIFICATIONS_QUEUE_ARN", value)
			if _, err := notificationsQueueARNFromEnv(); err == nil {
				t.Fatal("notificationsQueueARNFromEnv() error = nil, want validation error")
			}
		})
	}
}

func TestSendUserDigestsResolvesQueueAndSendsJSONPerDigest(t *testing.T) {
	queueARN, err := arn.Parse("arn:aws:sqs:us-east-1:123456789012:digest-queue")
	if err != nil {
		t.Fatalf("parse queue ARN: %v", err)
	}
	client := &fakeSQSClient{queueURL: "https://sqs.us-east-1.amazonaws.com/123456789012/digest-queue"}
	queue, err := newNotificationsQueueWithClient(context.Background(), client, queueARN)
	if err != nil {
		t.Fatalf("newNotificationsQueueWithClient() error = %v", err)
	}
	digests := []userDigest{
		{UserID: "user-1", IdempotencyKey: "key-1", Type: "daily_digest"},
		{UserID: "user-2", IdempotencyKey: "key-2", Type: "weekly_digest"},
	}

	if err := queue.SendDigests(context.Background(), digests); err != nil {
		t.Fatalf("SendDigests() error = %v", err)
	}
	if aws.ToString(client.queueInput.QueueName) != "digest-queue" ||
		aws.ToString(client.queueInput.QueueOwnerAWSAccountId) != "123456789012" {
		t.Fatalf("GetQueueUrl input = %+v, want queue name and owner from ARN", client.queueInput)
	}
	if len(client.messageBody) != len(digests) {
		t.Fatalf("sent %d messages, want %d", len(client.messageBody), len(digests))
	}

	for i, body := range client.messageBody {
		var got struct {
			UserID         string `json:"user_id"`
			IdempotencyKey string `json:"idempotency_key"`
			Type           string `json:"type"`
		}
		if err := json.Unmarshal([]byte(body), &got); err != nil {
			t.Fatalf("unmarshal message %d: %v", i, err)
		}
		if got.UserID != digests[i].UserID || got.IdempotencyKey != digests[i].IdempotencyKey || got.Type != digests[i].Type {
			t.Fatalf("message %d = %+v, want digest fields %+v", i, got, digests[i])
		}
	}
}
