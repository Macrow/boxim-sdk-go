# BoxIM Go SDK

Go SDK for BoxIM, providing easy integration for bot development.

## Installation

```bash
go get github.com/macrow/boxim-sdk-go
```

## Usage

```go
package main

import (
    "log"
    "time"

    "github.com/macrow/boxim-sdk-go/config"
    "github.com/macrow/boxim-sdk-go/provider"
    "github.com/macrow/boxim-sdk-go/model"
)

func main() {
    cfg := config.NewDefaultConfig()
    cfg.PlatformURL = "http://your-boxim-server.com"
    cfg.Username = "your-bot-username"
    cfg.Password = "your-bot-password"

    p := provider.NewProvider(cfg)

    // Register message handler
    p.OnMessage(func(msg *model.Message) {
        log.Printf("Received message: %s from %s", msg.Content, msg.SenderName)
        
        // Echo back
        if msg.Type == model.MessageTypeText {
            if msg.GroupID > 0 {
                p.SendGroupMessage(msg.GroupID, "Echo: "+msg.Content)
            } else {
                p.SendPrivateMessage(msg.SenderID, "Echo: "+msg.Content)
            }
        }
    })

    // Start connection
    if err := p.Start(); err != nil {
        log.Fatalf("Failed to start provider: %v", err)
    }
    defer p.Stop()
    
    // Use Tools
    // group, err := p.Tools.CreateGroup("New Group", "Notice", []int64{123})
    
    // Use Collaboration
    // result, err := p.Collaborate("Problem description", 1, 2, "Customer", "Original Msg", "Channel", "ChatID")

    // Keep running
    select {}
}
```
