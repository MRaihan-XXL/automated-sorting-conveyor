package main

import (
	"encoding/json"
	"fmt"
	"sync"
	"time"
)

type Hub struct {
	mu         sync.RWMutex
	data       ConveyorData
	status     ConveyorStatus
	serialLogs []SerialLog
	clients    map[chan string]bool
}

func NewHub() *Hub {
	return &Hub{
		data:    ConveyorData{Hasil: "-"},
		status:  ConveyorStatus{State: "off", MqttConnected: false},
		clients: make(map[chan string]bool),
	}
}

func (h *Hub) AddSerialLog(message string) {
	entry := SerialLog{Time: time.Now(), Message: message}
	h.mu.Lock()
	h.serialLogs = append(h.serialLogs, entry)
	if len(h.serialLogs) > 100 {
		h.serialLogs = h.serialLogs[len(h.serialLogs)-100:]
	}
	h.mu.Unlock()
	h.Broadcast("serial", entry)
}

func (h *Hub) Broadcast(eventType string, payload interface{}) {
	bytes, err := json.Marshal(payload)
	if err != nil {
		return
	}
	msg := fmt.Sprintf("event: %s\ndata: %s\n\n", eventType, string(bytes))
	h.mu.RLock()
	defer h.mu.RUnlock()
	for ch := range h.clients {
		select {
		case ch <- msg:
		default:
		}
	}
}
