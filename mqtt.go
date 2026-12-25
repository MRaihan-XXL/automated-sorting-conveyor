package main

import (
	"encoding/json"
	"fmt"
	"log"
	"time"

	mqtt "github.com/eclipse/paho.mqtt.golang"
)

func setupMQTT(hub *Hub, database *Database) mqtt.Client {
	opts := mqtt.NewClientOptions().
		AddBroker(MqttBroker).
		SetClientID(fmt.Sprintf("fiber-dashboard-%d", time.Now().UnixNano())).
		SetAutoReconnect(true).
		SetOnConnectHandler(func(client mqtt.Client) {
			log.Println("Terhubung ke MQTT Broker:", MqttBroker)
			client.Subscribe(TopicData, 0, func(_ mqtt.Client, message mqtt.Message) {
				var data ConveyorData
				if json.Unmarshal(message.Payload(), &data) != nil {
					return
				}
				hub.mu.Lock()
				hub.data = data
				hub.mu.Unlock()
				hub.Broadcast("data", data)
				if sessionID, active := database.ActiveConveyorSessionID(); active {
					if err := database.InsertReading(sessionID, data); err != nil {
						log.Printf("Gagal menyimpan data sesi: %v", err)
					}
				}
			})
			client.Subscribe(TopicStatus, 0, func(_ mqtt.Client, message mqtt.Message) {
				var status ConveyorStatus
				if json.Unmarshal(message.Payload(), &status) != nil {
					return
				}
				hub.mu.Lock()
				hub.status = status
				hub.mu.Unlock()
				hub.Broadcast("status", status)
			})
			client.Subscribe(TopicSerial, 0, func(_ mqtt.Client, message mqtt.Message) {
				hub.AddSerialLog(string(message.Payload()))
			})
		})

	client := mqtt.NewClient(opts)
	if token := client.Connect(); token.Wait() && token.Error() != nil {
		log.Fatalf("Gagal konek MQTT: %v", token.Error())
	}
	return client
}
