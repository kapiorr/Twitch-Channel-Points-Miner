package pubsub

import (
	"encoding/json"
	"hash/fnv"
	"sync"
)

const (
	// messageWorkers handle incoming messages so a slow one does not stall the socket.
	messageWorkers = 4
	// messageQueue is how many messages may wait, for each worker and in front of them.
	messageQueue = 256
)

// startWorkers handles queued messages until msgCh is closed or stop is.
// Everything about one channel goes to one worker, so that it is handled in
// the order it arrived in.
func (p *Client) startWorkers(msgCh <-chan []byte, stop <-chan struct{}) *sync.WaitGroup {
	var workers sync.WaitGroup
	queues := make([]chan []byte, messageWorkers)
	for i := range queues {
		queue := make(chan []byte, messageQueue)
		queues[i] = queue
		workers.Add(1)
		go func() {
			defer workers.Done()
			p.handleQueue(queue, stop)
		}()
	}
	workers.Add(1)
	go func() {
		defer workers.Done()
		defer func() {
			for _, queue := range queues {
				close(queue)
			}
		}()
		for {
			select {
			case <-stop:
				return
			case raw, ok := <-msgCh:
				if !ok {
					return
				}
				select {
				case queues[workerFor(raw)] <- raw:
				case <-stop:
					return
				}
			}
		}
	}()
	return &workers
}

func (p *Client) handleQueue(queue <-chan []byte, stop <-chan struct{}) {
	for {
		select {
		case <-stop:
			return
		case raw, ok := <-queue:
			if !ok {
				return
			}
			if err := p.handleMessage(raw, nil); err != nil {
				p.logger.Errorf("PubSub message error: %v", err)
			}
		}
	}
}

// workerFor picks the worker for a message by the channel it is about.
func workerFor(raw []byte) int {
	var envelope struct {
		Data struct {
			Topic   string `json:"topic"`
			Message string `json:"message"`
		} `json:"data"`
	}
	_ = json.Unmarshal(raw, &envelope)
	var payload map[string]interface{}
	_ = json.Unmarshal([]byte(envelope.Data.Message), &payload)
	hash := fnv.New32a()
	_, _ = hash.Write([]byte(channelIDFromPayload(payload, envelope.Data.Topic)))
	return int(hash.Sum32() % messageWorkers)
}
