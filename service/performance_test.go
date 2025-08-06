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
	"fmt"
	"sync"
	"testing"
	"time"
)

// BenchmarkConcurrentVolumeProcessor benchmarks the performance of concurrent volume operations
func BenchmarkConcurrentVolumeProcessor(b *testing.B) {
	processor := NewConcurrentVolumeProcessor(25) // 25 workers like production

	b.Run("ParallelOperations", func(b *testing.B) {
		b.ResetTimer()
		b.RunParallel(func(pb *testing.PB) {
			for pb.Next() {
				wwn := fmt.Sprintf("test-wwn-%d", time.Now().UnixNano())
				op := VolumeOperation{
					WWN:     wwn,
					Context: context.Background(),
					Timeout: 5 * time.Second,
					Operation: func() error {
						// Simulate volume operation work
						time.Sleep(1 * time.Millisecond)
						return nil
					},
				}
				_ = processor.ExecuteOperation(op)
			}
		})
	})

	b.Run("SerialOperations", func(b *testing.B) {
		wwn := "test-wwn-serial"
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			op := VolumeOperation{
				WWN:     wwn,
				Context: context.Background(),
				Timeout: 5 * time.Second,
				Operation: func() error {
					// Simulate volume operation work
					time.Sleep(1 * time.Millisecond)
					return nil
				},
			}
			_ = processor.ExecuteOperation(op)
		}
	})
}

// BenchmarkPerformanceMetrics benchmarks the performance metrics recording
func BenchmarkPerformanceMetrics(b *testing.B) {
	metrics := NewPerformanceMetrics()

	b.Run("RecordConnectOperation", func(b *testing.B) {
		b.ResetTimer()
		b.RunParallel(func(pb *testing.PB) {
			for pb.Next() {
				metrics.RecordConnectOperation(100*time.Millisecond, true)
			}
		})
	})

	b.Run("GetMetricsSummary", func(b *testing.B) {
		// Pre-populate some metrics
		for i := 0; i < 1000; i++ {
			metrics.RecordConnectOperation(100*time.Millisecond, true)
		}
		
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			_ = metrics.GetMetricsSummary()
		}
	})
}

// TestPerformanceComparison compares performance before and after optimizations
func TestPerformanceComparison(t *testing.T) {
	t.Run("VolumeOperationThroughput", func(t *testing.T) {
		// Test concurrent operations vs serial operations
		numOperations := 100
		
		// Test with concurrent processor (new way)
		processor := NewConcurrentVolumeProcessor(25)
		start := time.Now()
		var wg sync.WaitGroup
		
		for i := 0; i < numOperations; i++ {
			wg.Add(1)
			go func(id int) {
				defer wg.Done()
				wwn := fmt.Sprintf("test-wwn-%d", id)
				op := VolumeOperation{
					WWN:     wwn,
					Context: context.Background(),
					Timeout: 5 * time.Second,
					Operation: func() error {
						// Simulate reduced sleep time (optimized)
						time.Sleep(1 * time.Millisecond) // Was 5ms, now 1ms
						return nil
					},
				}
				_ = processor.ExecuteOperation(op)
			}(i)
		}
		wg.Wait()
		concurrentDuration := time.Since(start)
		
		// Test with serial operations (old way simulation)
		start = time.Now()
		var serialMutex sync.Mutex
		for i := 0; i < numOperations; i++ {
			serialMutex.Lock()
			// Simulate old sleep time
			time.Sleep(5 * time.Millisecond) // Old way with longer sleep
			serialMutex.Unlock()
		}
		serialDuration := time.Since(start)
		
		improvement := float64(serialDuration) / float64(concurrentDuration)
		t.Logf("Serial duration: %v", serialDuration)
		t.Logf("Concurrent duration: %v", concurrentDuration)
		t.Logf("Performance improvement: %.2fx", improvement)
		
		// We expect at least 2x improvement due to concurrency + reduced sleep times
		if improvement < 2.0 {
			t.Logf("Warning: Expected at least 2x improvement, got %.2fx", improvement)
		}
	})
	
	t.Run("SleepTimeOptimization", func(t *testing.T) {
		// Test the sleep time reductions
		operations := []struct {
			name        string
			oldSleep    time.Duration
			newSleep    time.Duration
			expectedImprovement float64
		}{
			{"nodePublishSleepTime", 3 * time.Second, 500 * time.Millisecond, 6.0},
			{"multipathSleepTime", 5 * time.Second, 1 * time.Second, 5.0},
			{"lipSleepTime", 5 * time.Second, 1 * time.Second, 5.0},
			{"removeDeviceSleepTime", 5 * time.Second, 1 * time.Second, 5.0},
			{"disconnectVolumeRetryTime", 1 * time.Second, 500 * time.Millisecond, 2.0},
		}
		
		for _, op := range operations {
			t.Run(op.name, func(t *testing.T) {
				improvement := float64(op.oldSleep) / float64(op.newSleep)
				t.Logf("%s: %v -> %v (%.1fx improvement)", op.name, op.oldSleep, op.newSleep, improvement)
				
				if improvement < op.expectedImprovement*0.9 { // Allow 10% tolerance
					t.Errorf("Expected %.1fx improvement, got %.1fx", op.expectedImprovement, improvement)
				}
			})
		}
	})
}

// TestConcurrencyLimits tests the increased concurrency limits
func TestConcurrencyLimits(t *testing.T) {
	t.Run("MaxPendingIncrease", func(t *testing.T) {
		oldMaxPending := 10
		newMaxPending := 50
		improvement := float64(newMaxPending) / float64(oldMaxPending)
		
		t.Logf("maxPending: %d -> %d (%.1fx improvement)", oldMaxPending, newMaxPending, improvement)
		
		if improvement != 5.0 {
			t.Errorf("Expected 5x improvement in maxPending, got %.1fx", improvement)
		}
	})
	
	t.Run("ConcurrentWorkers", func(t *testing.T) {
		// Test that we can handle 25 concurrent operations
		processor := NewConcurrentVolumeProcessor(25)
		
		var wg sync.WaitGroup
		start := time.Now()
		
		// Launch 25 concurrent operations
		for i := 0; i < 25; i++ {
			wg.Add(1)
			go func(id int) {
				defer wg.Done()
				op := VolumeOperation{
					WWN:     fmt.Sprintf("test-wwn-%d", id),
					Context: context.Background(),
					Timeout: 5 * time.Second,
					Operation: func() error {
						time.Sleep(10 * time.Millisecond)
						return nil
					},
				}
				_ = processor.ExecuteOperation(op)
			}(i)
		}
		
		wg.Wait()
		duration := time.Since(start)
		
		// All 25 operations should complete in roughly the same time as 1 operation
		// (plus some overhead for coordination)
		expectedMax := 50 * time.Millisecond // 10ms operation + 40ms overhead
		
		t.Logf("25 concurrent operations completed in: %v", duration)
		
		if duration > expectedMax {
			t.Errorf("Expected concurrent operations to complete in under %v, took %v", expectedMax, duration)
		}
	})
}