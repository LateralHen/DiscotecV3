package main

import (
	"bytes"
	"encoding/json"
	"log"
	"net/http"
	"time"
)

type NotifyPayload struct {
	Event    string `json:"event"`
	DumpDate string `json:"dump_date"`
	Message  string `json:"message"`
}

type Notifier struct {
	serverURL string
	client    *http.Client
}

func NewNotifier(serverURL string) *Notifier {
	return &Notifier{
		serverURL: serverURL,
		client:    &http.Client{Timeout: 5 * time.Second},
	}
}

func (n *Notifier) Notify(event, dumpDate, message string) {
	payload := NotifyPayload{Event: event, DumpDate: dumpDate, Message: message}
	body, _ := json.Marshal(payload)
	resp, err := n.client.Post(n.serverURL+"/internal/discogs-updated", "application/json", bytes.NewReader(body))
	if err != nil {
		log.Printf("[notifier] %v", err)
		return
	}
	resp.Body.Close()
	if resp.StatusCode >= 400 {
		log.Printf("[notifier] status %d", resp.StatusCode)
	}
}
