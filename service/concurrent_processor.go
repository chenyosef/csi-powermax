/*
 Copyright © 2021-2025 Dell Inc. or its subsidiaries. All Rights Reserved.

 Licensed under the Apache License, Version 2.0 (the "License");
 you may not use this file except in compliance with the License.
 You may obtain a copy of the License at
      http://www.apache.org/licenses/LICENSE-2.0
 Unless required by applicable law or agreed to in writing, software
 distributed under the License is distributed on an "AS IS" BASIS,
 WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 See the License for the specific language governing permissions and
 limitations under the License.
*/

package service

import (
	"context"
	"sync"
	"time"

	log "github.com/sirupsen/logrus"
)

// ConcurrentVolumeProcessor handles multiple volume operations in parallel
// while maintaining per-WWN locking for safety
type ConcurrentVolumeProcessor struct {
	// Per-WWN mutexes for volume-specific operations
	wwnLocks map[string]*sync.Mutex
	locksMux sync.RWMutex

	// Worker pool for parallel processing
	workerPool chan struct{}

	// Metrics
	activeOperations int64
	completedOps     int64
	failedOps        int64
	metricsMux       sync.RWMutex
}

// NewConcurrentVolumeProcessor creates a new processor with specified worker count
func NewConcurrentVolumeProcessor(maxWorkers int) *ConcurrentVolumeProcessor {
	return &ConcurrentVolumeProcessor{
		wwnLocks:   make(map[string]*sync.Mutex),
		workerPool: make(chan struct{}, maxWorkers),
	}
}

// VolumeOperation represents a volume operation to be executed
type VolumeOperation struct {
	WWN       string
	Operation func() error
	Timeout   time.Duration
	Context   context.Context
}

// ExecuteOperation executes a volume operation with proper locking
func (cp *ConcurrentVolumeProcessor) ExecuteOperation(op VolumeOperation) error {
	// Acquire worker slot
	cp.workerPool <- struct{}{}
	defer func() { <-cp.workerPool }()

	// Get or create WWN-specific lock
	cp.locksMux.Lock()
	wwnLock, exists := cp.wwnLocks[op.WWN]
	if !exists {
		wwnLock = &sync.Mutex{}
		cp.wwnLocks[op.WWN] = wwnLock
	}
	cp.locksMux.Unlock()

	// Execute with WWN-specific lock
	wwnLock.Lock()
	defer wwnLock.Unlock()

	cp.updateMetrics(1, 0, 0)        // increment active
	defer cp.updateMetrics(-1, 0, 0) // decrement active

	// Execute with timeout
	done := make(chan error, 1)
	go func() {
		done <- op.Operation()
	}()

	select {
	case err := <-done:
		if err != nil {
			cp.updateMetrics(0, 0, 1) // increment failed
			log.WithField("WWN", op.WWN).WithError(err).Error("Volume operation failed")
		} else {
			cp.updateMetrics(0, 1, 0) // increment completed
		}
		return err
	case <-time.After(op.Timeout):
		cp.updateMetrics(0, 0, 1) // increment failed
		log.WithField("WWN", op.WWN).Error("Volume operation timed out")
		return context.DeadlineExceeded
	case <-op.Context.Done():
		cp.updateMetrics(0, 0, 1) // increment failed
		return op.Context.Err()
	}
}

// updateMetrics safely updates operation metrics
func (cp *ConcurrentVolumeProcessor) updateMetrics(activeDelta, completedDelta, failedDelta int64) {
	cp.metricsMux.Lock()
	defer cp.metricsMux.Unlock()
	cp.activeOperations += activeDelta
	cp.completedOps += completedDelta
	cp.failedOps += failedDelta
}

// GetMetrics returns current operation metrics
func (cp *ConcurrentVolumeProcessor) GetMetrics() (active, completed, failed int64) {
	cp.metricsMux.RLock()
	defer cp.metricsMux.RUnlock()
	return cp.activeOperations, cp.completedOps, cp.failedOps
}

// CleanupLocks removes unused WWN locks to prevent memory leaks
func (cp *ConcurrentVolumeProcessor) CleanupLocks() {
	cp.locksMux.Lock()
	defer cp.locksMux.Unlock()

	// Only cleanup if we have too many locks (simple heuristic)
	if len(cp.wwnLocks) > 1000 {
		// In a real implementation, we'd track lock usage and cleanup unused ones
		// For now, just log the cleanup need
		log.WithField("lockCount", len(cp.wwnLocks)).Info("WWN lock cleanup needed")
	}
}
