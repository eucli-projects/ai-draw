package main

import (
	"context"
	"crypto/rand"
	"fmt"
	"sort"
	"sync"
)

type taskRegistry struct {
	mu      sync.Mutex
	tasks   map[string]generationTask
	waiters map[string][]chan struct{}
	sink    eventSink
	onDone  func(generationTask)
}

func newTaskRegistry(sink eventSink) *taskRegistry {
	if sink == nil {
		sink = noopEventSink{}
	}
	return &taskRegistry{
		tasks:   map[string]generationTask{},
		waiters: map[string][]chan struct{}{},
		sink:    sink,
	}
}

func (registry *taskRegistry) setOnDone(fn func(generationTask)) {
	registry.mu.Lock()
	defer registry.mu.Unlock()
	registry.onDone = fn
}

func isTerminalTaskStatus(status string) bool {
	return status == generationStatusSucceeded || status == generationStatusFailed || status == generationStatusCanceled
}

func (registry *taskRegistry) notifyWaitersLocked(id string) {
	chans := registry.waiters[id]
	delete(registry.waiters, id)
	for _, ch := range chans {
		close(ch)
	}
}

func (registry *taskRegistry) wait(ctx context.Context, id string) (generationTask, bool, error) {
	registry.mu.Lock()
	task, ok := registry.tasks[id]
	if !ok {
		registry.mu.Unlock()
		return generationTask{}, false, nil
	}
	if isTerminalTaskStatus(task.Status) {
		registry.mu.Unlock()
		return publicGenerationTask(task), true, nil
	}
	ch := make(chan struct{})
	registry.waiters[id] = append(registry.waiters[id], ch)
	registry.mu.Unlock()

	select {
	case <-ch:
		registry.mu.Lock()
		latest, exists := registry.tasks[id]
		registry.mu.Unlock()
		if !exists {
			return generationTask{}, false, nil
		}
		return publicGenerationTask(latest), true, nil
	case <-ctx.Done():
		registry.removeWaiter(id, ch)
		return generationTask{}, true, ctx.Err()
	}
}

func (registry *taskRegistry) removeWaiter(id string, target chan struct{}) {
	registry.mu.Lock()
	defer registry.mu.Unlock()
	list := registry.waiters[id]
	if len(list) == 0 {
		return
	}
	kept := make([]chan struct{}, 0, len(list))
	for _, ch := range list {
		if ch != target {
			kept = append(kept, ch)
		}
	}
	if len(kept) == 0 {
		delete(registry.waiters, id)
		return
	}
	registry.waiters[id] = kept
}

func (registry *taskRegistry) create(input generationTaskInput) generationTask {
	now := nowMs()
	task := generationTask{
		ID:           generationID("gen"),
		Mode:         input.Mode,
		Status:       generationStatusPending,
		Prompt:       input.Prompt,
		CreatedAt:    now,
		UpdatedAt:    now,
		ProviderID:   input.ProviderID,
		ProviderName: input.ProviderName,
		Model:        input.Model,
		Cancel:       input.Cancel,
	}
	registry.mu.Lock()
	registry.tasks[task.ID] = task
	registry.mu.Unlock()
	registry.emit(eventGenerationCreated, task)
	return publicGenerationTask(task)
}

func (registry *taskRegistry) get(id string) any {
	registry.mu.Lock()
	defer registry.mu.Unlock()
	if task, ok := registry.tasks[id]; ok {
		public := publicGenerationTask(task)
		return public
	}
	return nil
}

func (registry *taskRegistry) list(limit int) []generationTask {
	registry.mu.Lock()
	items := make([]generationTask, 0, len(registry.tasks))
	for _, task := range registry.tasks {
		items = append(items, publicGenerationTask(task))
	}
	registry.mu.Unlock()
	sort.Slice(items, func(i, j int) bool { return items[i].CreatedAt > items[j].CreatedAt })
	if limit <= 0 || limit > len(items) {
		limit = len(items)
	}
	return items[:limit]
}

