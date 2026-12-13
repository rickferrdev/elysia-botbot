package events

import (
	"github.com/rickferrdev/elysia-botbot/internal/inbound/interactions/events/autoreactions"
	"github.com/rickferrdev/elysia-botbot/internal/inbound/interactions/events/effects"
	"github.com/rickferrdev/elysia-botbot/internal/inbound/interactions/events/letters"
	"github.com/rickferrdev/elysia-botbot/internal/inbound/interactions/events/tomatoes"
	"go.uber.org/fx"
)

var Module = fx.Module(
	"events",

	tomatoes.Invoke,
	letters.Invoke,
	autoreactions.Invoke,
	effects.Invoke,
)
