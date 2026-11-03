package main

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/coder/websocket"
)

func main() {
	sessionID := "test-session-123"

	// 1. Connect Operator
	opURL := fmt.Sprintf("ws://127.0.0.1:8081/relay?session_id=%s&role=operator", sessionID)
	opConn, _, err := websocket.Dial(context.Background(), opURL, nil)
	if err != nil {
		log.Fatalf("Operator dial failed: %v", err)
	}
	fmt.Println("✅ Operator connected to Relay")

	// 2. Connect Target
	tgURL := fmt.Sprintf("ws://127.0.0.1:8081/relay?session_id=%s&role=target", sessionID)
	tgConn, _, err := websocket.Dial(context.Background(), tgURL, nil)
	if err != nil {
		log.Fatalf("Target dial failed: %v", err)
	}
	fmt.Println("✅ Target connected to Relay")

	// 3. Operator sends a binary "screen frame" (dummy data)
	payload := []byte{0x01, 0x02, 0x03, 0x04, 0x05}
	err = opConn.Write(context.Background(), websocket.MessageBinary, payload)
	if err != nil {
		log.Fatalf("Operator write failed: %v", err)
	}
	fmt.Println("📤 Operator sent binary frame:", payload)

	// 4. Target reads the frame
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	msgType, data, err := tgConn.Read(ctx)
	if err != nil {
		log.Fatalf("Target read failed: %v", err)
	}

	if msgType == websocket.MessageBinary {
		fmt.Printf("📥 Target received binary frame: %v\n", data)
	} else {
		fmt.Printf("📥 Target received unexpected type: %v\n", msgType)
	}

	opConn.Close(websocket.StatusNormalClosure, "")
	tgConn.Close(websocket.StatusNormalClosure, "")
}
