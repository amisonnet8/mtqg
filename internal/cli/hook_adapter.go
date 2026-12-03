package cli

import (
	jsonv2 "encoding/json/v2"

	"github.com/amisonnet8/mtqg/internal/journal"
	"github.com/amisonnet8/mtqg/internal/model"
)

// hookInput contains the fields both agents send that mtqg needs.
type hookInput struct {
	SessionID      string `json:"session_id"`
	Cwd            string `json:"cwd"`
	StopHookActive bool   `json:"stop_hook_active"`
}

// hookStopBlock is the continuation response accepted by both agents.
type hookStopBlock struct {
	Decision string `json:"decision"`
	Reason   string `json:"reason"`
}

type codexContext struct {
	Event   string `json:"hookEventName"`
	Context string `json:"additionalContext"`
}

func (c *ctx) runAgentHook(agent, event string, budget int) int {
	var in hookInput
	j := c.agentHookJournal(&in)
	if event == "stop" {
		if j != nil && c.hookStop(j, in) {
			c.writeHookJSON(hookStopBlock{Decision: "block", Reason: msgHookStopReason()})
		} else if agent == "codex" {
			c.writeHookJSON(struct{}{})
		}
		return exitOK
	}
	if j == nil {
		return exitOK
	}
	context := c.hookSessionStart(j, in, budget)
	if context == "" {
		return exitOK
	}
	if agent == "codex" {
		c.writeHookJSON(struct {
			Output codexContext `json:"hookSpecificOutput"`
		}{Output: codexContext{Event: "SessionStart", Context: context}})
	} else {
		_, _ = c.env.Stdout.Write([]byte(context))
	}
	return exitOK
}

func (c *ctx) agentHookJournal(in *hookInput) *journal.Journal {
	if err := jsonv2.UnmarshalRead(c.env.Stdin, in); err != nil {
		c.warning(warningReport{kind: kindHookInput, message: "warning: " + msgHookBadInput(err)})
		return nil
	}
	if in.Cwd != "" {
		c.inv.dir = in.Cwd
	}
	j, err := c.reader()
	if err != nil {
		// No .mtqg/ here, or it cannot be read: a hook says nothing, the same way
		// candidates does (cli-output.md).
		return nil
	}
	return j
}

func (c *ctx) writeHookJSON(response any) {
	b, err := jsonv2.Marshal(response)
	if err == nil {
		_, _ = c.env.Stdout.Write(append(b, '\n'))
	}
}

// hookSessionStart records that a session began here (so hookStop can compare
// against it later) and returns the context document within the given budget.
func (c *ctx) hookSessionStart(j *journal.Journal, in hookInput, budget int) string {
	now := c.env.Now()
	j.PruneSessions(now)

	if in.SessionID != "" {
		if _, already := j.ReadSession(in.SessionID); !already {
			root := j.Location().Root
			head, _ := journal.GitHead(root)
			digest, _ := journal.GitStatusDigest(root)
			j.StartSession(in.SessionID, journal.Session{StartedAt: now, Head: head, StatusDigest: digest})
		}
	}

	text, _, _, _, err := c.contextDocument(budget)
	if err != nil {
		return ""
	}
	return text
}

// hookStop decides whether to prompt and persists that decision before replying.
func (c *ctx) hookStop(j *journal.Journal, in hookInput) bool {
	if in.StopHookActive || in.SessionID == "" {
		return false
	}
	session, ok := j.ReadSession(in.SessionID)
	if !ok || session.Prompted {
		return false
	}

	root := j.Location().Root
	head, errHead := journal.GitHead(root)
	digest, errDigest := journal.GitStatusDigest(root)
	if errHead != nil || errDigest != nil {
		return false // git unavailable: say nothing rather than guess
	}
	result, err := j.Read()
	if err != nil {
		return false
	}
	c.warn(result.Warnings)

	start := model.RepoState{Head: session.Head, StatusDigest: session.StatusDigest}
	now := model.RepoState{Head: head, StatusDigest: digest}
	if !model.ShouldPrompt(session.Prompted, session.StartedAt, start, now, result.Events) {
		return false
	}

	return j.MarkSessionPrompted(in.SessionID)
}
