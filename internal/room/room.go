// Package room owns role changes, attempt transitions, and the last accepted car position.
package room

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"math"
	"strings"
	"sync"
	"time"

	"rallycrew/internal/history"
	"rallycrew/internal/roadbook"
	"rallycrew/internal/telemetry"
)

const presenceTTL = 8 * time.Second
const signalTTL = 2 * time.Second

type Member struct {
	Name   string `json:"name"`
	Online bool   `json:"online"`
	Sender bool   `json:"sender"`
	Signal bool   `json:"signal"`
}
type Attempt struct {
	ID     string           `json:"id"`
	Pilot  string           `json:"pilot"`
	Status string           `json:"status"`
	Sample telemetry.Sample `json:"sample"`
	Paused bool             `json:"paused"`
}
type Snapshot struct {
	Pilot     string            `json:"pilot"`
	Route     string            `json:"route"`
	Direction string            `json:"direction"`
	Groups    []roadbook.Group  `json:"groups"`
	Members   map[string]Member `json:"members"`
	Attempt   Attempt           `json:"attempt"`
	Swap      map[string]bool   `json:"swap"`
}
type seat struct {
	name           string
	viewers        int
	sender, signal time.Time
}
type Room struct {
	mu                      sync.Mutex
	store                   *history.Store
	now                     func() time.Time
	seats                   map[string]*seat
	pilot, route, direction string
	groups                  []roadbook.Group
	votes                   map[string]bool
	attempt                 Attempt
	run                     history.Run
	resetSample             telemetry.Sample
	lastAdvance             time.Time
	lastCheckpoint          time.Time
}

func New(store *history.Store, demo ...bool) *Room {
	r := &Room{
		store: store, now: time.Now, pilot: "a",
		seats: map[string]*seat{"a": {name: "Участник А"}, "b": {name: "Участник Б"}},
		votes: map[string]bool{}, attempt: Attempt{Status: "idle"},
	}
	if len(demo) == 0 || demo[0] {
		r.route, r.direction, r.groups = "Учебный спецучасток", "Прямое", roadbook.Demo()
	}
	return r
}
func other(id string) string {
	if id == "a" {
		return "b"
	}
	return "a"
}
func recent(now, stamp time.Time, ttl time.Duration) bool {
	return !stamp.IsZero() && now.Sub(stamp) < ttl
}
func (r *Room) Snapshot() Snapshot {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := r.now()
	members := map[string]Member{}
	for id, s := range r.seats {
		sender := recent(now, s.sender, presenceTTL)
		members[id] = Member{s.name, s.viewers > 0 || sender, sender, sender && recent(now, s.signal, signalTTL)}
	}
	attempt := r.attempt
	attempt.Paused = attempt.Status == "running" && members[r.pilot].Signal && !r.lastAdvance.IsZero() && now.Sub(r.lastAdvance) > time.Second
	return Snapshot{r.pilot, r.route, r.direction, r.groups, members, attempt, map[string]bool{"a": r.votes["a"], "b": r.votes["b"]}}
}
func (r *Room) Presence(id, name string, sender bool) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	s := r.seats[id]
	if s == nil {
		return errors.New("неизвестный участник")
	}
	if name = strings.TrimSpace(name); name != "" {
		if len([]rune(name)) > 80 {
			return errors.New("имя длиннее 80 символов")
		}
		s.name = name
		if r.attempt.Status == "running" && id == r.run.Navigator {
			r.run.NavigatorName = name
		}
	}
	if sender {
		s.sender = r.now()
	}
	return nil
}

// OpenView registers one authenticated display. Other tabs and the sender
// retain their own presence when this connection closes.
func (r *Room) OpenView(id string) func() {
	r.mu.Lock()
	s := r.seats[id]
	s.viewers++
	r.mu.Unlock()
	return func() {
		r.mu.Lock()
		s.viewers--
		r.mu.Unlock()
	}
}

func (r *Room) SenderDisconnected(id string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	s := r.seats[id]
	s.sender, s.signal = time.Time{}, time.Time{}
}
func (r *Room) Rename(id, name string) error {
	if strings.TrimSpace(name) == "" {
		return errors.New("введите имя")
	}
	return r.Presence(id, name, false)
}
func (r *Room) Signal(id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	s := r.seats[id]
	if s == nil {
		return errors.New("неизвестный отправитель")
	}
	now := r.now()
	s.signal = now
	s.sender = now
	return nil
}
func (r *Room) SetRoute(actor, route, direction string, groups []roadbook.Group) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if actor != "a" || r.attempt.Status == "running" {
		return errors.New("хост выбирает трассу между попытками")
	}
	route = strings.TrimSpace(route)
	direction = strings.TrimSpace(direction)
	if route == "" || direction == "" || len(groups) == 0 {
		return errors.New("укажите трассу, направление и стенограмму")
	}
	r.route, r.direction, r.groups = route, direction, groups
	return nil
}
func newID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}

