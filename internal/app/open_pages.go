package app

import (
	"strconv"
	"sync"
	"time"
)

const openPageQueueSize = 100

// openPages passes content changes on to all the pages that are open in the browser(s)
type openPages struct {
	mutex   sync.Mutex
	version int64
	queues  map[chan watchReloadData]struct{}
}

func newOpenPages() *openPages {
	return &openPages{
		// not 0, so that a page opened before the server was restarted has a different version
		version: time.Now().UnixNano(),
		queues:  make(map[chan watchReloadData]struct{}),
	}
}

func (p *openPages) currentVersion() string {
	p.mutex.Lock()
	defer p.mutex.Unlock()
	return strconv.FormatInt(p.version, 36)
}

func (p *openPages) notify(data watchReloadData) {
	p.mutex.Lock()
	defer p.mutex.Unlock()
	p.version++
	for queue := range p.queues {
		select {
		case queue <- data:
		default:
			// a page that doesn't keep up must not block the others:
			// it's going to be reloaded once it reconnects
			delete(p.queues, queue)
			close(queue)
		}
	}
}

// add starts with a reload if anything has changed since the page was served:
// it can't be notified while it's still loading, or while the server is down.
func (p *openPages) add(servedVersion string) chan watchReloadData {
	p.mutex.Lock()
	defer p.mutex.Unlock()
	queue := make(chan watchReloadData, openPageQueueSize)
	if servedVersion != "" && servedVersion != strconv.FormatInt(p.version, 36) {
		queue <- watchReloadData{Op: dirWatchOpUpdate, Reload: true}
	}
	p.queues[queue] = struct{}{}
	return queue
}

func (p *openPages) remove(queue chan watchReloadData) {
	p.mutex.Lock()
	defer p.mutex.Unlock()
	delete(p.queues, queue)
}
