// Package board é o domínio do quadro: comandos viram eventos, e o projetor mantém as tabelas de leitura.
package board

import "encoding/json"

// Tipos de evento. Um evento por gesto terminado (soltar o card, não cada pixel do arrasto).
const (
	CardCreated        = "CardCreated"
	CardMoved          = "CardMoved"
	CardResized        = "CardResized"
	CardRaised         = "CardRaised"
	CardRenamed        = "CardRenamed"
	CardRecolored      = "CardRecolored"
	CardPinned         = "CardPinned"
	CardContentChanged = "CardContentChanged"
	CardRemoved        = "CardRemoved"
	CardRestored       = "CardRestored"

	BoardLocked = "BoardLocked"

	TaskCreated     = "TaskCreated"
	TaskCompleted   = "TaskCompleted"
	TaskReopened    = "TaskReopened"
	TaskDiscarded   = "TaskDiscarded"
	TaskRestored    = "TaskRestored"
	DeadlineChanged = "DeadlineChanged"

	HabitLogged   = "HabitLogged"
	HabitUnlogged = "HabitUnlogged"
	HabitCreated  = "HabitCreated"
	HabitArchived = "HabitArchived"
	HabitRestored = "HabitRestored"

	StudyItemChecked   = "StudyItemChecked"
	StudyItemUnchecked = "StudyItemUnchecked"
	StudyDocSaved      = "StudyDocSaved"

	FocusCompleted = "FocusCompleted"

	StudySessionLogged = "StudySessionLogged"

	RequestCreated  = "RequestCreated"
	RequestApproved = "RequestApproved"
	RequestDenied   = "RequestDenied"
)

// XP de cada conquista. Desfazer tira o mesmo tanto.
const (
	XPTask  = 10
	XPStudy = 25
	XPHabit = 5
	XPLevel = 100
)

// Streams.
const (
	boardStream = "board"
	focusStream = "focus"
)

func cardStream(id string) string    { return "card:" + id }
func taskStream(id string) string    { return "task:" + id }
func habitStream(name string) string { return "habit:" + name }
func studyStream(week string) string { return "study:" + week }
func sessionStream(id string) string { return "sessao:" + id }
func requestStream(id string) string { return "pedido:" + id }

// Payloads.

type cardCreated struct {
	Type    string          `json:"type"`
	X       int             `json:"x"`
	Y       int             `json:"y"`
	W       int             `json:"w"`
	H       int             `json:"h"`
	Z       int             `json:"z"`
	R       float64         `json:"r"`
	Color   string          `json:"color"`
	Title   string          `json:"title"`
	Content json.RawMessage `json:"content"`
}

type cardMoved struct {
	X int     `json:"x"`
	Y int     `json:"y"`
	Z int     `json:"z"`
	R float64 `json:"r"`
}

// X e Y só vêm quando a borda puxada muda o canto do card (esquerda ou topo).
type cardResized struct {
	W int  `json:"w"`
	H int  `json:"h"`
	X *int `json:"x,omitempty"`
	Y *int `json:"y,omitempty"`
}

type cardRaised struct {
	Z int `json:"z"`
}

type cardRenamed struct {
	Title string `json:"title"`
}

type cardRecolored struct {
	Color string `json:"color"`
}

type cardPinned struct {
	Pinned bool `json:"pinned"`
}

type cardContentChanged struct {
	Content json.RawMessage `json:"content"`
}

type boardLocked struct {
	Locked bool `json:"locked"`
}

type taskCreated struct {
	Title string `json:"title"`
	Due   string `json:"due,omitempty"`
}

type deadlineChanged struct {
	Due string `json:"due"`
}

type habitCreated struct {
	Name string `json:"name"`
}

type habitDay struct {
	Day string `json:"day"`
}

type studyItem struct {
	Day  string `json:"day"`
	Item string `json:"item"`
}

type studyDoc struct {
	Content string `json:"content"`
}

type focusCompleted struct {
	Minutes int `json:"minutes"`
}

type empty struct{}

type studySession struct {
	Day     string `json:"day"`
	Minutes int    `json:"minutes"`
	Repo    string `json:"repo"`
	Commits int    `json:"commits"`
}

type requestCreated struct {
	Kind   string `json:"kind"`
	TaskID string `json:"taskId"`
	Due    string `json:"due,omitempty"`
	Reason string `json:"reason,omitempty"`
}
