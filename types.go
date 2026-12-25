package main

import "time"

const (
	MqttBroker  = "tcp://broker.hivemq.com:1883"
	TopicPrefix = "conveyortesst"
	TopicData   = TopicPrefix + "/data"
	TopicCtrl   = TopicPrefix + "/control"
	TopicStatus = TopicPrefix + "/status"
	TopicSerial = TopicPrefix + "/serial"
)

type ConveyorData struct {
	Masuk  uint64  `json:"masuk"`
	Normal uint64  `json:"normal"`
	Reject uint64  `json:"reject"`
	Tinggi float64 `json:"tinggi"`
	Ldr    int     `json:"ldr"`
	Hasil  string  `json:"hasil"`
}

type ConveyorStatus struct {
	State         string `json:"state"`
	MqttConnected bool   `json:"mqtt_connected"`
}

type ControlCommand struct {
	Cmd   string `json:"cmd"`
	State string `json:"state"`
}

type SerialLog struct {
	Time    time.Time `json:"time"`
	Message string    `json:"message"`
}
