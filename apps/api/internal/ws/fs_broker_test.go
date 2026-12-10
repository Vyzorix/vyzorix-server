package hub

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"
)

type fakeTextSender struct {
	frames chan []byte
	ok     bool
}

func newFakeTextSender(ok bool) *fakeTextSender {
	return &fakeTextSender{frames: make(chan []byte, 4), ok: ok}
}

func (f *fakeTextSender) SendText(_ string, frame []byte) bool {
	if !f.ok {
		return false
	}

	f.frames <- frame

	return true
}

func requestID(t *testing.T, frame []byte) string {
	t.Helper()

	var request struct {
		Type      string `json:"type"`
		RequestID string `json:"requestId"`
	}
	if err := json.Unmarshal(frame, &request); err != nil {
		t.Fatalf("request frame did not parse: %v", err)
	}
	if request.Type != "fs_request" {
		t.Fatalf("expected fs_request, got %q", request.Type)
	}

	return request.RequestID
}

func TestFsBrokerCorrelatesResult(t *testing.T) {
	sender := newFakeTextSender(true)
	broker := NewFsBroker(sender, time.Second)

	go func() {
		frame := <-sender.frames
		reply := `{"type":"fs_result","requestId":"` + requestID(t, frame) + `","ok":true,"result":{"path":"/"}}`
		broker.HandleResult("dev-1", []byte(reply))
	}()

	result, err := broker.Request(context.Background(), "dev-1", "list", "/", nil)
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	if string(result) != `{"path":"/"}` {
		t.Fatalf("unexpected result: %s", result)
	}
}

func TestFsBrokerOffline(t *testing.T) {
	broker := NewFsBroker(newFakeTextSender(false), time.Second)

	_, err := broker.Request(context.Background(), "dev-1", "list", "/", nil)
	if !errors.Is(err, ErrFsDeviceOffline) {
		t.Fatalf("expected ErrFsDeviceOffline, got %v", err)
	}
}

func TestFsBrokerTimesOut(t *testing.T) {
	broker := NewFsBroker(newFakeTextSender(true), 50*time.Millisecond)

	_, err := broker.Request(context.Background(), "dev-1", "list", "/", nil)
	if !errors.Is(err, ErrFsTimeout) {
		t.Fatalf("expected ErrFsTimeout, got %v", err)
	}
}

func TestFsBrokerIgnoresAnotherDevicesResult(t *testing.T) {
	sender := newFakeTextSender(true)
	broker := NewFsBroker(sender, time.Second)

	done := make(chan struct{})
	go func() {
		defer close(done)
		frame := <-sender.frames
		id := requestID(t, frame)
		foreign := `{"type":"fs_result","requestId":"` + id + `","ok":true,"result":{"path":"/foreign"}}`
		if broker.HandleResult("dev-2", []byte(foreign)) {
			t.Errorf("a result from another device must not resolve the request")
		}
		own := `{"type":"fs_result","requestId":"` + id + `","ok":true,"result":{"path":"/own"}}`
		broker.HandleResult("dev-1", []byte(own))
	}()

	result, err := broker.Request(context.Background(), "dev-1", "list", "/", nil)
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	if string(result) != `{"path":"/own"}` {
		t.Fatalf("unexpected result: %s", result)
	}
	<-done
}

func TestFsBrokerReportsDeviceError(t *testing.T) {
	sender := newFakeTextSender(true)
	broker := NewFsBroker(sender, time.Second)

	go func() {
		frame := <-sender.frames
		reply := `{"type":"fs_result","requestId":"` + requestID(t, frame) + `","ok":false,"error":"cannot open /nope"}`
		broker.HandleResult("dev-1", []byte(reply))
	}()

	_, err := broker.Request(context.Background(), "dev-1", "list", "/nope", nil)
	if err == nil || err.Error() != "cannot open /nope" {
		t.Fatalf("expected the device error, got %v", err)
	}
}