func (registry *taskRegistry) update(id string, patch generationTaskPatch) (generationTask, bool) {
	registry.mu.Lock()
	task, ok := registry.tasks[id]
	if !ok {
		registry.mu.Unlock()
		return generationTask{}, false
	}
	applyTaskPatch(&task, patch)
	task.UpdatedAt = nowMs()
	registry.tasks[id] = task
	terminal := isTerminalTaskStatus(task.Status)
	onDone := registry.onDone
	if terminal {
		registry.notifyWaitersLocked(id)
	}
	registry.mu.Unlock()
	if terminal && onDone != nil {
		onDone(task)
	}
	registry.emit(eventNameForTaskStatus(task.Status), task)
	return publicGenerationTask(task), true
}

func (registry *taskRegistry) cancel(id string) bool {
	registry.mu.Lock()
	task, ok := registry.tasks[id]
	if !ok {
		registry.mu.Unlock()
		return false
	}
	if task.Status == generationStatusSucceeded || task.Status == generationStatusFailed || task.Status == generationStatusCanceled {
		registry.mu.Unlock()
		return true
	}
	cancel := task.Cancel
	task.Status = generationStatusCanceling
	task.UpdatedAt = nowMs()
	registry.tasks[id] = task
	registry.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	registry.emit(eventGenerationProgress, task)
	return true
}

func (registry *taskRegistry) dispose() {
	registry.mu.Lock()
	cancels := make([]func(), 0, len(registry.tasks))
	for _, task := range registry.tasks {
		if task.Cancel != nil {
			cancels = append(cancels, task.Cancel)
		}
	}
	for id := range registry.waiters {
		registry.notifyWaitersLocked(id)
	}
	registry.mu.Unlock()
	for _, cancel := range cancels {
		cancel()
	}
}

func (registry *taskRegistry) emit(name string, task generationTask) {
	registry.sink.Broadcast(newEvent(name, map[string]any{"task": publicGenerationTask(task)}))
}

func (registry *taskRegistry) emitProgress(id string, message string, progress *float64) {
	registry.mu.Lock()
	task, ok := registry.tasks[id]
	if !ok {
		registry.mu.Unlock()
		return
	}
	task.UpdatedAt = nowMs()
	registry.tasks[id] = task
	registry.mu.Unlock()
	payload := map[string]any{
		"task":    publicGenerationTask(task),
		"message": message,
	}
	if progress != nil {
		payload["progress"] = *progress
	}
	registry.sink.Broadcast(newEvent(eventGenerationProgress, payload))
}

type generationTaskPatch struct {
	Status       *string
	ImageDataURL *string
	SavedPath    *string
	Error        *string
	Debug        *generationDebugRecord
}

func applyTaskPatch(task *generationTask, patch generationTaskPatch) {
	if patch.Status != nil {
		task.Status = *patch.Status
	}
	if patch.ImageDataURL != nil {
		task.ImageDataURL = *patch.ImageDataURL
	}
	if patch.SavedPath != nil {
		task.SavedPath = *patch.SavedPath
	}
	if patch.Error != nil {
		task.Error = *patch.Error
	}
	if patch.Debug != nil {
		task.Debug = patch.Debug
	}
}

func publicGenerationTask(task generationTask) generationTask {
	task.ProviderID = ""
	task.ProviderName = ""
	task.Model = ""
	task.Cancel = nil
	return task
}

func eventNameForTaskStatus(status string) string {
	switch status {
	case generationStatusSucceeded:
		return eventGenerationCompleted
	case generationStatusFailed:
		return eventGenerationFailed
	case generationStatusCanceled:
		return eventGenerationCanceled
	default:
		return eventGenerationProgress
	}
}

func generationID(prefix string) string {
	buf := make([]byte, 6)
	_, _ = rand.Read(buf)
	return fmt.Sprintf("%s-%d-%x", prefix, nowMs(), buf)
}

func stringPtr(value string) *string { return &value }
