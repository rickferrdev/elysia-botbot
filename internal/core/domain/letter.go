package domain

import "time"

type LetterType string

var LetterTypePrivate LetterType = "private"
var LetterTypePublic LetterType = "public"

type Letter struct {
	ID        int
	Type      LetterType
	UserID    string
	GuildID   string
	Content   string
	AuthorID  string
	ChannelID string
	MessageID string
	CreatedAt time.Time
}
