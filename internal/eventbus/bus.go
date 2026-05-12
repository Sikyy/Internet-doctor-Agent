package eventbus

import (
	"sync"
	"time"
)

type Bus struct {
	mu       sync.RWMutex
	handlers map[string][]Handler
}

func New() *Bus {
	return &Bus{handlers: make(map[string][]Handler)}
}

func (b *Bus) Subscribe(eventType string, h Handler) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.handlers[eventType] = append(b.handlers[eventType], h)
}

func (b *Bus) Publish(e Event) {
	if e.Timestamp.IsZero() {
		e.Timestamp = time.Now()
	}
	b.mu.RLock()
	handlers := make([]Handler, len(b.handlers[e.Type]))
	copy(handlers, b.handlers[e.Type])

	wildcards := make([]Handler, len(b.handlers["*"]))
	copy(wildcards, b.handlers["*"])
	b.mu.RUnlock()

	for _, h := range handlers {
		go h(e)
	}
	for _, h := range wildcards {
		go h(e)
	}
}
