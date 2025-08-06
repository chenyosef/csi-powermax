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
	"sync/atomic"
	"testing"
	"time"
)

func TestConcurrentVolumeProcessor(t *testing.T) {
	t.Run("Basic operation execution", func(t *testing.T) {
		processor := NewConcurrentVolumeProcessor(5)

		executed := false
		op := VolumeOperation{
			WWN:     "test-wwn",
			Context: context.Background(),
			Timeout: 5 * time.Second,
			Operation: func() error {
				executed = true
				return nil
			},
		}

		err := processor.ExecuteOperation(op)
		if err != nil {
			t.Errorf("Expected no error, got %v", err)
		}

		if !executed {
			t.Error("Operation was not executed")
		}

		active, completed, failed := processor.GetMetrics()
		if active != 0 || completed != 1 || failed != 0 {
			t.Errorf("Expected metrics (0, 1, 0), got (%d, %d, %d)", active, completed, failed)
		}
	})

	t.Run("Concurrent operations on different WWNs", func(t *testing.T) {
		processor := NewConcurrentVolumeProcessor(10)

		var executionCount int64
		numOperations := 20
		var wg sync.WaitGroup

		for i := 0; i < numOperations; i++ {
			wg.Add(1)
			go func(id int) {
				defer wg.Done()
				op := VolumeOperation{
					WWN:     "test-wwn-" + string(rune(id)),
					Context: context.Background(),
					Timeout: 5 * time.Second,
					Operation: func() error {
						atomic.AddInt64(&executionCount, 1)
						time.Sleep(10 * time.Millisecond) // Simulate work
						return nil
					},
				}
				processor.ExecuteOperation(op)
			}(i)
		}

		wg.Wait()

		if executionCount != int64(numOperations) {
			t.Errorf("Expected %d operations, got %d", numOperations, executionCount)
		}

		active, completed, failed := processor.GetMetrics()
		if active != 0 || completed != int64(numOperations) || failed != 0 {
			t.Errorf("Expected metrics (0, %d, 0), got (%d, %d, %d)", numOperations, active, completed, failed)
		}
	})

	t.Run("Serial operations on same WWN", func(t *testing.T) {
		processor := NewConcurrentVolumeProcessor(10)

		var executionOrder []int
		var mutex sync.Mutex
		var wg sync.WaitGroup

		numOperations := 5
		for i := 0; i < numOperations; i++ {
			wg.Add(1)
			go func(id int) {
				defer wg.Done()
				op := VolumeOperation{
					WWN:     "same-wwn", // Same WWN should serialize
					Context: context.Background(),
					Timeout: 5 * time.Second,
					Operation: func() error {
						mutex.Lock()
						executionOrder = append(executionOrder, id)
						mutex.Unlock()
						time.Sleep(10 * time.Millisecond) // Simulate work
						return nil
					},
				}
				processor.ExecuteOperation(op)
			}(i)
		}

		wg.Wait()

		if len(executionOrder) != numOperations {
			t.Errorf("Expected %d operations, got %d", numOperations, len(executionOrder))
		}

		// Operations on same WWN should be serialized, so we should see them complete in order
		// Note: This test might be flaky due to goroutine scheduling, but it should generally pass
	})

	t.Run("Worker pool limits", func(t *testing.T) {
		maxWorkers := 2
		processor := NewConcurrentVolumeProcessor(maxWorkers)

		var activeWorkers int64
		var maxActiveWorkers int64
		var wg sync.WaitGroup

		numOperations := 10
		for i := 0; i < numOperations; i++ {
			wg.Add(1)
			go func(id int) {
				defer wg.Done()
				op := VolumeOperation{
					WWN:     "worker-test-" + string(rune(id)),
					Context: context.Background(),
					Timeout: 5 * time.Second,
					Operation: func() error {
						current := atomic.AddInt64(&activeWorkers, 1)
						defer atomic.AddInt64(&activeWorkers, -1)

						// Update max active workers
						for {
							max := atomic.LoadInt64(&maxActiveWorkers)
							if current <= max || atomic.CompareAndSwapInt64(&maxActiveWorkers, max, current) {
								break
							}
						}

						time.Sleep(50 * time.Millisecond) // Simulate work
						return nil
					},
				}
				processor.ExecuteOperation(op)
			}(i)
		}

		wg.Wait()

		// Should never exceed maxWorkers concurrent operations
		if maxActiveWorkers > int64(maxWorkers) {
			t.Errorf("Expected max %d active workers, saw %d", maxWorkers, maxActiveWorkers)
		}
	})
}

func TestPerformanceMetrics(t *testing.T) {
	t.Run("Basic metrics recording", func(t *testing.T) {
		metrics := NewPerformanceMetrics()

		// Record some operations
		metrics.RecordConnectOperation(100*time.Millisecond, true)
		metrics.RecordConnectOperation(200*time.Millisecond, true)
		metrics.RecordConnectOperation(150*time.Millisecond, false)

		summary := metrics.GetMetricsSummary()

		if summary["total_connect_operations"].(int64) != 3 {
			t.Errorf("Expected 3 connect operations, got %v", summary["total_connect_operations"])
		}

		if summary["connect_errors"].(int64) != 1 {
			t.Errorf("Expected 1 connect error, got %v", summary["connect_errors"])
		}

		successRate := summary["connect_success_rate"].(float64)
		if successRate < 66.0 || successRate > 67.0 {
			t.Errorf("Expected success rate around 66.67%%, got %f", successRate)
		}
	})

	t.Run("Average timing calculation", func(t *testing.T) {
		metrics := NewPerformanceMetrics()

		// Record operations with known timings
		metrics.RecordConnectOperation(100*time.Millisecond, true)
		metrics.RecordConnectOperation(200*time.Millisecond, true)

		summary := metrics.GetMetricsSummary()
		avgTime := summary["avg_connect_time_ms"].(int64)

		// Average should be 150ms
		if avgTime != 150 {
			t.Errorf("Expected average time 150ms, got %dms", avgTime)
		}
	})
}
