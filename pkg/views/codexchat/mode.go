package codexchat

import (
	"slices"

	"github.com/kira-peter/agent_deck/pkg/core"
)

type workMode string

const (
	modeDefault     workMode = "default"
	modeManual      workMode = "manual"
	modeAcceptEdits workMode = "acceptEdits"
	modePlan        workMode = "plan"
	modeAuto        workMode = "auto"
)

func (m workMode) label() string {
	switch m {
	case modeManual:
		return "Manual"
	case modeAcceptEdits:
		return "Accept Edits"
	case modePlan:
		return "Plan"
	case modeAuto:
		return "Auto"
	case "dontAsk":
		return "Don't Ask"
	case "bypassPermissions":
		return "Bypass"
	case "", modeDefault:
		return "Default"
	default:
		return string(m)
	}
}

func (c *chat) nextMode() workMode {
	if c.modeOverride != "" {
		return c.modeOverride
	}
	if c.modeReported != "" {
		return c.modeReported
	}
	return modeDefault
}

func (c *chat) availableModes() []workMode {
	modes := []workMode{modeDefault, modePlan}
	if c.agentKind() == core.SourceClaude {
		modes = []workMode{modeDefault, modeManual, modeAcceptEdits, modePlan, modeAuto}
	}
	return modes
}

func (c *chat) cycleMode() {
	modes := c.availableModes()
	c.modeOverride = modes[(slices.Index(modes, c.nextMode())+1)%len(modes)]
}

func (c *chat) beginMode() {
	c.modeAtStart = c.modeOverride
	c.runningMode = c.nextMode()
}

func (c *chat) modeText() string {
	if !c.working || c.runningMode == "" {
		return c.nextMode().label()
	}
	text := c.runningMode.label()
	if c.modeAtStart != c.modeOverride && c.runningMode != c.nextMode() {
		text += " → " + c.nextMode().label()
	}
	return text
}

func (c *chat) recordClaudeMode(mode workMode) {
	if mode == "" {
		return
	}
	if mode == modeDefault {
		mode = modeManual // Permission events use the old name for Manual.
	}
	c.runningMode, c.modeReported = mode, mode
}

func (c *chat) claudeModeFlag() string {
	switch c.modeOverride {
	case modeManual:
		return "--permission-mode=default" // Accepted by legacy and current Claude CLI versions.
	case modeAcceptEdits, modePlan, modeAuto:
		return "--permission-mode=" + string(c.modeOverride)
	default:
		return "" // Inherit Claude's configured default.
	}
}

func (c *chat) codexTurnInput(input string, references ...messageReference) map[string]any {
	params := c.codexInput(input, references...)
	if c.reasoningEffort != nil {
		params["effort"] = *c.reasoningEffort
	}
	if c.slashTier != "" {
		params["serviceTier"] = c.slashTier
	}
	if c.modeOverride != "" && c.model != "" {
		params["collaborationMode"] = map[string]any{
			"mode": c.modeOverride,
			"settings": map[string]any{
				"model": c.model, "reasoning_effort": c.reasoningEffort, "developer_instructions": nil,
			},
		}
	}
	return params
}
