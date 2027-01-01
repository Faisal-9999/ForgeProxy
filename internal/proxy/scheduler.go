package proxy

import (
	"forgeproxy/internal/backend"
	"sync"
)

func schedule(backends []backend.Backend, poolMutex *sync.Mutex, index *int) *string {

	if len(backends) == 0 {
		return nil
	}

	defer poolMutex.Unlock()
	
	poolMutex.Lock()

	var backendAddr *string = nil

	startingIndex := *index
	finalIndex := *index + len(backends)
	
	for {
		if startingIndex > finalIndex {
			*index = startingIndex
			break
		}

		if backends[startingIndex % len(backends)].Healthy {
			backendAddr = &backends[startingIndex % len(backends)].Address
			*index = startingIndex + 1
			break
		}

		startingIndex++
	}

	return backendAddr
}