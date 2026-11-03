package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"time"

	"github.com/coder/websocket"
	"github.com/remotex/remotex/backend/internal/signaling"
)

func main() {
	// 1. Connect as the "Target" device
	targetDeviceID := "RX-139627"

	// PASTE YOUR JWT TOKEN HERE
	token := "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJlbWFpbCI6InRlc3RAZXhhbXBsZS5jb20iLCJ0eXAiOiJhY2Nlc3MiLCJpc3MiOiJyZW1vdGV4Iiwic3ViIjoiZTNmODgwOTAtOTBhZi00MzE3LWIxZjMtNmMzMDllNDU3YzJhIiwiYXVkIjpbInJlbW90ZXgtY2xpZW50cyJdLCJleHAiOjE3OTM2OTAyNzAsIm5iZiI6MTc5MzY4OTM3MCwiaWF0IjoxNzkzNjg5MzcwfQ.M4EKjr12k-205uiYd9tmyKzha1W5ed4_zPjFhN2O8X0"
	if len(token) < 10 {
		log.Fatal("Please paste a valid JWT token in the code")
	}

	targetURL := fmt.Sprintf("ws://127.0.0.1:8080/api/v1/signal?token=%s&device_id=%s", token, targetDeviceID)
	conn, _, err := websocket.Dial(context.Background(), targetURL, nil)
	if err != nil {
		log.Fatalf("Target connection failed: %v", err)
	}
	fmt.Println("Target Device Connected:", targetDeviceID)

	// 2. Read the welcome message
	_, data, _ := conn.Read(context.Background())
	fmt.Println("Received:", string(data))

	// 3. Simulate an Operator sending a session request to the Target
	fmt.Println("Sending session.request to self via Hub...")
	reqPayload := signaling.SessionRequestPayload{
		SessionID:      "test-session-123",
		TargetDeviceID: targetDeviceID,
		OperatorID:     "user-123",
		OperatorName:   "Test Operator",
	}
	env := signaling.NewEnvelope("session.request", reqPayload)
	envBytes, _ := json.Marshal(env)

	err = conn.Write(context.Background(), websocket.MessageText, envBytes)
	if err != nil {
		log.Fatalf("Write failed: %v", err)
	}

	// 4. Read the forwarded message
	_, data, _ = conn.Read(context.Background())
	fmt.Println("Received forwarded request:", string(data))

	// 5. Send approve
	approveEnv := signaling.NewEnvelope("session.approve", signaling.SessionApprovePayload{SessionID: "test-session-123"})
	approveBytes, _ := json.Marshal(approveEnv)
	conn.Write(context.Background(), websocket.MessageText, approveBytes)

	// 6. Read the ack
	_, data, _ = conn.Read(context.Background())
	fmt.Println("Received approval ACK:", string(data))

	time.Sleep(1 * time.Second)
	conn.Close(websocket.StatusNormalClosure, "Test done")
}
