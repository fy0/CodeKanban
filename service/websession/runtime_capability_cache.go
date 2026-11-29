package websession

import (
	"sync"
	"time"
)

const (
	runtimeCapabilityFailureBackoff    = time.Minute
	runtimeCapabilityMaxFailureBackoff = 30 * time.Minute
)

type runtimeCapabilityCachePolicy struct {
	successTTL     time.Duration
	failureBackoff time.Duration
	maxBackoff     time.Duration
}

type runtimeCapabilityFlight struct {
	done chan struct{}
}

type runtimeCapabilityCache[T any] struct {
	mu           sync.Mutex
	value        T
	expiresAt    time.Time
	loaded       bool
	failureCount int
	inFlight     *runtimeCapabilityFlight
	ttlForValue  func(T) time.Duration
}

func (c *runtimeCapabilityCache[T]) invalidate() {
	c.mu.Lock()
	defer c.mu.Unlock()
	var zero T
	c.value = zero
	c.loaded = false
	c.failureCount = 0
	c.inFlight = nil
}

func (c *runtimeCapabilityCache[T]) get(
	force bool,
	policy runtimeCapabilityCachePolicy,
	clone func(T) T,
	probe func() (T, error),
) T {
	now := time.Now()
	c.mu.Lock()
	if c.loaded && !force {
		cached := clone(c.value)
		if now.Before(c.expiresAt) {
			c.mu.Unlock()
			return cached
		}
		if c.inFlight == nil {
			flight := &runtimeCapabilityFlight{done: make(chan struct{})}
			c.inFlight = flight
			c.mu.Unlock()
			go c.refresh(flight, policy, clone, probe)
			return cached
		}
		c.mu.Unlock()
		return cached
	}

	if c.inFlight != nil {
		flight := c.inFlight
		c.mu.Unlock()
		<-flight.done
		return c.snapshot(clone)
	}

	flight := &runtimeCapabilityFlight{done: make(chan struct{})}
	c.inFlight = flight
	c.mu.Unlock()
	c.refresh(flight, policy, clone, probe)
	return c.snapshot(clone)
}

func (c *runtimeCapabilityCache[T]) getBackground(
	policy runtimeCapabilityCachePolicy,
	clone func(T) T,
	probe func() (T, error),
) (T, bool) {
	now := time.Now()
	c.mu.Lock()
	cached := clone(c.value)
	if c.loaded && now.Before(c.expiresAt) {
		c.mu.Unlock()
		return cached, false
	}
	if c.inFlight != nil {
		c.mu.Unlock()
		return cached, true
	}
	flight := &runtimeCapabilityFlight{done: make(chan struct{})}
	c.inFlight = flight
	c.mu.Unlock()
	go c.refresh(flight, policy, clone, probe)
	return cached, true
}

func (c *runtimeCapabilityCache[T]) snapshot(clone func(T) T) T {
	c.mu.Lock()
	defer c.mu.Unlock()
	return clone(c.value)
}

func (c *runtimeCapabilityCache[T]) refresh(
	flight *runtimeCapabilityFlight,
	policy runtimeCapabilityCachePolicy,
	clone func(T) T,
	probe func() (T, error),
) {
	value, err := probe()
	now := time.Now()

	c.mu.Lock()
	defer c.mu.Unlock()
	defer close(flight.done)
	if c.inFlight != flight {
		return
	}
	c.inFlight = nil
	if err == nil {
		c.value = clone(value)
		c.loaded = true
		c.failureCount = 0
		ttl := policy.successTTL
		if c.ttlForValue != nil {
			ttl = c.ttlForValue(value)
		}
		c.expiresAt = now.Add(ttl)
	} else {
		if !c.loaded {
			c.value = clone(value)
			c.loaded = true
		}
		c.failureCount++
		c.expiresAt = now.Add(runtimeCapabilityBackoff(policy, c.failureCount))
	}
}

func runtimeCapabilityBackoff(policy runtimeCapabilityCachePolicy, failureCount int) time.Duration {
	backoff := policy.failureBackoff
	if backoff <= 0 {
		backoff = runtimeCapabilityFailureBackoff
	}
	maxBackoff := policy.maxBackoff
	if maxBackoff <= 0 {
		maxBackoff = runtimeCapabilityMaxFailureBackoff
	}
	for attempt := 1; attempt < failureCount && backoff < maxBackoff; attempt++ {
		if backoff > maxBackoff/2 {
			return maxBackoff
		}
		backoff *= 2
	}
	if backoff > maxBackoff {
		return maxBackoff
	}
	return backoff
}
