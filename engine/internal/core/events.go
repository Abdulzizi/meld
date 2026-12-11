package core

import (
	"sync"
	"time"
)

type eventBatcher struct {
	emit  func(any)
	delay time.Duration

	mu          sync.Mutex
	stopped     bool
	timer       *time.Timer
	chatsOrder  []string
	chatsSet    map[string]struct{}
	msgsOrder   map[string][]string
	msgsSet     map[string]map[string]struct{}
}

func newEventBatcher(emit func(any), delay time.Duration) *eventBatcher {
	if delay <= 0 {
		delay = 100 * time.Millisecond
	}
	return &eventBatcher{
		emit:      emit,
		delay:     delay,
		chatsSet:  make(map[string]struct{}),
		msgsOrder: make(map[string][]string),
		msgsSet:   make(map[string]map[string]struct{}),
	}
}

func (b *eventBatcher) markChat(chatID string) {
	if chatID == "" {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.stopped {
		return
	}
	if _, ok := b.chatsSet[chatID]; !ok {
		b.chatsSet[chatID] = struct{}{}
		b.chatsOrder = append(b.chatsOrder, chatID)
	}
	b.armLocked()
}

func (b *eventBatcher) markMessage(chatID, msgID string) {
	if chatID == "" || msgID == "" {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.stopped {
		return
	}
	set, ok := b.msgsSet[chatID]
	if !ok {
		set = make(map[string]struct{})
		b.msgsSet[chatID] = set
	}
	if _, exists := set[msgID]; !exists {
		set[msgID] = struct{}{}
		b.msgsOrder[chatID] = append(b.msgsOrder[chatID], msgID)
	}
	b.armLocked()
}

func (b *eventBatcher) armLocked() {
	if b.timer != nil {
		return
	}
	b.timer = time.AfterFunc(b.delay, b.flush)
}

func (b *eventBatcher) flush() {
	b.mu.Lock()
	if b.stopped {
		b.mu.Unlock()
		return
	}
	b.timer = nil
	chats := b.chatsOrder
	b.chatsOrder = nil
	b.chatsSet = make(map[string]struct{})

	msgs := b.msgsOrder
	b.msgsOrder = make(map[string][]string)
	b.msgsSet = make(map[string]map[string]struct{})
	b.mu.Unlock()

	if b.emit == nil {
		return
	}
	if len(chats) > 0 {
		b.emit(EventChatsChanged{
			Type:    "chats_changed",
			ChatIDs: chats,
		})
	}
	for chatID, ids := range msgs {
		if len(ids) > 0 {
			b.emit(EventMessagesChanged{
				Type:   "messages_changed",
				ChatID: chatID,
				IDs:    ids,
			})
		}
	}
}

func (b *eventBatcher) stop() {
	b.mu.Lock()
	b.stopped = true
	if b.timer != nil {
		b.timer.Stop()
		b.timer = nil
	}
	b.chatsOrder = nil
	b.chatsSet = make(map[string]struct{})
	b.msgsOrder = make(map[string][]string)
	b.msgsSet = make(map[string]map[string]struct{})
	b.mu.Unlock()
}

type typingEntry struct {
	user  TypingUser
	timer *time.Timer
}

type typingTracker struct {
	emit func(any)
	ttl  time.Duration

	mu      sync.Mutex
	stopped bool
	chats   map[string]map[string]*typingEntry
}

func newTypingTracker(emit func(any), ttl time.Duration) *typingTracker {
	if ttl <= 0 {
		ttl = 6 * time.Second
	}
	return &typingTracker{
		emit:  emit,
		ttl:   ttl,
		chats: make(map[string]map[string]*typingEntry),
	}
}

func (t *typingTracker) setTyping(chatID string, user TypingUser, active bool) {
	if chatID == "" || user.ID == "" {
		return
	}
	t.mu.Lock()
	if t.stopped {
		t.mu.Unlock()
		return
	}
	byUser := t.chats[chatID]
	if !active {
		if byUser == nil {
			t.mu.Unlock()
			return
		}
		entry, ok := byUser[user.ID]
		if !ok {
			t.mu.Unlock()
			return
		}
		if entry.timer != nil {
			entry.timer.Stop()
		}
		delete(byUser, user.ID)
		if len(byUser) == 0 {
			delete(t.chats, chatID)
		}
		users := t.snapshotLocked(chatID)
		t.mu.Unlock()
		t.emit(EventTyping{Type: "typing", ChatID: chatID, Users: users})
		return
	}

	if byUser == nil {
		byUser = make(map[string]*typingEntry)
		t.chats[chatID] = byUser
	}
	if existing, ok := byUser[user.ID]; ok && existing.timer != nil {
		existing.timer.Stop()
	}
	uid := user.ID
	timer := time.AfterFunc(t.ttl, func() {
		t.setTyping(chatID, TypingUser{ID: uid}, false)
	})
	byUser[user.ID] = &typingEntry{user: user, timer: timer}
	users := t.snapshotLocked(chatID)
	t.mu.Unlock()

	t.emit(EventTyping{Type: "typing", ChatID: chatID, Users: users})
}

func (t *typingTracker) snapshotLocked(chatID string) []TypingUser {
	byUser := t.chats[chatID]
	if len(byUser) == 0 {
		return []TypingUser{}
	}
	users := make([]TypingUser, 0, len(byUser))
	for _, entry := range byUser {
		users = append(users, entry.user)
	}
	return users
}

func (t *typingTracker) stop() {
	t.mu.Lock()
	t.stopped = true
	for _, byUser := range t.chats {
		for _, entry := range byUser {
			if entry.timer != nil {
				entry.timer.Stop()
			}
		}
	}
	t.chats = make(map[string]map[string]*typingEntry)
	t.mu.Unlock()
}
