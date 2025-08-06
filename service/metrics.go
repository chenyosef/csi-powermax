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

// PerformanceMetrics tracks various performance metrics for the driver
type PerformanceMetrics struct {
	// Volume operation metrics
	totalConnectOperations    int64
	totalDisconnectOperations int64
	totalPublishOperations    int64
	totalUnpublishOperations  int64

	// Timing metrics
	avgConnectTime    time.Duration
	avgDisconnectTime time.Duration
	avgPublishTime    time.Duration
	avgUnpublishTime  time.Duration

	// Error metrics
	connectErrors    int64
	disconnectErrors int64
	publishErrors    int64
	unpublishErrors  int64

	// Queue metrics
	maxQueueDepth    int64
	currentQueueSize int64

	mutex sync.RWMutex

	// Start time for calculating overall metrics
	startTime time.Time
}

// NewPerformanceMetrics creates a new metrics instance
func NewPerformanceMetrics() *PerformanceMetrics {
	return &PerformanceMetrics{
		startTime: time.Now(),
	}
}

// RecordConnectOperation records metrics for a connect operation
func (pm *PerformanceMetrics) RecordConnectOperation(duration time.Duration, success bool) {
	pm.mutex.Lock()
	defer pm.mutex.Unlock()

	pm.totalConnectOperations++
	if success {
		pm.updateAverage(&pm.avgConnectTime, duration, pm.totalConnectOperations)
	} else {
		pm.connectErrors++
	}
}

// RecordDisconnectOperation records metrics for a disconnect operation
func (pm *PerformanceMetrics) RecordDisconnectOperation(duration time.Duration, success bool) {
	pm.mutex.Lock()
	defer pm.mutex.Unlock()

	pm.totalDisconnectOperations++
	if success {
		pm.updateAverage(&pm.avgDisconnectTime, duration, pm.totalDisconnectOperations)
	} else {
		pm.disconnectErrors++
	}
}

// RecordPublishOperation records metrics for a publish operation
func (pm *PerformanceMetrics) RecordPublishOperation(duration time.Duration, success bool) {
	pm.mutex.Lock()
	defer pm.mutex.Unlock()

	pm.totalPublishOperations++
	if success {
		pm.updateAverage(&pm.avgPublishTime, duration, pm.totalPublishOperations)
	} else {
		pm.publishErrors++
	}
}

// RecordUnpublishOperation records metrics for an unpublish operation
func (pm *PerformanceMetrics) RecordUnpublishOperation(duration time.Duration, success bool) {
	pm.mutex.Lock()
	defer pm.mutex.Unlock()

	pm.totalUnpublishOperations++
	if success {
		pm.updateAverage(&pm.avgUnpublishTime, duration, pm.totalUnpublishOperations)
	} else {
		pm.unpublishErrors++
	}
}

// UpdateQueueMetrics updates queue-related metrics
func (pm *PerformanceMetrics) UpdateQueueMetrics(currentSize, maxSize int64) {
	pm.mutex.Lock()
	defer pm.mutex.Unlock()

	pm.currentQueueSize = currentSize
	if maxSize > pm.maxQueueDepth {
		pm.maxQueueDepth = maxSize
	}
}

// updateAverage calculates running average for timing metrics
func (pm *PerformanceMetrics) updateAverage(currentAvg *time.Duration, newValue time.Duration, count int64) {
	if count == 1 {
		*currentAvg = newValue
	} else {
		// Running average calculation
		*currentAvg = time.Duration(int64(*currentAvg)*(count-1)/count + int64(newValue)/count)
	}
}

// GetMetricsSummary returns a summary of all metrics
func (pm *PerformanceMetrics) GetMetricsSummary() map[string]interface{} {
	pm.mutex.RLock()
	defer pm.mutex.RUnlock()

	uptimeSeconds := time.Since(pm.startTime).Seconds()

	return map[string]interface{}{
		"uptime_seconds":              uptimeSeconds,
		"total_connect_operations":    pm.totalConnectOperations,
		"total_disconnect_operations": pm.totalDisconnectOperations,
		"total_publish_operations":    pm.totalPublishOperations,
		"total_unpublish_operations":  pm.totalUnpublishOperations,
		"avg_connect_time_ms":         pm.avgConnectTime.Milliseconds(),
		"avg_disconnect_time_ms":      pm.avgDisconnectTime.Milliseconds(),
		"avg_publish_time_ms":         pm.avgPublishTime.Milliseconds(),
		"avg_unpublish_time_ms":       pm.avgUnpublishTime.Milliseconds(),
		"connect_errors":              pm.connectErrors,
		"disconnect_errors":           pm.disconnectErrors,
		"publish_errors":              pm.publishErrors,
		"unpublish_errors":            pm.unpublishErrors,
		"max_queue_depth":             pm.maxQueueDepth,
		"current_queue_size":          pm.currentQueueSize,
		"connect_success_rate":        pm.calculateSuccessRate(pm.totalConnectOperations, pm.connectErrors),
		"disconnect_success_rate":     pm.calculateSuccessRate(pm.totalDisconnectOperations, pm.disconnectErrors),
		"publish_success_rate":        pm.calculateSuccessRate(pm.totalPublishOperations, pm.publishErrors),
		"unpublish_success_rate":      pm.calculateSuccessRate(pm.totalUnpublishOperations, pm.unpublishErrors),
		"total_operations_per_second": float64(pm.totalConnectOperations+pm.totalDisconnectOperations+pm.totalPublishOperations+pm.totalUnpublishOperations) / uptimeSeconds,
	}
}

// calculateSuccessRate calculates the success rate for operations
func (pm *PerformanceMetrics) calculateSuccessRate(total, errors int64) float64 {
	if total == 0 {
		return 0.0
	}
	return float64(total-errors) / float64(total) * 100.0
}

// LogMetricsPeriodically logs metrics at regular intervals
func (pm *PerformanceMetrics) LogMetricsPeriodically(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			metrics := pm.GetMetricsSummary()
			log.WithFields(log.Fields{
				"total_operations":     metrics["total_connect_operations"].(int64) + metrics["total_disconnect_operations"].(int64) + metrics["total_publish_operations"].(int64) + metrics["total_unpublish_operations"].(int64),
				"avg_connect_time_ms":  metrics["avg_connect_time_ms"],
				"connect_success_rate": metrics["connect_success_rate"],
				"ops_per_second":       metrics["total_operations_per_second"],
				"current_queue_size":   metrics["current_queue_size"],
			}).Info("PowerMax CSI Driver Performance Metrics")
		}
	}
}