// begin persists an interrupted placeholder. A crash or process exit therefore cannot
// leave a phantom running attempt in a subsequent host session.
func (r *Room) begin(previous *history.Run) (string, error) {
	id, err := newID()
	if err != nil {
		return "", err
	}
	nav := other(r.pilot)
	run := history.Run{ID: id, Route: r.route, Direction: r.direction, Pilot: r.pilot, Navigator: nav, PilotName: r.seats[r.pilot].name, NavigatorName: r.seats[nav].name, Status: "running", Source: "telemetry"}
	batch := []history.Run{run}
	if previous != nil {
		batch = []history.Run{*previous, run}
	}
	if err := r.store.Save(batch...); err != nil {
		return "", err
	}
	r.run = run
	r.attempt = Attempt{ID: id, Pilot: r.pilot, Status: "running"}
	r.resetSample = telemetry.Sample{}
	r.lastAdvance = time.Time{}
	r.lastCheckpoint = r.now()
	r.votes = map[string]bool{}
	return id, nil
}
func (r *Room) Start(actor, expectedPreviousID string) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.groups) == 0 {
		return "", errors.New("выберите трассу и загрузите её стенограмму")
	}
	if actor != r.pilot || r.attempt.ID != expectedPreviousID || r.attempt.Status == "running" {
		return "", errors.New("попытка или пилот уже изменились")
	}
	if !recent(r.now(), r.seats[actor].sender, presenceTTL) {
		return "", errors.New("подключите программу пилота")
	}
	return r.begin(nil)
}
func (r *Room) active(actor, id string) bool {
	return r.attempt.Status == "running" && actor == r.pilot && id == r.attempt.ID
}
func (r *Room) restart() (string, error) {
	prev := r.run
	prev.Status = "restart"
	return r.begin(&prev)
}
func (r *Room) Restart(actor, id string) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.active(actor, id) {
		return "", errors.New("эта попытка уже закрыта или принадлежит другому пилоту")
	}
	return r.restart()
}
func finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }
func (r *Room) Frame(actor, id string, s telemetry.Sample) error {
	return r.Frames(actor, id, []telemetry.Sample{s})
}

// Frames validates the attempt once. Any restart detected inside this ordered
// batch affects its remaining samples, while later requests need the new ID.
func (r *Room) Frames(actor, id string, samples []telemetry.Sample) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.active(actor, id) {
		return errors.New("кадр относится к другой попытке или другому пилоту")
	}
	for _, s := range samples {
		if !finite(s.Time) || !finite(s.Speed) || !finite(s.Distance) || s.Time < 0 || s.Speed < 0 {
			return errors.New("некорректная телеметрия")
		}
	}
	for _, s := range samples {
		if err := r.frame(s); err != nil {
			return err
		}
	}
	return nil
}

func (r *Room) frame(s telemetry.Sample) error {
	now := r.now()
	if s.Received.IsZero() {
		s.Received = now
	}
	last := r.attempt.Sample
	reset := r.resetSample
	if !s.Received.After(last.Received) || !s.Received.After(reset.Received) {
		return nil
	}
	r.seats[r.pilot].sender, r.seats[r.pilot].signal = now, now
	// DR2 also clears both counters after a finish. Keep the driven attempt
	// available to Finish until a new stage clock actually starts.
	nearStart := s.Time <= 3 && s.Distance <= 50
	afterReset := !reset.Received.IsZero() && s.Time <= s.Received.Sub(reset.Received).Seconds()+3
	if (nearStart || afterReset) && last.Time-s.Time > 1 && last.Distance-s.Distance > 10 {
		if s.Time == 0 {
			r.resetSample = s
			return nil
		}
		if _, err := r.restart(); err != nil {
			return err
		}
		if !reset.Received.IsZero() {
			if err := r.recordSample(reset, now); err != nil {
				return err
			}
		}
	}
	if s.Time < r.attempt.Sample.Time {
		return nil
	}
	r.resetSample = telemetry.Sample{}
	return r.recordSample(s, now)
}

func (r *Room) recordSample(s telemetry.Sample, now time.Time) error {
	last := r.attempt.Sample
	if last.Received.IsZero() || s.Time > last.Time {
		r.lastAdvance = now
	}
	r.attempt.Sample = s
	r.run.RawTime = s.Time
	r.run.Time = s.Time
	points := r.run.Points
	if len(points) == 0 || s.Distance-points[len(points)-1].Distance >= 1 {
		r.run.Points = append(points, history.Point{Distance: s.Distance, Speed: s.Speed})
	}
	if now.Sub(r.lastCheckpoint) >= 5*time.Second {
		if err := r.store.Save(r.run); err != nil {
			return err
		}
		r.lastCheckpoint = now
	}
	return nil
}
func (r *Room) Finish(actor, id string, official *float64) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if actor != r.pilot || r.attempt.Pilot != actor || id != r.attempt.ID || (r.attempt.Status != "running" && r.attempt.Status != "finished") {
		return errors.New("этот финиш уже недоступен")
	}
	if official != nil && (!finite(*official) || *official <= 0) {
		return errors.New("введите положительное время в секундах")
	}
	if official == nil && r.run.RawTime <= 0 {
		return errors.New("ещё нет времени игры, введите результат вручную")
	}
	run := r.run
	run.Status = "finished"
	if official != nil {
		run.Time = *official
		run.Source = "official"
	}
	if err := r.store.Save(run); err != nil {
		return err
	}
	r.run = run
	r.attempt.Status = "finished"
	return nil
}
func (r *Room) Interrupt(actor, id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if (actor != r.pilot && actor != "a") || id != r.attempt.ID || r.attempt.Status != "running" {
		return errors.New("нет такой активной попытки")
	}
	run := r.run
	run.Status = "interrupted"
	if err := r.store.Save(run); err != nil {
		return err
	}
	r.run = run
	r.attempt.Status = "interrupted"
	return nil
}
func (r *Room) Swap(actor, expectedPilot string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.seats[actor] == nil || r.pilot != expectedPilot || r.attempt.Status == "running" {
		return errors.New("смена ролей доступна между попытками, проверьте текущего пилота")
	}
	next := other(r.pilot)
	if actor == next && !recent(r.now(), r.seats[next].sender, presenceTTL) {
		return errors.New("новый пилот должен подключить программу")
	}
	if r.votes[other(actor)] {
		if !recent(r.now(), r.seats[next].sender, presenceTTL) {
			return errors.New("отправитель нового пилота отключён")
		}
		r.pilot = next
		r.votes = map[string]bool{}
	} else {
		r.votes[actor] = true
	}
	return nil
}
